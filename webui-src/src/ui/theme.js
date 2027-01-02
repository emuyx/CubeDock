// HyperOS / MIUIX theme model. CSS variables in tokens.css are the source of
// truth for styling; this JS object mirrors the palette for the few places that
// need concrete colors (inline styles, native status bar, alpha blending).

// Converged breakpoints: phone <600 / tablet 600–1023 / desktop ≥1024. lg and
// xl alias md so older lg/xl styles resolve to the desktop tier as well.
export const BREAKPOINTS = { xs: 0, sm: 600, md: 1024, lg: 1024, xl: 1024 };

const FONT = '"Noto Sans SC", "Microsoft YaHei UI", "Microsoft YaHei", system-ui, sans-serif';

const PALETTES = {
  light: {
    primary: '#3482ff',
    primaryHover: '#2673ee',
    primaryActive: '#1b62d2',
    primaryContrast: '#ffffff',
    secondary: '#1f9d8b',
    secondaryHover: '#188877',
    secondaryActive: '#12705f',
    secondaryContrast: '#ffffff',
    success: '#2eaf6b',
    successContrast: '#ffffff',
    warning: '#f2a93b',
    warningContrast: '#2c1e05',
    error: '#e5484d',
    errorContrast: '#ffffff',
    info: '#3482ff',
    infoContrast: '#ffffff',
    background: '#f6f6f8',
    paper: '#ffffff',
    text: '#1b1b1f',
    textSecondary: '#57575f',
    textDisabled: '#7d7d87',
    divider: 'rgba(0, 0, 0, 0.08)',
    borderStrong: 'rgba(0, 0, 0, 0.14)',
    hover: 'rgba(0, 0, 0, 0.045)',
    selected: 'rgba(52, 130, 255, 0.10)',
  },
  dark: {
    primary: '#4c96ff',
    primaryHover: '#6aa9ff',
    primaryActive: '#3a80e6',
    primaryContrast: '#ffffff',
    secondary: '#3fd0b4',
    secondaryHover: '#5fe0c6',
    secondaryActive: '#2bb59b',
    secondaryContrast: '#062019',
    success: '#4cc38a',
    successContrast: '#062116',
    warning: '#f5b955',
    warningContrast: '#2a1c04',
    error: '#ff6b6f',
    errorContrast: '#2b0709',
    info: '#7ab4ff',
    infoContrast: '#0a1a30',
    background: '#0c0c0f',
    paper: '#17171b',
    text: '#f4f4f6',
    textSecondary: '#a0a0aa',
    textDisabled: '#6c6c76',
    divider: 'rgba(255, 255, 255, 0.10)',
    borderStrong: 'rgba(255, 255, 255, 0.18)',
    hover: 'rgba(255, 255, 255, 0.06)',
    selected: 'rgba(76, 150, 255, 0.16)',
  },
};

export function parseColor(color) {
  if (typeof color !== 'string') return null;
  const value = color.trim();
  const hex = value.match(/^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/);
  if (hex) {
    let h = hex[1];
    if (h.length === 3)
      h = h
        .split('')
        .map(c => c + c)
        .join('');
    return { r: parseInt(h.slice(0, 2), 16), g: parseInt(h.slice(2, 4), 16), b: parseInt(h.slice(4, 6), 16), a: 1 };
  }
  const rgb = value.match(/^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:[,/\s]+([\d.]+))?\s*\)$/i);
  if (rgb) {
    return {
      r: Number(rgb[1]),
      g: Number(rgb[2]),
      b: Number(rgb[3]),
      a: rgb[4] !== undefined ? Number(rgb[4]) : 1,
    };
  }
  return null;
}

export function alpha(color, opacity) {
  const parsed = parseColor(color);
  if (!parsed) {
    if (typeof color === 'string' && color.startsWith('var(')) {
      return `color-mix(in srgb, ${color} ${Math.round(opacity * 100)}%, transparent)`;
    }
    return color;
  }
  return `rgba(${parsed.r}, ${parsed.g}, ${parsed.b}, ${Math.min(1, Math.max(0, (parsed.a ?? 1) * opacity)).toFixed(3)})`;
}

export function breakpointUp(key) {
  return `@media (min-width:${BREAKPOINTS[key] ?? BREAKPOINTS.sm}px)`;
}

export function breakpointDown(key) {
  return `@media (max-width:${(BREAKPOINTS[key] ?? BREAKPOINTS.sm) - 0.05}px)`;
}

export function breakpointBetween(start, end) {
  const lo = BREAKPOINTS[start] ?? 0;
  const hi = BREAKPOINTS[end] ?? BREAKPOINTS.xl;
  return `@media (min-width:${lo}px) and (max-width:${hi - 0.05}px)`;
}

export function breakpointOnly(key) {
  if (key === 'xs') return breakpointDown('sm');
  if (key === 'xl') return breakpointUp('xl');
  return breakpointBetween(key, ORDER_AFTER[key]);
}

const ORDER_AFTER = { sm: 'md', md: 'lg', lg: 'xl' };

export function spacing(value) {
  if (typeof value === 'number') return `${value * 8}px`;
  return value;
}

const SHADOWS = [
  'none',
  'var(--cd-shadow-1)',
  'var(--cd-shadow-2)',
  'var(--cd-shadow-3)',
  'var(--cd-shadow-3)',
  'var(--cd-shadow-3)',
  'var(--cd-shadow-4)',
];

export function createAppTheme(mode = 'dark', appMode = false) {
  const p = PALETTES[mode] || PALETTES.dark;
  return {
    mode,
    appMode,
    palette: {
      mode,
      primary: {
        main: p.primary,
        light: p.primaryHover,
        dark: p.primaryActive,
        contrastText: p.primaryContrast,
      },
      secondary: {
        main: p.secondary,
        light: p.secondaryHover,
        dark: p.secondaryActive,
        contrastText: p.secondaryContrast,
      },
      success: { main: p.success, contrastText: p.successContrast },
      warning: { main: p.warning, contrastText: p.warningContrast },
      error: { main: p.error, contrastText: p.errorContrast },
      info: { main: p.info, contrastText: p.infoContrast },
      background: { default: p.background, paper: p.paper },
      text: { primary: p.text, secondary: p.textSecondary, disabled: p.textDisabled },
      divider: p.divider,
      action: { hover: p.hover, selected: p.selected },
    },
    shape: { borderRadius: appMode ? 12 : 16 },
    spacing,
    shadows: SHADOWS,
    zIndex: { appBar: 1100, drawer: 1200, modal: 1300, snackbar: 1500, tooltip: 1600 },
    typography: { fontFamily: FONT },
    breakpoints: {
      values: BREAKPOINTS,
      up: key => (typeof key === 'number' ? `@media (min-width:${key}px)` : breakpointUp(key)),
      down: key => (typeof key === 'number' ? `@media (max-width:${key - 0.05}px)` : breakpointDown(key)),
      between: (start, end) => breakpointBetween(start, end),
      only: breakpointOnly,
    },
  };
}

export const FONT_FAMILY = FONT;
