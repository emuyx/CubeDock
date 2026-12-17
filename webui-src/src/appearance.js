import { createContext, useContext } from 'react';

const DEFAULT_APPEARANCE = {
  themePref: 'dark',
  mode: 'dark',
  systemMode: 'dark',
  animations: true,
  glass: 'frosted',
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
