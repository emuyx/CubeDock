// Lightweight `sx` prop compiler: turns the MUI-style style objects used
// throughout the console into static CSS classes backed by the HyperOS theme
// variables. It supports spacing shorthands, responsive objects, token colors,
// and `&`-nested selectors. Generated CSS is injected once per unique rule.

// Keep in sync with BREAKPOINTS in theme.js (phone <600 / tablet 600–1023 /
// desktop ≥1024; lg and xl alias md).
const BREAKPOINTS = { xs: 0, sm: 600, md: 1024, lg: 1024, xl: 1024 };
const ORDER = ['xs', 'sm', 'md', 'lg', 'xl'];

const COLOR_TOKENS = {
  'primary.main': 'var(--cd-primary)',
  'primary.light': 'var(--cd-primary-hover)',
  'primary.dark': 'var(--cd-primary-active)',
  'primary.contrastText': 'var(--cd-primary-contrast)',
  'secondary.main': 'var(--cd-secondary)',
  'secondary.light': 'var(--cd-secondary-hover)',
  'secondary.dark': 'var(--cd-secondary-active)',
  'secondary.contrastText': 'var(--cd-secondary-contrast)',
  'success.main': 'var(--cd-success)',
  'success.light': 'var(--cd-success)',
  'success.dark': 'var(--cd-success)',
  'success.contrastText': 'var(--cd-success-contrast)',
  'warning.main': 'var(--cd-warning)',
  'warning.light': 'var(--cd-warning)',
  'warning.dark': 'var(--cd-warning)',
  'warning.contrastText': 'var(--cd-warning-contrast)',
  'error.main': 'var(--cd-error)',
  'error.light': 'var(--cd-error)',
  'error.dark': 'var(--cd-error)',
  'error.contrastText': 'var(--cd-error-contrast)',
  'info.main': 'var(--cd-info)',
  'info.light': 'var(--cd-info)',
  'info.dark': 'var(--cd-info)',
  'info.contrastText': 'var(--cd-info-contrast)',
  'text.primary': 'var(--cd-text)',
  'text.secondary': 'var(--cd-text-2)',
  'text.disabled': 'var(--cd-text-3)',
  'background.default': 'var(--cd-bg)',
  'background.paper': 'var(--cd-surface)',
  'action.hover': 'var(--cd-hover)',
  'action.selected': 'var(--cd-selected)',
  'action.focus': 'var(--cd-hover)',
  'action.active': 'var(--cd-text-2)',
  'action.disabled': 'var(--cd-text-3)',
  'action.disabledBackground': 'var(--cd-surface-2)',
  divider: 'var(--cd-divider)',
  primary: 'var(--cd-primary)',
  secondary: 'var(--cd-secondary)',
  success: 'var(--cd-success)',
  warning: 'var(--cd-warning)',
  error: 'var(--cd-error)',
  info: 'var(--cd-info)',
  'grey.500': 'var(--cd-text-2)',
};

export function tokenColor(value) {
  if (typeof value !== 'string') return value;
  return COLOR_TOKENS[value] || value;
}

const SPACING_SHORTHANDS = {
  m: ['margin'],
  mt: ['marginTop'],
  mr: ['marginRight'],
  mb: ['marginBottom'],
  ml: ['marginLeft'],
  mx: ['marginLeft', 'marginRight'],
  my: ['marginTop', 'marginBottom'],
  p: ['padding'],
  pt: ['paddingTop'],
  pr: ['paddingRight'],
  pb: ['paddingBottom'],
  pl: ['paddingLeft'],
  px: ['paddingLeft', 'paddingRight'],
  py: ['paddingTop', 'paddingBottom'],
};
const SPACING_PROPS = new Set([
  'margin',
  'marginTop',
  'marginRight',
  'marginBottom',
  'marginLeft',
  'padding',
  'paddingTop',
  'paddingRight',
  'paddingBottom',
  'paddingLeft',
  'gap',
  'rowGap',
  'columnGap',
]);
const BORDER_PROPS = new Set(['border', 'borderTop', 'borderRight', 'borderBottom', 'borderLeft']);
const COLOR_PROPS = new Set([
  'color',
  'backgroundColor',
  'borderColor',
  'borderTopColor',
  'borderRightColor',
  'borderBottomColor',
  'borderLeftColor',
  'fill',
  'stroke',
  'outlineColor',
  'textDecorationColor',
  'caretColor',
  'accentColor',
]);
const UNITLESS = new Set([
  'opacity',
  'zIndex',
  'flex',
  'flexGrow',
  'flexShrink',
  'fontWeight',
  'lineHeight',
  'order',
  'gridColumn',
  'gridRow',
  'gridArea',
  'aspectRatio',
  'WebkitLineClamp',
  'WebkitBoxOrient',
  'columns',
  'columnCount',
  'animationIterationCount',
  'tabSize',
  'fillOpacity',
  'strokeOpacity',
  'strokeDasharray',
  'strokeDashoffset',
]);

