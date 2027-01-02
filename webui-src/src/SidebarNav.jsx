import React from 'react';
import { Box, List, ListItemButton, ListItemIcon, ListItemText } from './ui/index.js';
import Typography from './Typography.jsx';
import { Extension, MonitorHeart, RoomPreferences, Settings as SettingsIcon, Terminal, Tune } from './ui/index.js';
import { PAGE_LABELS } from './pages.js';

// The desktop sidebar is navigation only: the room list lives on the rooms
// page (master-detail workbench) so the same room is not repeated here.
export const PAGES = [
  { key: 'rooms', label: PAGE_LABELS.rooms, icon: RoomPreferences },
  { key: 'profiles', label: PAGE_LABELS.profiles, icon: Tune },
  { key: 'components', label: PAGE_LABELS.components, icon: Extension },
  { key: 'console', label: PAGE_LABELS.console, icon: Terminal },
  { key: 'diagnostics', label: PAGE_LABELS.diagnostics, icon: MonitorHeart },
  { key: 'settings', label: PAGE_LABELS.settings, icon: SettingsIcon },
];

function SidebarNav({ page, onSelect }) {
  return (
    <Box sx={{ p: 1.5 }}>
      <Typography variant="overline" color="text.secondary" fontWeight={800} sx={{ px: 1.2 }}>
        控制台导航
      </Typography>
      <List disablePadding sx={{ mt: 0.6 }}>
        {PAGES.map(({ key, label, icon: Icon }) => (
          <ListItemButton
            key={key}
            selected={page === key}
            aria-current={page === key ? 'page' : undefined}
            onClick={() => onSelect(key)}
            sx={{ borderRadius: 2, mb: 0.5 }}
          >
            <ListItemIcon sx={{ minWidth: 38 }}>
              <Icon fontSize="small" />
            </ListItemIcon>
            <ListItemText primary={label} slotProps={{ primary: { fontWeight: 700 } }} />
          </ListItemButton>
        ))}
      </List>
    </Box>
  );
}

export default React.memo(SidebarNav);
