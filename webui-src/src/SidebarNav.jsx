import { shareableId } from './roomView.js';
import React, { useState } from 'react';
import { Box, Button, IconButton, List, ListItemButton, ListItemIcon, ListItemText, Tooltip } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import {
  ContentCopy,
  Extension,
  Help,
  Home,
  MonitorHeart,
  PeopleAlt,
  RoomPreferences,
  Settings as SettingsIcon,
  Terminal,
  Tune,
} from './ui/index.js';
import { copyText } from './util.js';
import { useToast } from './App.jsx';
import AccountAvatar from './AccountAvatar.jsx';
import PhaseDot from './StatusDot.jsx';
import PlayersDialog from './PlayersDialog.jsx';
import { PAGE_LABELS } from './pages.js';
import { jsonEqual, useServerStatus } from './serverStore.js';

export const PAGES = [
  { key: 'home', label: PAGE_LABELS.home, icon: Home },
  { key: 'accounts', label: PAGE_LABELS.accounts, icon: RoomPreferences },
  { key: 'profiles', label: PAGE_LABELS.profiles, icon: Tune },
  { key: 'components', label: PAGE_LABELS.components, icon: Extension },
  { key: 'console', label: PAGE_LABELS.console, icon: Terminal },
  { key: 'diagnostics', label: PAGE_LABELS.diagnostics, icon: MonitorHeart },
  { key: 'settings', label: PAGE_LABELS.settings, icon: SettingsIcon },
  { key: 'faq', label: PAGE_LABELS.faq, icon: Help },
];

export function accountMode(status, account) {
  const room = status?.rooms?.[account.index];
  return room?.connection_mode || account.connection_mode || 'proxy';
}

function selectSidebar(status) {
  if (!status) return null;
  return { accounts: status.accounts || [], rooms: status.rooms || [] };
}

function SidebarNav({ page, onSelect, onOpenAccount }) {
  const notify = useToast();
  const [playersRoom, setPlayersRoom] = useState(null);
  const serverView = useServerStatus(selectSidebar, jsonEqual);
  const accounts = serverView?.accounts || [];
  const rooms = serverView?.rooms || [];

  const copyRoom = async roomId => {
    try {
      await copyText(String(roomId));
      notify('房间号已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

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

      <Stack direction="row" alignItems="center" justifyContent="space-between" sx={{ px: 1.2, mt: 2 }}>
        <Typography variant="overline" color="text.secondary" fontWeight={800}>
          我的房间
        </Typography>
        {accounts.length > 0 && (
          <Typography variant="caption" color="text.secondary">
            {accounts.length}
          </Typography>
        )}
      </Stack>

      <Stack spacing={0.7} sx={{ mt: 0.6, maxHeight: { xs: '42vh', md: '38vh' }, overflowY: 'auto', pr: 0.3 }}>
        {accounts.length === 0 && (
          <Box sx={{ p: 1.2, border: 1, borderColor: 'divider', borderRadius: 2 }}>
            <Typography variant="caption" color="text.secondary">
              还没有账号。
            </Typography>
            <Button size="small" sx={{ mt: 0.4, px: 0 }} onClick={() => onSelect('accounts')}>
              去添加
            </Button>
          </Box>
        )}
        {accounts.map(account => {
          const room = rooms[account.index];
          const phase = room?.phase || 'stopped';
          const proxy = accountMode(serverView, account) === 'proxy';
          const name = account.name || account.label || account.email || `房间 ${account.index + 1}`;
          return (
            <Box
              key={account.index}
              sx={{
                borderRadius: 2,
                border: 1,
                borderColor: 'divider',
                overflow: 'hidden',
              }}
            >
              <ListItemButton
                onClick={() => onOpenAccount?.(account.index)}
                aria-label={`打开 ${name} 的仪表盘`}
                sx={{ minHeight: 0, px: 1, pt: 1, pb: 0.6, borderRadius: 0, gap: 0.5 }}
              >
                <Stack direction="row" spacing={0.8} alignItems="center" sx={{ minWidth: 0, flexGrow: 1 }}>
                  <AccountAvatar account={account} size={24} />
                  <Typography variant="body2" fontWeight={700} noWrap sx={{ minWidth: 0 }}>
                    {name}
                  </Typography>
                </Stack>
                <PhaseDot phase={phase} sx={{ flexShrink: 0 }} />
              </ListItemButton>
              <Stack
                direction="row"
                justifyContent="space-between"
                alignItems="center"
                sx={{ pl: 2.4, pr: 1, pb: 0.8 }}
              >
                <Box sx={{ minWidth: 0 }}>
                  <Typography variant="caption" color="text.secondary" noWrap display="block">
                    {shareableId(room)
                      ? `${room.room_id} · ${proxy ? `${room.players ?? 0} 人` : '转服模式（人数不可见）'}`
                      : '未开房'}
                  </Typography>
                  <Typography variant="caption" color="text.secondary" noWrap display="block">
                    {room?.profile_name || account.profile_name || '默认配置'}
                  </Typography>
                </Box>
                <Stack direction="row" spacing={0} sx={{ flexShrink: 0 }}>
                  <Tooltip title={proxy ? '管理玩家' : '转服模式下无法查看人数'}>
                    <IconButton
                      size="small"
                      aria-label="管理玩家"
                      disabled={!proxy}
                      onClick={event => {
                        event.stopPropagation();
                        setPlayersRoom(account.index);
                      }}
                    >
                      <PeopleAlt sx={{ fontSize: 16 }} />
                    </IconButton>
                  </Tooltip>
                  <Tooltip title="复制房间号">
                    <span>
                      <IconButton
                        size="small"
                        aria-label="复制房间号"
                        disabled={!shareableId(room)}
                        onClick={event => {
                          event.stopPropagation();
                          copyRoom(room.room_id);
                        }}
                      >
                        <ContentCopy sx={{ fontSize: 15 }} />
                      </IconButton>
                    </span>
                  </Tooltip>
                </Stack>
              </Stack>
            </Box>
          );
        })}
      </Stack>

      {accounts.length > 0 && (
        <Button fullWidth size="small" sx={{ mt: 1 }} onClick={() => onSelect('accounts')}>
          管理全部账号
        </Button>
      )}

      <PlayersDialog open={playersRoom !== null} roomIndex={playersRoom} onClose={() => setPlayersRoom(null)} />
    </Box>
  );
}

export default React.memo(SidebarNav);
