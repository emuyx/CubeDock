import React from 'react';
import { Box, ButtonBase, useMediaQuery } from '@mui/material';
import { alpha, useTheme } from '@mui/material/styles';
import { Article, Home, MoreHoriz, People } from '@mui/icons-material';
import Typography from './Typography.jsx';
import { MORE_ITEMS } from './MorePanel.jsx';

const NAV_ITEMS = [
  { key: 'home', label: '首页', icon: Home },
  { key: 'accounts', label: '账号', icon: People },
  { key: 'console', label: '日志', icon: Article },
  { key: 'more', label: '更多', icon: MoreHoriz },
];

function NavButton({ item, active, wide, onClick }) {
  const theme = useTheme();
  const Icon = item.icon;
  return (
    <ButtonBase
      aria-label={item.label}
      aria-current={active ? 'page' : undefined}
      onClick={onClick}
      sx={{
        flex: wide ? undefined : 1,
        width: wide ? 72 : undefined,
        height: wide ? 64 : undefined,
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
        sx={{
          width: wide ? 56 : 64,
          height: 32,
          borderRadius: 16,
          display: 'grid',
          placeItems: 'center',
          bgcolor: active ? alpha(theme.palette.primary.main, 0.18) : 'transparent',
          transition: 'background-color 180ms ease',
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
        sx={{
          position: 'fixed',
          left: 0,
          top: 'calc(76px + var(--cd-inset-top))',
          bottom: 0,
          width: 88,
          zIndex: theme.zIndex.appBar - 1,
          bgcolor: 'background.paper',
          borderRight: 1,
          borderColor: 'divider',
          display: 'flex',
          flexDirection: 'column',
          alignItems: 'center',
          pt: 1,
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
      sx={{
        position: 'fixed',
        left: 0,
        right: 0,
        bottom: 0,
        zIndex: theme.zIndex.appBar,
        bgcolor: 'background.paper',
        borderTop: 1,
        borderColor: 'divider',
        pb: 'var(--cd-inset-bottom)',
      }}
    >
      <Box sx={{ display: 'flex', height: 80 }}>{nav}</Box>
    </Box>
  );
}
