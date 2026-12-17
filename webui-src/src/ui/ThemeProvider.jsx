import React, { createContext, useContext, useEffect, useLayoutEffect, useMemo, useState } from 'react';
import { createAppTheme } from './theme.js';

const ThemeContext = createContext(createAppTheme('dark', false));

// ThemeProvider drives the CSS variable theme via data attributes on <html> and
// <body>. It intentionally replaces MUI's ThemeProvider + CssBaseline.
export function ThemeProvider({
  mode = 'dark',
  background = true,
  appMode = false,
  glass = 'frosted',
  animations = true,
  children,
}) {
  const theme = useMemo(() => createAppTheme(mode, appMode), [mode, appMode]);

  useLayoutEffect(() => {
    const html = document.documentElement;
    html.dataset.theme = mode;
    html.dataset.glass = glass;
    html.dataset.animations = animations ? 'on' : 'off';
    // Legacy attribute consumed by the existing glass/effects degradation rules.
    html.dataset.effects = glass === 'off' ? 'off' : 'full';
    const body = document.body;
    body.dataset.app = appMode ? '1' : '0';
    body.dataset.bg = background ? 'stars' : 'glow';
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      meta.setAttribute('content', mode === 'light' ? '#f6f6f8' : '#0c0c0f');
    }
  }, [mode, background, appMode, glass, animations]);

  useEffect(() => {
    if (glass !== 'liquid' || typeof window === 'undefined') return undefined;
    const html = document.documentElement;
    const onMove = event => {
      html.style.setProperty('--cd-px', `${event.clientX}px`);
      html.style.setProperty('--cd-py', `${event.clientY}px`);
    };
    window.addEventListener('pointermove', onMove, { passive: true });
    return () => {
      window.removeEventListener('pointermove', onMove);
      html.style.removeProperty('--cd-px');
      html.style.removeProperty('--cd-py');
    };
  }, [glass]);

  return <ThemeContext.Provider value={theme}>{children}</ThemeContext.Provider>;
}

export function useTheme() {
  return useContext(ThemeContext);
}

function normalizeMediaQuery(query) {
  // MUI-style theme.breakpoints.up/down include an `@media ` prefix, which
  // window.matchMedia does not accept.
  return String(query)
    .replace(/^@media\s*/i, '')
    .trim();
}

export function resolveMediaQuery(theme, query) {
  const resolved = typeof query === 'function' ? query(theme) : query;
  if (!resolved) return false;
  if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
  return window.matchMedia(normalizeMediaQuery(resolved)).matches;
}

export function useMediaQuery(query) {
  const theme = useTheme();
  const resolved = typeof query === 'function' ? query(theme) : query;
  const [matches, setMatches] = useState(() => resolveMediaQuery(theme, resolved));

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return undefined;
    const mql = window.matchMedia(normalizeMediaQuery(resolved));
    const update = () => setMatches(mql.matches);
    update();
    if (mql.addEventListener) {
      mql.addEventListener('change', update);
      return () => mql.removeEventListener('change', update);
    }
    mql.addListener(update);
    return () => mql.removeListener(update);
  }, [resolved]);

  return matches;
}
