import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { Alert, Snackbar, ThemeProvider, createAppTheme } from './ui/index.js';
import { AppearanceContext } from './appearance.js';
import { getStored, setStored } from './util.js';
import LoginView from './LoginView.jsx';
import ConsoleView from './ConsoleView.jsx';
import ConfirmDialog from './ConfirmDialog.jsx';
import { isAppMode } from './appMode.js';

const ToastContext = createContext(() => {});
export const useToast = () => useContext(ToastContext);

const ConfirmContext = createContext(async () => false);
export const useConfirm = () => useContext(ConfirmContext);

const THEME_MODES = ['dark', 'light', 'system'];
const GLASS_MODES = ['frosted', 'liquid', 'off'];
const SYSTEM_LIGHT_QUERY = '(prefers-color-scheme: light)';

function systemPrefersLight() {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia(SYSTEM_LIGHT_QUERY).matches
  );
}

export default function App() {
  const appMode = isAppMode();
  const [systemLight, setSystemLight] = useState(systemPrefersLight);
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
  const [toast, setToast] = useState({ open: false, message: '', severity: 'info' });
  const [confirmRequest, setConfirmRequest] = useState(null);

  useEffect(() => {
    document.body.classList.toggle('cubedock-app', appMode);
    return () => document.body.classList.remove('cubedock-app');
  }, [appMode]);

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return undefined;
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

  const notify = (message, severity = 'info') => setToast({ open: true, message, severity });
  const closeToast = () => setToast(current => ({ ...current, open: false }));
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
            <Snackbar
              open={toast.open}
              autoHideDuration={4500}
              onClose={closeToast}
              anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
              sx={appMode ? { bottom: 'calc(96px + var(--cd-inset-bottom))' } : undefined}
            >
              <Alert severity={toast.severity} variant="filled" onClose={closeToast} sx={{ width: '100%' }}>
                {toast.message}
              </Alert>
            </Snackbar>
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