export const TYPE_VARIANTS = {
  h1: { fontSize: '2.5rem', fontWeight: 800, letterSpacing: '-0.015em', lineHeight: 1.35 },
  h2: { fontSize: '2rem', fontWeight: 800, letterSpacing: '-0.012em', lineHeight: 1.38 },
  h3: { fontSize: '1.75rem', fontWeight: 800, letterSpacing: '-0.01em', lineHeight: 1.4 },
  h4: { fontSize: '1.5rem', fontWeight: 800, letterSpacing: '-0.01em', lineHeight: 1.42 },
  h5: { fontSize: '1.25rem', fontWeight: 750, lineHeight: 1.45 },
  h6: { fontSize: '1.25rem', fontWeight: 750, lineHeight: 1.45 },
  subtitle1: { fontSize: '1rem', fontWeight: 650, lineHeight: 1.5 },
  subtitle2: { fontSize: '0.875rem', fontWeight: 650, lineHeight: 1.5 },
  body1: { fontSize: '1rem', lineHeight: 1.6 },
  body2: { fontSize: '0.875rem', lineHeight: 1.57 },
  caption: { fontSize: '0.75rem', lineHeight: 1.5, letterSpacing: '0.01em' },
  overline: {
    fontSize: '0.75rem',
    lineHeight: 1.5,
    letterSpacing: '0.08em',
    textTransform: 'uppercase',
    fontWeight: 700,
  },
  button: { fontSize: '0.875rem', fontWeight: 650, letterSpacing: '0.005em' },
};

function kebab(prop) {
  if (prop.startsWith('--')) return prop;
  if (prop.startsWith('ms')) return `-ms-${prop.slice(2).replace(/[A-Z]/g, m => `-${m.toLowerCase()}`)}`;
  const out = prop.replace(/[A-Z]/g, m => `-${m.toLowerCase()}`);
  return /^(webkit|moz|o|ms)-/.test(out) ? `-${out}` : out;
}

