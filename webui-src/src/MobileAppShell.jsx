import React, { useEffect, useState } from 'react';
import {
  Box,
  ButtonBase,
  Divider,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  SwipeableDrawer,
} from '@mui/material';
import { alpha, useTheme } from '@mui/material/styles';
import {
  Article,
  ChevronRight,
  HelpOutlined,
  Home,
  MoreHoriz,
  People,
  Settings,
  Tune,
  Troubleshoot,
} from '@mui/icons-material';
import Typography from './Typography.jsx';

const NAV_ITEMS = [
  { key: 'home', label: '首页', icon: Home },
  { key: 'accounts', label: '账号', icon: People },
  { key: 'console', label: '日志', icon: Article },
  { key: 'more', label: '更多', icon: MoreHoriz },
];

const MORE_ITEMS = [
  { key: 'profiles', label: '配置方案', icon: <Tune /> },
  { key: 'diagnostics', label: '诊断', icon: <Troubleshoot /> },
  { key: 'settings', label: '全局设置', icon: <Settings /> },
  { key: 'faq', label: '常见问题', icon: <HelpOutlined /> },
];

export default function MobileAppShell({ page, onSelect }) {
  const theme = useTheme();
  const [moreOpen, setMoreOpen] = useState(false);
  const moreActive = MORE_ITEMS.some(item => item.key === page);
  const value = moreActive ? 'more' : ['home', 'accounts', 'console'].includes(page) ? page : 'home';

  const haptic = () => {
    window.CubeDockNative?.haptic?.();
  };

  const select = key => {
    haptic();
    setMoreOpen(false);
    onSelect(key);
  };

  useEffect(() => {
    // Android's back button asks the WebUI to close the topmost sheet first.
    window.cubedockMoreOpen = moreOpen;
    window.cubedockCloseMore = () => setMoreOpen(false);
    return () => {
      delete window.cubedockMoreOpen;
      delete window.cubedockCloseMore;
    };
  }, [moreOpen]);

  return (
    <>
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
          pb: 'env(safe-area-inset-bottom)',
        }}
      >
        <Box sx={{ display: 'flex', height: 80 }}>
          {NAV_ITEMS.map(({ key, label, icon: Icon }) => {
            const active = value === key;
            return (
              <ButtonBase
                key={key}
                aria-label={label}
                aria-current={active ? 'page' : undefined}
                onClick={() => {
                  if (key === 'more') {
                    haptic();
                    setMoreOpen(true);
                  } else {
                    select(key);
                  }
                }}
                sx={{
                  flex: 1,
                  minWidth: 0,
                  display: 'flex',
                  flexDirection: 'column',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: 0.5,
                  color: active ? 'primary.main' : 'text.secondary',
                }}
              >
                <Box
                  sx={{
                    width: 64,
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
                  {label}
                </Typography>
              </ButtonBase>
            );
          })}
        </Box>
      </Box>

      <SwipeableDrawer
        anchor="bottom"
        open={moreOpen}
        onClose={() => setMoreOpen(false)}
        onOpen={() => {}}
        disableSwipeToOpen
        ModalProps={{ keepMounted: true }}
        slotProps={{
          backdrop: { sx: { backgroundColor: 'rgba(0, 0, 0, 0.32)' } },
          paper: {
            sx: {
              borderRadius: '28px 28px 0 0',
              pb: 'env(safe-area-inset-bottom)',
              maxHeight: '80dvh',
            },
          },
        }}
      >
        <Box sx={{ pt: 1.5, pb: 0.5 }}>
          <Box sx={{ width: 32, height: 4, borderRadius: 2, bgcolor: 'divider', mx: 'auto' }} />
        </Box>
        <Typography sx={{ px: 2.5, pt: 1, pb: 1.5, fontWeight: 750, fontSize: 22 }}>更多</Typography>
        <Divider />
        <List disablePadding sx={{ pb: 1 }}>
          {MORE_ITEMS.map(item => (
            <ListItemButton
              key={item.key}
              selected={page === item.key}
              onClick={() => select(item.key)}
              sx={{ minHeight: 56, px: 2.5 }}
            >
              <ListItemIcon sx={{ minWidth: 40 }}>{item.icon}</ListItemIcon>
              <ListItemText primary={item.label} slotProps={{ primary: { fontWeight: 600 } }} />
              <ChevronRight fontSize="small" />
            </ListItemButton>
          ))}
        </List>
      </SwipeableDrawer>
    </>
  );
}
