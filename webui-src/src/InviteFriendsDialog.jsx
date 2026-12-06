import React, { useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Avatar,
  Box,
  Button,
  Checkbox,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  List,
  ListItemButton,
  ListItemText,
} from '@mui/material';
import Stack from './Stack.jsx';
import { getFriendList, inviteRoomFriends } from './api.js';
import { peUID } from './util.js';

export default function InviteFriendsDialog({ open, index, account, friendsOnly, onClose, onInvited }) {
  const [friends, setFriends] = useState([]);
  const [selected, setSelected] = useState(() => new Set());
  const [loading, setLoading] = useState(false);
  const [inviting, setInviting] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => {
    if (!open) return;
    let active = true;
    setSelected(new Set());
    setError('');
    setNotice('');
    setLoading(true);
    getFriendList(index)
      .then(result => {
        if (!active) return;
        // Friend.UID is serialized as a string (uint64); normalize for the
        // checkbox set and numeric invite payload.
        setFriends((result.friends || []).map(friend => ({
          ...friend,
          uid: peUID(friend.pe_uid ?? friend.uid),
          online: !!friend.online,
          avatar_url: friend.avatar_url || '',
        })));
      })
      .catch(failure => {
        if (active) setError(failure.message || '读取好友列表失败');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [open, index]);

  const allSelected = friends.length > 0 && selected.size === friends.length;
  const selectedUIDs = useMemo(() => [...selected], [selected]);
  const onlineCount = friends.filter(friend => friend.online).length;

  const toggle = uid => {
    setSelected(current => {
      const next = new Set(current);
      if (next.has(uid)) next.delete(uid);
      else next.add(uid);
      return next;
    });
  };

  const invite = async () => {
    if (selectedUIDs.length === 0) return;
    setInviting(true);
    setError('');
    setNotice('');
    try {
      const result = await inviteRoomFriends(index, selectedUIDs, account);
      const invited = result.invited || selectedUIDs.length;
      const cards = result.cards || 0;
      const whitelisted = result.whitelisted || 0;
      setNotice(`后端通知 ${invited} 位好友，聊天邀请卡 ${cards} 位${whitelisted ? `，白名单 ${whitelisted} 位` : ''}。`);
      onInvited?.(result);
      onClose?.();
    } catch (failure) {
      setError(failure.message || '邀请好友失败');
    } finally {
      setInviting(false);
    }
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>
        邀请好友进房
        {friends.length > 0 && (
          <Box component="span" sx={{ ml: 1, fontSize: 13, fontWeight: 500, color: 'text.secondary' }}>
            在线 {onlineCount}/{friends.length}
          </Box>
        )}
      </DialogTitle>
      <DialogContent>
        <Stack spacing={1.5} sx={{ pt: 1 }}>
          <Alert severity="info">
            邀请会发送网易房间通知；房间为“仅好友可见”时会同时把这些好友加入白名单。
          </Alert>
          {friendsOnly && (
            <Alert severity="success">当前房间为好友可见，邀请时会自动加入白名单。</Alert>
          )}
          {loading ? (
            <Stack alignItems="center" sx={{ py: 4 }}>
              <CircularProgress size={28} />
            </Stack>
          ) : friends.length === 0 ? (
            <Alert severity="warning">没有读取到好友，或该账号暂未添加好友。</Alert>
          ) : (
            <>
              <FormControlLabel
                control={
                  <Checkbox
                    checked={allSelected}
                    indeterminate={selected.size > 0 && !allSelected}
                    onChange={event => setSelected(event.target.checked ? new Set(friends.map(f => f.uid)) : new Set())}
                  />
                }
                label={`全选（${friends.length}）`}
              />
              <List dense sx={{ maxHeight: 320, overflow: 'auto', border: 1, borderColor: 'divider', borderRadius: 0 }}>
                {friends.map(friend => (
                  <ListItemButton key={friend.uid} onClick={() => toggle(friend.uid)} sx={{ borderRadius: 0 }}>
                    <Checkbox edge="start" checked={selected.has(friend.uid)} tabIndex={-1} disableRipple />
                    <Avatar
                      src={friend.avatar_url || undefined}
                      sx={{ width: 32, height: 32, mr: 1.2, fontSize: 14 }}
                    >
                      {(friend.name || '?').slice(0, 1)}
                    </Avatar>
                    <ListItemText
                      primary={friend.name || `UID ${friend.uid}`}
                      secondary={`UID ${friend.uid}`}
                    />
                    <Chip
                      size="small"
                      label={friend.online ? '在线' : '离线'}
                      color={friend.online ? 'success' : 'default'}
                      variant={friend.online ? 'filled' : 'outlined'}
                    />
                  </ListItemButton>
                ))}
              </List>
            </>
          )}
          {error && <Alert severity="error">{error}</Alert>}
          {notice && <Alert severity="success">{notice}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={inviting}>
          取消
        </Button>
        <Button
          variant="contained"
          onClick={invite}
          disabled={inviting || selectedUIDs.length === 0}
        >
          {inviting ? '邀请中…' : `邀请选中好友（${selectedUIDs.length}）`}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
