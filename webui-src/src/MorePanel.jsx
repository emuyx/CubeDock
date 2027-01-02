import React, { useState } from 'react';
import { Card, Chip, ListItemButton, ListItemIcon, ListItemText } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { ChevronRight, Extension, HelpOutlined, Settings, Tune, Troubleshoot, Wallpaper } from './ui/index.js';
import AppearanceDialog from './AppearanceSettings.jsx';
import { useAppearance } from './appearance.js';
import { PAGE_LABELS } from './pages.js';

export const MORE_ITEMS = [
  { key: 'profiles', label: PAGE_LABELS.profiles, icon: <Tune /> },
  { key: 'components', label: PAGE_LABELS.components, icon: <Extension /> },
  { key: 'diagnostics', label: PAGE_LABELS.diagnostics, icon: <Troubleshoot /> },
  { key: 'settings', label: PAGE_LABELS.settings, icon: <Settings /> },
  { key: 'faq', label: PAGE_LABELS.faq, icon: <HelpOutlined /> },
];

const SECTIONS = [
  {
    title: '房间',
    items: [
      { key: 'profiles', label: PAGE_LABELS.profiles, description: '服务器、房间与资源包', icon: <Tune /> },
      {
        key: 'components',
        label: PAGE_LABELS.components,
        description: '按账号浏览组件并加入配置方案',
        icon: <Extension />,
      },
    ],
  },
  {
    title: '工具',
    items: [
      {
        key: 'diagnostics',
        label: PAGE_LABELS.diagnostics,
        description: '检查服务器、本地环境与资源包',
        icon: <Troubleshoot />,
      },
    ],
  },
  {
    title: '应用',
    items: [
      { key: 'settings', label: PAGE_LABELS.settings, description: '启动、保活与配置备份', icon: <Settings /> },
      { key: 'appearance', label: '外观设置', description: '主题、玻璃效果与动画', icon: <Wallpaper /> },
      { key: 'faq', label: PAGE_LABELS.faq, description: '开房、进服与常见报错', icon: <HelpOutlined /> },
    ],
  },
];

const GLASS_LABELS = { auto: '自动', frosted: '毛玻璃', liquid: '液体玻璃', off: '关闭' };

export default function MorePanel({ onSelect }) {
  const [appearanceOpen, setAppearanceOpen] = useState(false);
  const { glass } = useAppearance();

  return (
    <Stack spacing={2.2} sx={{ width: '100%', maxWidth: { sm: 720 }, mx: { sm: 'auto' } }}>
      {SECTIONS.map(section => (
        <Stack key={section.title} spacing={0.8}>
          <Typography variant="caption" color="text.secondary" fontWeight={750} sx={{ px: 1, letterSpacing: '0.04em' }}>
            {section.title}
          </Typography>
          <Card sx={{ overflow: 'hidden' }}>
            {section.items.map((item, index) => (
              <ListItemButton
                key={item.key}
                aria-label={item.label}
                onClick={() => {
                  if (item.key === 'appearance') setAppearanceOpen(true);
                  else onSelect(item.key);
                }}
                sx={{
                  minHeight: 64,
                  px: 1.6,
                  py: 1.1,
                  borderRadius: 0,
                  borderTop: index ? 1 : 0,
                  borderColor: 'divider',
                }}
              >
                <ListItemIcon
                  sx={{
                    minWidth: 40,
                    width: 36,
                    height: 36,
                    borderRadius: '12px',
                    display: 'grid',
                    placeItems: 'center',
                    bgcolor: 'var(--cd-primary-soft)',
                    color: 'var(--cd-primary)',
                    mr: 1.4,
                  }}
                >
                  {item.icon}
                </ListItemIcon>
                <ListItemText
                  primary={item.label}
                  secondary={item.description}
                  slotProps={{ primary: { fontWeight: 700 } }}
                />
                {item.key === 'appearance' && glass ? (
                  <Chip size="small" variant="outlined" label={GLASS_LABELS[glass] || glass} sx={{ mr: 0.5 }} />
                ) : null}
                <ChevronRight sx={{ color: 'text.disabled' }} />
              </ListItemButton>
            ))}
          </Card>
        </Stack>
      ))}
      <AppearanceDialog open={appearanceOpen} onClose={() => setAppearanceOpen(false)} />
    </Stack>
  );
}
