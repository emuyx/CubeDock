import { createContext, useContext } from 'react';

export const GLASS_MODES = ['auto', 'lite', 'frosted', 'liquid', 'off'];

// resolveGlassPreference maps the stored preference to the effective glass
// style. 'auto' uses device heuristics (memory / CPU cores) and the system
// reduced-transparency preference: low-end devices get opaque surfaces, mid
// range devices get the lighter frosted ("lite") tier and capable devices the
// full frosted glass. Manual choices are always kept as-is.
export function resolveGlassPreference(preference, env = {}) {
  if (preference !== 'auto') {
    return ['liquid', 'lite', 'off'].includes(preference) ? preference : 'frosted';
  }
  const win = env.window !== undefined ? env.window : typeof window !== 'undefined' ? window : undefined;
  const nav = env.navigator !== undefined ? env.navigator : typeof navigator !== 'undefined' ? navigator : undefined;
  const reduced = Boolean(win?.matchMedia?.('(prefers-reduced-transparency: reduce)')?.matches);
  if (reduced) return 'off';
  const memory = Number(nav?.deviceMemory) || 0;
  const cores = Number(nav?.hardwareConcurrency) || 0;
  if ((memory > 0 && memory <= 2) || (cores > 0 && cores <= 2)) return 'off';
  if ((memory > 0 && memory <= 4) || (cores > 0 && cores <= 4)) return 'lite';
  return 'frosted';
}

const DEFAULT_APPEARANCE = {
  themePref: 'dark',
  mode: 'dark',
  systemMode: 'dark',
  animations: true,
  glass: 'auto',
  resolvedGlass: 'frosted',
  background: true,
  setThemePref: () => {},
  setAnimations: () => {},
  setGlass: () => {},
  setBackground: () => {},
  toggleMode: () => {},
  toggleBackground: () => {},
};

export const AppearanceContext = createContext(DEFAULT_APPEARANCE);

export function useAppearance() {
  return useContext(AppearanceContext);
}
