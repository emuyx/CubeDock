import React from 'react';
import { Box, ButtonBase, useMediaQuery } from './ui/index.js';
import { useTheme } from './ui/index.js';
import { Article, Home, MoreHoriz, People } from './ui/index.js';
import Typography from './Typography.jsx';
import { MORE_ITEMS } from './MorePanel.jsx';
import { PAGE_LABELS } from './pages.js';

const NAV_ITEMS = [
  { key: 'home', label: PAGE_LABELS.home, icon: Home },
  { key: 'accounts', label: PAGE_LABELS.accounts, icon: People },
  { key: 'console', label: PAGE_LABELS.console, icon: Article },
  { key: 'more', label: PAGE_LABELS.more, icon: MoreHoriz },
];

function NavButton({ item, active, wide, onClick }) {
  const Icon = item.icon;
  return (
    <ButtonBase
      className="cd-nav-item"
      aria-label={item.label}
      aria-current={active ? 'page' : undefined}
      onClick={onClick}
      sx={{
        flex: wide ? undefined : 1,
        width: wide ? 64 : undefined,
        height: wide ? 60 : undefined,
        minWidth: 0,
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        gap: 0.5,
        color: active ? 'primary.main' : 'text.secondary',
        borderRadius: wide ? 2 : 0,
      }}
    >
      <Box
        className="cd-nav-icon-pill"
        sx={{
          width: wide ? 52 : 64,
          height: 32,
          display: 'grid',
          placeItems: 'center',
        }}
      >
        <Icon sx={{ fontSize: 24 }} />
      </Box>
      <Typography
        component="span"
        sx={{
          fontSize: 12,
          lineHeight: '16px',
          fontWeight: active ? 700 : 500,
        }}
      >
        {item.label}
      </Typography>
    </ButtonBase>
  );
}

export default function MobileAppShell({ page, onSelect }) {
  const theme = useTheme();
  const wide = useMediaQuery(theme => theme.breakpoints.up('sm'));
  const moreActive = page === 'more' || MORE_ITEMS.some(item => item.key === page);
  const value = moreActive ? 'more' : ['home', 'accounts', 'console'].includes(page) ? page : 'home';

  const select = key => {
    window.CubeDockNative?.haptic?.();
    onSelect(key);
  };

  const nav = NAV_ITEMS.map(item => (
    <NavButton key={item.key} item={item} active={value === item.key} wide={wide} onClick={() => select(item.key)} />
  ));

  if (wide) {
    return (
      <Box
        component="nav"
        aria-label="主导航"
        className="cd-glass cd-rail-nav"
        sx={{
          position: 'fixed',
          left: 0,
          top: 'calc(76px + var(--cd-inset-top))',
          bottom: 0,
          width: 88,
          zIndex: theme.zIndex.appBar - 1,
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          pt: 1,
          pb: 'var(--cd-inset-bottom)',
          gap: 0.5,
          overflowY: 'auto',
        }}
      >
        {nav}
      </Box>
    );
  }

  return (
    <Box
      component="nav"
      aria-label="主导航"
      className="cd-glass cd-bottom-nav"
      sx={{
        position: 'fixed',
        left: 0,
        right: 0,
        bottom: 0,
        zIndex: theme.zIndex.appBar,
        pb: 'var(--cd-inset-bottom)',
      }}
    >
      <Box className="cd-bottom-nav-inner" sx={{ display: 'flex', height: 80 }}>
        {nav}
      </Box>
    </Box>
  );
}
