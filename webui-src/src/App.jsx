import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { Alert, Box, Button, ThemeProvider, createAppTheme } from './ui/index.js';
import { AppearanceContext } from './appearance.js';
import { copyText, getStored, setStored } from './util.js';
import LoginView from './LoginView.jsx';
import ConsoleView from './ConsoleView.jsx';
import ConfirmDialog from './ConfirmDialog.jsx';
import ErrorBoundary from './ErrorBoundary.jsx';
import { isAppMode } from './appMode.js';

const ToastContext = createContext(() => {});
export const useToast = () => useContext(ToastContext);

const ConfirmContext = createContext(async () => false);
export const useConfirm = () => useContext(ConfirmContext);

const THEME_MODES = ['dark', 'light', 'system'];
const GLASS_MODES = ['frosted', 'liquid', 'off'];
const SYSTEM_LIGHT_QUERY = '(prefers-color-scheme: light)';
const MAX_TOASTS = 4;
const TOAST_AUTO_HIDE_MS = 4500;

function systemPrefersLight() {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia(SYSTEM_LIGHT_QUERY).matches
  );
}

// The Android WebView's prefers-color-scheme follows the app theme's
// isLightTheme attribute rather than the system dark-mode setting, so the host
// exposes the real system state through the bridge instead.
function nativeSystemLight() {
  try {
    if (typeof window.CubeDockNative?.systemTheme === 'function') {
      const value = window.CubeDockNative.systemTheme();
      if (value === 'light') return true;
      if (value === 'dark') return false;
    }
  } catch {
    // Fall back to matchMedia when the bridge is unavailable or fails.
  }
  return null;
}

function initialSystemLight() {
  const native = nativeSystemLight();
  return native === null ? systemPrefersLight() : native;
}

// One toast entry. Errors stay until dismissed and offer a copy button; other
// severities auto-hide after a few seconds.
function ToastItem({ toast, onDismiss }) {
  const [copied, setCopied] = useState(false);
  const isError = toast.severity === 'error';
  useEffect(() => {
    if (isError) return undefined;
    const timer = setTimeout(() => onDismiss(toast.id), TOAST_AUTO_HIDE_MS);
    return () => clearTimeout(timer);
  }, [isError, onDismiss, toast.id]);
  const copy = async () => {
    try {
      await copyText(toast.message);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      // Clipboard blocked; keep the toast open so the text can be selected.
    }
  };
  return (
    <Alert
      severity={toast.severity}
      variant="filled"
      onClose={() => onDismiss(toast.id)}
      action={
        isError ? (
          <Button size="small" color="inherit" onClick={copy}>
            {copied ? '已复制' : '复制'}
          </Button>
        ) : null
      }
      sx={{ width: '100%' }}
    >
      {toast.message}
    </Alert>
  );
}

