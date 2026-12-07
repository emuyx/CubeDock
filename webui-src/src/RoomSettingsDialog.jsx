import React, { useEffect, useState } from 'react';
import {
  Alert,
  Autocomplete,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  IconButton,
  MenuItem,
  Switch,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import { Casino } from '@mui/icons-material';
import Stack from './Stack.jsx';
import { updateRoomSettings } from './api.js';
import { MAX_ROOM_TAGS, ROOM_NAME_SUGGESTIONS, ROOM_TAGS, randomRoomName } from './roomPresets.js';

export default function RoomSettingsDialog({ open, index, account, profile, settings, onClose, onSaved }) {
  const [roomName, setRoomName] = useState('');
  const [roomPassword, setRoomPassword] = useState('');
  const [initialPassword, setInitialPassword] = useState('');
  const [tags, setTags] = useState([]);
  const [minLevel, setMinLevel] = useState(0);
  const [maxPlayers, setMaxPlayers] = useState(10);
  const [privacy, setPrivacy] = useState(0);
  const [disallowPC, setDisallowPC] = useState(false);
  const [playerAuth, setPlayerAuth] = useState(1);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const source = settings || profile;

  useEffect(() => {
    if (!open || !source) return;
    setRoomName(source.room_name || '');
    setRoomPassword(source.room_password || '');
    setInitialPassword(source.room_password || '');
    setTags(Array.isArray(source.room_tags) ? source.room_tags.map(Number) : []);
    setMinLevel(source.min_level ?? 0);
    setMaxPlayers(source.max_players ?? 10);
    setPrivacy(source.privacy ?? (source.friends_only ? 1 : 0));
    setDisallowPC(!!(source.disallow_pc ?? profile?.disallow_pc));
    setPlayerAuth(source.player_auth ?? profile?.player_auth ?? 1);
    setError('');
    // Only seed the form when it opens. The dashboard refreshes the profile
    // object every few seconds; depending on `profile` here would overwrite
    // unsaved edits.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  const toggleTag = tag => {
    setTags(current => {
      if (current.includes(tag)) return current.filter(item => item !== tag);
      if (current.length >= MAX_ROOM_TAGS) return current;
      return [...current, tag];
    });
  };

  const save = async () => {
    if (index === null || index === undefined) return;
    const players = Number(maxPlayers);
    if (!Number.isInteger(players) || players < 2 || players > 10) {
      setError('房间总人数（含 CubeDock）需在 2–10 之间');
      return;
    }
    const level = Number(minLevel) || 0;
    if (!Number.isInteger(level) || level < 0 || level > 50) {
      setError('准入等级需在 0–50 之间');
      return;
    }
    if (roomPassword !== initialPassword && roomPassword && !/^\d{6}$/.test(roomPassword)) {
      setError('房间密码应为 6 位数字，留空表示不设密码');
      return;
    }
    setSaving(true);
    setError('');
    try {
      await updateRoomSettings(
        index,
        {
          room_name: roomName,
          room_password: roomPassword,
          room_tags: tags,
          min_level: level,
          max_players: players,
          privacy: Number(privacy),
          friends_only: Number(privacy) !== 0,
          disallow_pc: !!disallowPC,
          player_auth: Number(playerAuth),
        },
        account,
      );
      onSaved?.();
      onClose?.();
    } catch (failure) {
      setError(failure.message || '保存房间设置失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>在线修改房间设置</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          <Alert severity="info">
            修改只对当前在线房间临时生效，不会写入配置方案；停止或重启房间后恢复配置值。 名称、游戏模式创建后不可更改。
          </Alert>
          <Stack direction="row" spacing={0.5} alignItems="flex-start">
            <Autocomplete
              freeSolo
              options={ROOM_NAME_SUGGESTIONS}
              value={roomName}
              inputValue={roomName}
              onChange={(_, value) => setRoomName(value || '')}
              onInputChange={(_, value) => setRoomName(value)}
              noOptionsText="没有匹配的内置名称，可直接输入"
              sx={{ flexGrow: 1, minWidth: 0 }}
              renderInput={params => (
                <TextField
                  {...params}
                  label="房间标语"
                  slotProps={{
                    ...params.slotProps,
                    htmlInput: { ...params.slotProps?.htmlInput, maxLength: 10 },
                  }}
                  helperText="从下拉栏选择官方内置名称，或直接输入；自定义标语可能受 VIP 限制"
                  fullWidth
                />
              )}
            />
            <Tooltip title="随机内置房间名">
              <IconButton aria-label="随机内置房间名" onClick={() => setRoomName(randomRoomName())} sx={{ mt: 1 }}>
                <Casino />
              </IconButton>
            </Tooltip>
          </Stack>
          <TextField
            label="房间密码"
            type="password"
            value={roomPassword}
            onChange={event => setRoomPassword(event.target.value.replace(/\D/g, '').slice(0, 6))}
            helperText="留空表示不设密码；官方为 6 位数字"
            autoComplete="off"
            slotProps={{ htmlInput: { inputMode: 'numeric', maxLength: 6, pattern: '[0-9]*' } }}
            fullWidth
          />
          <Box>
            <Box sx={{ typography: 'body2', color: 'text.secondary', mb: 0.8 }}>
              房间标签（最多 {MAX_ROOM_TAGS} 个）
            </Box>
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap rowGap={1}>
              {ROOM_TAGS.map((label, tag) => (
                <Chip
                  key={label}
                  label={label}
                  color={tags.includes(tag) ? 'primary' : 'default'}
                  variant={tags.includes(tag) ? 'filled' : 'outlined'}
                  onClick={() => toggleTag(tag)}
                  disabled={!tags.includes(tag) && tags.length >= 2}
                />
              ))}
            </Stack>
          </Box>
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
            <TextField
              label="最大人数（含 CubeDock）"
              type="number"
              value={maxPlayers}
              onChange={event => setMaxPlayers(event.target.value)}
              slotProps={{ htmlInput: { min: 2, max: 10 } }}
              fullWidth
            />
            <TextField
              label="准入等级"
              type="number"
              value={minLevel}
              onChange={event => setMinLevel(event.target.value)}
              slotProps={{ htmlInput: { min: 0, max: 50 } }}
              fullWidth
            />
          </Stack>
          <TextField
            select
            label="公开性"
            value={String(privacy)}
            onChange={event => setPrivacy(Number(event.target.value))}
            helperText="仅受邀房间邀请好友时会自动加入白名单；平台位（允许电脑版）仅创建时生效"
            fullWidth
          >
            <MenuItem value="0">所有人</MenuItem>
            <MenuItem value="1">好友可见</MenuItem>
            <MenuItem value="2">仅受邀</MenuItem>
          </TextField>
          <FormControlLabel
            control={<Switch checked={!disallowPC} onChange={event => setDisallowPC(!event.target.checked)} />}
            label="允许电脑版玩家进入"
          />
          <Typography variant="caption" color="text.secondary" component="p">
            关闭后会写入「仅 PE」平台位；在线修改通过房间隐私包生效。
          </Typography>
          <TextField
            select
            label="默认成员权限"
            value={String(playerAuth)}
            onChange={event => setPlayerAuth(Number(event.target.value))}
            helperText="写入大厅房间字段；实际权限仍由后端服务器决定"
            fullWidth
          >
            <MenuItem value="0">访客</MenuItem>
            <MenuItem value="1">成员（默认）</MenuItem>
            <MenuItem value="2">管理员</MenuItem>
          </TextField>
          <Box>
            <FormControlLabel
              control={<Switch checked={!!profile?.allow_pvp} disabled />}
              label="允许 PVP（创建房间时生效）"
            />
            <Typography variant="caption" color="text.secondary" component="p">
              PvP 是开房时写入的大厅标记，在线修改协议不支持。需要更改请停止房间， 在「配置方案」里修改后重新启动。
            </Typography>
          </Box>
          {error && <Alert severity="error">{error}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={saving}>
          取消
        </Button>
        <Button variant="contained" onClick={save} disabled={saving}>
          {saving ? '应用中…' : '临时应用'}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