function isPlainObject(value) {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isResponsiveValue(value) {
  if (!isPlainObject(value)) return false;
  const keys = Object.keys(value);
  return keys.length > 0 && keys.every(key => ORDER.includes(key));
}

function shadowValue(value) {
  if (typeof value !== 'number') return value;
  if (value <= 1) return 'var(--cd-shadow-1)';
  if (value <= 3) return 'var(--cd-shadow-2)';
  if (value <= 8) return 'var(--cd-shadow-3)';
  return 'var(--cd-shadow-4)';
}

function transformValue(prop, value) {
  if (value === null || value === undefined) return null;
  if (typeof value === 'boolean') return null;
  if (SPACING_PROPS.has(prop)) {
    if (typeof value === 'number') return value === 0 ? '0' : `${value * 8}px`;
    return String(value);
  }
  if (prop === 'borderRadius') {
    if (typeof value === 'number') return `${value * 8}px`;
    return String(value);
  }
  if (BORDER_PROPS.has(prop)) {
    if (typeof value === 'number') return value === 0 ? '0' : `${value}px solid`;
    return String(value);
  }
  if (COLOR_PROPS.has(prop)) {
    return String(tokenColor(value));
  }
  if (prop === 'boxShadow') return shadowValue(value);
  if (typeof value === 'number') {
    if (value === 0) return '0';
    if (UNITLESS.has(prop)) return String(value);
    return `${value}px`;
  }
  return String(value);
}

function responsiveEntries(value) {
  if (!isResponsiveValue(value)) return [{ media: null, value }];
  const out = [];
  for (const bp of ORDER) {
    if (value[bp] !== undefined) {
      out.push({
        media: bp === 'xs' ? null : `@media (min-width:${BREAKPOINTS[bp]}px)`,
        value: value[bp],
      });
    }
  }
  return out;
}

function collectRules(obj, selectorTemplate, media, rules) {
  // rules: Map key -> { media, selector, decls: Map<prop, value> }
  const add = (sel, mq, prop, rawValue) => {
    const entries = responsiveEntries(rawValue);
    for (const entry of entries) {
      if (entry.value === null || entry.value === undefined) continue;
      if (isPlainObject(entry.value)) continue;
      const cssValue = transformValue(prop, entry.value);
      if (cssValue === null) continue;
      const ruleMedia = entry.media ? (mq ? `${mq} and ${entry.media.slice(6)}` : entry.media) : mq;
      const key = `${ruleMedia || ''}|${sel}`;
      let rule = rules.get(key);
      if (!rule) {
        rule = { media: ruleMedia, selector: sel, decls: new Map() };
        rules.set(key, rule);
      }
      rule.decls.set(kebab(prop), cssValue);
    }
  };
  const addDecl = (sel, mq, rawKey, rawValue) => {
    if (rawKey === 'typography' && rawValue) {
      const spec = typeof rawValue === 'string' ? { variant: rawValue } : rawValue;
      const variant = TYPE_VARIANTS[spec.variant || 'body2'];
      if (variant) {
        for (const [k, v] of Object.entries(variant)) add(sel, mq, k, v);
      }
      for (const [k, v] of Object.entries(spec)) {
        if (k === 'variant') continue;
        if (SPACING_SHORTHANDS[k]) {
          for (const long of SPACING_SHORTHANDS[k]) add(sel, mq, long, v);
        } else {
          add(sel, mq, k, v);
        }
      }
      return;
    }
    if (SPACING_SHORTHANDS[rawKey]) {
      for (const long of SPACING_SHORTHANDS[rawKey]) add(sel, mq, long, rawValue);
      return;
    }
    if (rawKey === 'bgcolor') {
      add(sel, mq, 'backgroundColor', rawValue);
      return;
    }
    add(sel, mq, rawKey, rawValue);
  };

  for (const [rawKey, rawValue] of Object.entries(obj)) {
    if (rawValue === undefined || rawValue === null) continue;
    if (typeof rawValue === 'function') continue;
    if (typeof rawKey === 'string' && rawKey.startsWith('@media') && isPlainObject(rawValue)) {
      collectRules(rawValue, selectorTemplate, rawKey, rules);
      continue;
    }
    const isNested =
      isPlainObject(rawValue) &&
      !isResponsiveValue(rawValue) &&
      (rawKey.startsWith('&') ||
        rawKey.startsWith('.') ||
        rawKey.startsWith(':') ||
        rawKey.startsWith('[') ||
        rawKey.includes(' ') ||
        rawKey.includes(','));
    if (isNested) {
      const sel = rawKey.includes('&') ? rawKey.replaceAll('&', selectorTemplate) : `${selectorTemplate} ${rawKey}`;
      collectRules(rawValue, sel, media, rules);
      continue;
    }
    if (isPlainObject(rawValue) && !isResponsiveValue(rawValue)) continue;
    addDecl(selectorTemplate, media, rawKey, rawValue);
  }
}

function buildRulesCss(rules) {
  const base = [];
  const medias = new Map();
  for (const rule of rules.values()) {
    const decls = [...rule.decls.entries()].map(([k, v]) => `${k}:${v}`).join(';');
    if (!decls) continue;
    const text = `${rule.selector}{${decls}}`;
    if (!rule.media) {
      base.push(text);
    } else {
      if (!medias.has(rule.media)) medias.set(rule.media, []);
      medias.get(rule.media).push(text);
    }
  }
  const mediaKeys = [...medias.keys()].sort((a, b) => a.localeCompare(b));
  return base.join('') + mediaKeys.map(mq => `${mq}{${medias.get(mq).join('')}}`).join('');
}

function hashString(input) {
  let hash = 2166136261;
  for (let i = 0; i < input.length; i += 1) {
    hash ^= input.charCodeAt(i);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(36);
}

let styleEl = null;
const injected = new Set();
const objectCache = new WeakMap();
const cssClassCache = new Map();

function injectCss(css) {
  if (typeof document === 'undefined' || !css) return;
  if (injected.has(css)) return;
  injected.add(css);
  if (!styleEl || !styleEl.isConnected) {
    styleEl = document.createElement('style');
    styleEl.setAttribute('data-cd-sx', '');
    document.head.appendChild(styleEl);
  }
  styleEl.appendChild(document.createTextNode(css));
}

const SX_THEME = {
  palette: {
    mode: 'dark',
    primary: { main: 'var(--cd-primary)', contrastText: 'var(--cd-primary-contrast)' },
    secondary: { main: 'var(--cd-secondary)', contrastText: 'var(--cd-secondary-contrast)' },
    success: { main: 'var(--cd-success)', contrastText: 'var(--cd-success-contrast)' },
    warning: { main: 'var(--cd-warning)', contrastText: 'var(--cd-warning-contrast)' },
    error: { main: 'var(--cd-error)', contrastText: 'var(--cd-error-contrast)' },
    info: { main: 'var(--cd-info)', contrastText: 'var(--cd-info-contrast)' },
    background: { default: 'var(--cd-bg)', paper: 'var(--cd-surface)' },
    text: { primary: 'var(--cd-text)', secondary: 'var(--cd-text-2)', disabled: 'var(--cd-text-3)' },
    divider: 'var(--cd-divider)',
    action: { hover: 'var(--cd-hover)', selected: 'var(--cd-selected)' },
  },
  spacing: value => (typeof value === 'number' ? `${value * 8}px` : value),
  shape: { borderRadius: 16 },
  zIndex: { appBar: 1100, drawer: 1200, modal: 1300, snackbar: 1500, tooltip: 1600 },
  shadows: ['none', 'var(--cd-shadow-1)', 'var(--cd-shadow-2)', 'var(--cd-shadow-3)', 'var(--cd-shadow-4)'],
  breakpoints: {
    values: BREAKPOINTS,
    up: key => `@media (min-width:${BREAKPOINTS[key] ?? BREAKPOINTS.sm}px)`,
    down: key => `@media (max-width:${(BREAKPOINTS[key] ?? BREAKPOINTS.sm) - 0.05}px)`,
    between: (start, end) =>
      `@media (min-width:${BREAKPOINTS[start] ?? 0}px) and (max-width:${(BREAKPOINTS[end] ?? BREAKPOINTS.xl) - 0.05}px)`,
  },
  transitions: {
    create: () => 'all 200ms cubic-bezier(0.2, 0.8, 0.2, 1)',
    easing: { easeInOut: 'cubic-bezier(0.2, 0.8, 0.2, 1)', easeOut: 'cubic-bezier(0.2, 0.8, 0.2, 1)' },
  },
};

function resolveSx(sx) {
  if (!sx) return null;
  if (Array.isArray(sx)) {
    let merged = null;
    for (const item of sx) {
      const resolved = resolveSx(item);
      if (resolved) merged = { ...(merged || {}), ...resolved };
    }
    return merged;
  }
  if (typeof sx === 'function') {
    return resolveSx(sx(SX_THEME));
  }
  return isPlainObject(sx) ? sx : null;
}

export function sxClass(sx) {
  if (!sx) return '';
  if (typeof sx === 'object' && !Array.isArray(sx)) {
    const cached = objectCache.get(sx);
    if (cached !== undefined) return cached;
  }
  const resolved = resolveSx(sx);
  if (!resolved) return '';
  const placeholder = '.__CLS__';
  const rules = new Map();
  collectRules(resolved, placeholder, null, rules);
  if (rules.size === 0) return '';
  const templateCss = buildRulesCss(rules);
  const hash = hashString(templateCss);
  const className = `cd-s-${hash}`;
  if (!cssClassCache.has(hash)) {
    const css = templateCss.replaceAll(placeholder, `.${className}`);
    cssClassCache.set(hash, css);
    injectCss(css);
  }
  if (typeof sx === 'object' && !Array.isArray(sx)) objectCache.set(sx, className);
  return className;
}

export function cx(...values) {
  return values.filter(Boolean).join(' ');
}

// System props accepted directly by Box/Stack/Typography (kept in sx form so
// they can be responsive and token-aware).
export const SYSTEM_PROPS = [
  ...Object.keys(SPACING_SHORTHANDS),
  'margin',
  'marginTop',
  'marginRight',
  'marginBottom',
  'marginLeft',
  'padding',
  'paddingTop',
  'paddingRight',
  'paddingBottom',
  'paddingLeft',
  'gap',
  'rowGap',
  'columnGap',
  'display',
  'alignContent',
  'alignItems',
  'alignSelf',
  'flex',
  'flexDirection',
  'flexWrap',
  'flexGrow',
  'flexShrink',
  'flexBasis',
  'justifyContent',
  'justifyItems',
  'justifySelf',
  'order',
  'width',
  'minWidth',
  'maxWidth',
  'height',
  'minHeight',
  'maxHeight',
  'position',
  'top',
  'right',
  'bottom',
  'left',
  'zIndex',
  'color',
  'bgcolor',
  'backgroundColor',
  'borderRadius',
  'border',
  'borderTop',
  'borderRight',
  'borderBottom',
  'borderLeft',
  'borderColor',
  'boxShadow',
  'fontFamily',
  'fontSize',
  'fontStyle',
  'fontWeight',
  'letterSpacing',
  'lineHeight',
  'opacity',
  'overflow',
  'overflowX',
  'overflowY',
  'textAlign',
  'textOverflow',
  'textTransform',
  'textDecoration',
  'whiteSpace',
  'wordBreak',
  'cursor',
  'gridColumn',
  'gridRow',
  'gridTemplateColumns',
  'aspectRatio',
  'transition',
];

export function extractSystemProps(props) {
  const next = { ...props };
  const system = {};
  for (const key of SYSTEM_PROPS) {
    if (next[key] !== undefined) {
      system[key] = next[key];
      delete next[key];
    }
  }
  return { system, rest: next };
}