export default function App() {
  const appMode = isAppMode();
  const [systemLight, setSystemLight] = useState(initialSystemLight);
  const [themePref, setThemePref] = useState(() => {
    const stored = getStored('cubedock-theme', '');
    if (THEME_MODES.includes(stored)) return stored;
    // Default to following the system/browser appearance on both desktop and mobile.
    return 'system';
  });
  const [glass, setGlass] = useState(() => {
    const stored = getStored('cubedock-glass', 'frosted');
    return GLASS_MODES.includes(stored) ? stored : 'frosted';
  });
  const [animations, setAnimations] = useState(() => getStored('cubedock-animations', '1') !== '0');
  const [background, setBackground] = useState(() => getStored('cubedock-background', '1') !== '0');
  const [toasts, setToasts] = useState([]);
  const toastSeq = useRef(0);
  const [confirmRequest, setConfirmRequest] = useState(null);

  useEffect(() => {
    document.body.classList.toggle('cubedock-app', appMode);
    return () => document.body.classList.remove('cubedock-app');
  }, [appMode]);

  useEffect(() => {
    if (typeof window === 'undefined') return undefined;
    const native = nativeSystemLight();
    if (native !== null) {
      setSystemLight(native);
      window.cubedockSystemThemeChanged = light => setSystemLight(!!light);
      return () => {
        delete window.cubedockSystemThemeChanged;
      };
    }
    if (typeof window.matchMedia !== 'function') return undefined;
    const mql = window.matchMedia(SYSTEM_LIGHT_QUERY);
    const update = () => setSystemLight(mql.matches);
    update();
    if (mql.addEventListener) {
      mql.addEventListener('change', update);
      return () => mql.removeEventListener('change', update);
    }
    mql.addListener(update);
    return () => mql.removeListener(update);
  }, []);

  useEffect(() => {
    setStored('cubedock-theme', themePref);
  }, [themePref]);

  useEffect(() => {
    setStored('cubedock-glass', glass);
  }, [glass]);

  useEffect(() => {
    setStored('cubedock-animations', animations ? '1' : '0');
  }, [animations]);

  useEffect(() => {
    setStored('cubedock-background', background ? '1' : '0');
  }, [background]);

  const systemMode = systemLight ? 'light' : 'dark';
  const mode = themePref === 'system' ? systemMode : themePref;

  const uiTheme = useMemo(() => createAppTheme(mode, appMode), [mode, appMode]);

  useEffect(() => {
    // Android host: keep status/navigation bars and the window background in
    // sync with the WebUI theme. No-op in browsers.
    window.CubeDockNative?.setTheme?.(uiTheme.palette.background.default, mode === 'light');
  }, [mode, uiTheme]);

  const dismissToast = useCallback(id => {
    setToasts(current => current.filter(item => item.id !== id));
  }, []);
  const notify = useCallback((message, severity = 'info') => {
    const text = String(message ?? '');
    if (!text) return;
    toastSeq.current += 1;
    const id = toastSeq.current;
    setToasts(current => {
      if (current.some(item => item.message === text && item.severity === severity)) return current;
      const next = [...current, { id, message: text, severity }];
      return next.length > MAX_TOASTS ? next.slice(next.length - MAX_TOASTS) : next;
    });
  }, []);
  const toggleMode = () =>
    setThemePref(current => {
      const resolved = current === 'system' ? systemMode : current;
      return resolved === 'dark' ? 'light' : 'dark';
    });
  const toggleBackground = () => setBackground(current => !current);
  const isLogin = window.location.pathname === '/login';

  const confirm = useCallback(
    options =>
      new Promise(resolve => {
        setConfirmRequest({ ...options, resolve });
      }),
    [],
  );

  const resolveConfirm = useCallback(result => {
    setConfirmRequest(current => {
      current?.resolve(result);
      return null;
    });
  }, []);

  const appearance = {
    themePref,
    mode,
    systemMode,
    animations,
    glass,
    background,
    setThemePref,
    setAnimations,
    setGlass,
    setBackground: value => setBackground(!!value),
    toggleMode,
    toggleBackground,
  };

  return (
    <AppearanceContext.Provider value={appearance}>
      <ThemeProvider mode={mode} background={background} appMode={appMode} glass={glass} animations={animations}>
        <ToastContext.Provider value={notify}>
          <ConfirmContext.Provider value={confirm}>
            <ErrorBoundary>
              {isLogin ? (
                <LoginView
                  mode={mode}
                  toggleMode={toggleMode}
                  background={background}
                  toggleBackground={toggleBackground}
                />
              ) : (
                <ConsoleView
                  mode={mode}
                  toggleMode={toggleMode}
                  background={background}
                  toggleBackground={toggleBackground}
                />
              )}
            </ErrorBoundary>
            {toasts.length > 0 && (
              <Box
                className="cd-toast-stack"
                sx={appMode ? { bottom: 'calc(96px + var(--cd-inset-bottom))' } : undefined}
              >
                {toasts.map(item => (
                  <ToastItem key={item.id} toast={item} onDismiss={dismissToast} />
                ))}
              </Box>
            )}
            <ConfirmDialog
              open={confirmRequest !== null}
              title={confirmRequest?.title || '确认操作'}
              message={confirmRequest?.message || ''}
              confirmLabel={confirmRequest?.confirmLabel}
              cancelLabel={confirmRequest?.cancelLabel}
              severity={confirmRequest?.severity || 'warning'}
              onConfirm={() => resolveConfirm(true)}
              onCancel={() => resolveConfirm(false)}
            />
          </ConfirmContext.Provider>
        </ToastContext.Provider>
      </ThemeProvider>
    </AppearanceContext.Provider>
  );
}
