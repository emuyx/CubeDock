import React from 'react';
import { List, ListItemButton, ListItemIcon, ListItemText } from '@mui/material';
import { ChevronRight, Extension, HelpOutlined, Settings, Tune, Troubleshoot } from '@mui/icons-material';

export const MORE_ITEMS = [
  { key: 'profiles', label: '配置方案', icon: <Tune /> },
  { key: 'components', label: '组件中心', icon: <Extension /> },
  { key: 'diagnostics', label: '诊断', icon: <Troubleshoot /> },
  { key: 'settings', label: '全局设置', icon: <Settings /> },
  { key: 'faq', label: '常见问题', icon: <HelpOutlined /> },
];

export default function MorePanel({ onSelect }) {
  return (
    <List
      disablePadding
      sx={{
        bgcolor: 'background.paper',
        border: 1,
        borderColor: 'divider',
        borderRadius: 1,
        overflow: 'hidden',
      }}
    >
      {MORE_ITEMS.map(item => (
        <ListItemButton key={item.key} onClick={() => onSelect(item.key)} sx={{ minHeight: 56, px: 2 }}>
          <ListItemIcon sx={{ minWidth: 40 }}>{item.icon}</ListItemIcon>
          <ListItemText primary={item.label} />
          <ChevronRight fontSize="small" />
        </ListItemButton>
      ))}
    </List>
  );
}
