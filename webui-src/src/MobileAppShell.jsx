import React, { useEffect, useState } from 'react';
import {
  BottomNavigation,
  BottomNavigationAction,
  Box,
  Divider,
  Drawer,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
} from '@mui/material';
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

const MORE_ITEMS = [
  { key: 'profiles', label: '配置方案', icon: <Tune /> },
  { key: 'diagnostics', label: '诊断', icon: <Troubleshoot /> },
  { key: 'settings', label: '全局设置', icon: <Settings /> },
  { key: 'faq', label: '常见问题', icon: <HelpOutlined /> },
];

export default function MobileAppShell({ page, onSelect }) {
  const [moreOpen, setMoreOpen] = useState(false);
  const moreActive = MORE_ITEMS.some(item => item.key === page);
  const value = moreActive ? 'more' : ['home', 'accounts', 'console'].includes(page) ? page : 'home';

  const select = key => {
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
      <BottomNavigation
        value={value}
        showLabels
        component="nav"
        onChange={(_, next) => (next === 'more' ? setMoreOpen(true) : select(next))}
        sx={{
          position: 'fixed',
          left: 0,
          right: 0,
          bottom: 0,
          height: 74,
          zIndex: theme => theme.zIndex.appBar,
          borderTop: 1,
          borderColor: 'divider',
          bgcolor: 'background.paper',
          backdropFilter: 'blur(18px)',
          boxShadow: '0 -10px 28px rgba(0,0,0,.22)',
          pb: 'max(env(safe-area-inset-bottom), 10px)',
          '& .MuiBottomNavigationAction-root': { minHeight: 64, pt: 0.75, pb: 0.4 },
          '& .MuiSvgIcon-root': { fontSize: 26 },
          '& .MuiBottomNavigationAction-label': { fontSize: 12, fontWeight: 700 },
          '& .Mui-selected .MuiSvgIcon-root': { transform: 'translateY(-1px)' },
        }}
      >
        <BottomNavigationAction value="home" label="首页" icon={<Home />} />
        <BottomNavigationAction value="accounts" label="账号" icon={<People />} />
        <BottomNavigationAction value="console" label="日志" icon={<Article />} />
        <BottomNavigationAction value="more" label="更多" icon={<MoreHoriz />} />
      </BottomNavigation>

      <Drawer
        anchor="bottom"
        open={moreOpen}
        onClose={() => setMoreOpen(false)}
        slotProps={{
          paper: {
            sx: {
              borderRadius: '22px 22px 0 0',
              pb: 'env(safe-area-inset-bottom)',
              maxHeight: '75dvh',
            },
          },
        }}
      >
        <Box sx={{ px: 2.5, pt: 2, pb: 1.5 }}>
          <Typography sx={{ fontWeight: 800 }}>更多</Typography>
        </Box>
        <Divider />
        <List disablePadding>
          {MORE_ITEMS.map(item => (
            <ListItemButton
              key={item.key}
              selected={page === item.key}
              onClick={() => select(item.key)}
              sx={{ minHeight: 56 }}
            >
              <ListItemIcon>{item.icon}</ListItemIcon>
              <ListItemText primary={item.label} />
              <ChevronRight fontSize="small" />
            </ListItemButton>
          ))}
        </List>
      </Drawer>
    </>
  );
}
