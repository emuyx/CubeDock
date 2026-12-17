import React, { useMemo, useState } from 'react';
import { Alert, Button, Chip, CircularProgress, TextField } from './ui/index.js';
import Stack from './Stack.jsx';
import Typography from './Typography.jsx';
import useComponentDetails from './useComponentDetails.js';
import { useToast } from './App.jsx';

const MAX_ITEMS = 8;

// RoomComponentsField edits the profile-level item_ids list. Those ids go into
// TanCreateRoomRequest.ItemIDs, so the lobby card shows the components and
// joining clients may download/apply them. Ownership is not required.
export default function RoomComponentsField({
  profile,
  accounts = [],
  disabled = false,
  onChange,
  onOpenComponentCenter,
}) {
  const notify = useToast();
  const ids = useMemo(() => (profile.item_ids || []).map(String), [profile.item_ids]);
  const queryIndex = accounts.length ? 0 : -1;
  const { details, loading } = useComponentDetails(queryIndex, ids);
  const [paste, setPaste] = useState('');
  const [pasteError, setPasteError] = useState('');

  const remove = id => onChange(ids.filter(value => value !== String(id)));

  const addPasted = () => {
    if (disabled) return;
    const parts = paste.split(/[\s,;]+/).filter(Boolean);
    if (!parts.length) return;
    const next = [...ids];
    let error = '';
    let added = 0;
    for (const part of parts) {
      if (!/^\d+$/.test(part) || part === '0') {
        error = `无效组件 ID：${part}`;
        continue;
      }
      if (next.includes(part)) continue;
      if (next.length >= MAX_ITEMS) {
        error = `每个方案最多 ${MAX_ITEMS} 个组件`;
        break;
      }
      next.push(part);
      added += 1;
    }
    if (added > 0) {
      onChange(next);
      notify(`已添加 ${added} 个组件，保存后需重启房间生效`, 'success');
    }
    setPaste('');
    setPasteError(error);
  };

  return (
    <Stack spacing={1.2}>
      <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap">
        {ids.length === 0 && (
          <Typography variant="body2" color="text.secondary">
            未设置房间组件
          </Typography>
        )}
        {ids.map(id => (
          <Chip key={id} label={details[id]?.name || id} onDelete={disabled ? undefined : () => remove(id)} />
        ))}
        {loading && <CircularProgress size={16} />}
      </Stack>

      <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} alignItems={{ xs: 'stretch', sm: 'center' }}>
        {onOpenComponentCenter && (
          <Button variant="outlined" size="small" onClick={onOpenComponentCenter} sx={{ flexShrink: 0 }}>
            在组件中心选择
          </Button>
        )}
        <TextField
          size="small"
          label="粘贴组件 ID"
          value={paste}
          onChange={event => {
            setPaste(event.target.value);
            setPasteError('');
          }}
          onKeyDown={event => {
            if (event.key === 'Enter') addPasted();
          }}
          disabled={disabled}
          placeholder="逗号或空格分隔"
          helperText="支持 19 位组件 ID；组件码请到组件中心搜索后加入"
          fullWidth
        />
        <Button variant="contained" size="small" onClick={addPasted} disabled={disabled || !paste.trim()}>
          添加
        </Button>
      </Stack>
      {pasteError && <Alert severity="warning">{pasteError}</Alert>}

      <Typography variant="caption" color="text.secondary">
        组件 ID 会写入开房请求，仅在大厅卡片展示；客户端可能下载但不会加载，实际加载的只有后端资源包。
        不需要账号已拥有。 最多 {MAX_ITEMS} 个，保存后需重启房间生效。
      </Typography>
    </Stack>
  );
}
