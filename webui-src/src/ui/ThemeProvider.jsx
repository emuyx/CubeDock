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
    if (glass !== 'liquid' || typeof document === 'undefined') return undefined;
    const selector =
      '.cd-glass, .cd-card.cd-glass, .cd-dialog-paper.cd-glass, .cd-appbar, .cd-menu-paper, .cd-popover-paper, .cd-drawer-paper, .cd-bottom-nav, .cd-rail-nav, .cd-toggle-group, .cd-tabs';
    const update = event => {
      const point = event.touches?.[0] || event.changedTouches?.[0] || event;
      if (point.clientX == null || point.clientY == null) return;
      const target = event.target instanceof Element ? event.target.closest(selector) : null;
      if (!target) return;
      const rect = target.getBoundingClientRect();
      if (!rect.width || !rect.height) return;
      target.style.setProperty('--cd-px', `${Math.max(0, Math.min(rect.width, point.clientX - rect.left))}px`);
      target.style.setProperty('--cd-py', `${Math.max(0, Math.min(rect.height, point.clientY - rect.top))}px`);
    };
    const events = ['pointermove', 'pointerdown', 'touchstart', 'touchmove'];
    events.forEach(name => document.addEventListener(name, update, { passive: true }));
    return () => {
      events.forEach(name => document.removeEventListener(name, update));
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
