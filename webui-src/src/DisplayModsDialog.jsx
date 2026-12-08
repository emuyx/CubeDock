import React, { useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Checkbox,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Typography,
} from '@mui/material';
import Stack from './Stack.jsx';
import { getAccountComponents, setAccountDisplayMods } from './api.js';
import { useToast } from './App.jsx';

const MAX_DISPLAY_MODS = 8;

export default function DisplayModsDialog({ open, index, account, onClose, onSaved }) {
  const notify = useToast();
  const [components, setComponents] = useState([]);
  const savedIDs = (account?.display_mod_ids || []).map(String).join(',');
  const [selected, setSelected] = useState(() => new Set((account?.display_mod_ids || []).map(String)));
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setSelected(new Set((account?.display_mod_ids || []).map(String)));
    setError('');
    setLoading(true);
    getAccountComponents(index)
      .then(result => setComponents(result.components || []))
      .catch(failure => setError(failure.message || '读取已购组件失败'))
      .finally(() => setLoading(false));
    // Only reset the draft when the account or its saved list changes, not on every status poll.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, index, savedIDs]);

  const toggle = id => {
    const key = String(id);
    setSelected(current => {
      const next = new Set(current);
      if (next.has(key)) {
        next.delete(key);
        return next;
      }
      if (next.size >= MAX_DISPLAY_MODS) {
        notify(`房间展示组件最多 ${MAX_DISPLAY_MODS} 个`, 'warning');
        return current;
      }
      next.add(key);
      return next;
    });
  };

  const save = async () => {
    setSaving(true);
    try {
      await setAccountDisplayMods(index, [...selected], account);
      notify('房间展示组件已保存；房间下次上线时生效', 'success');
      onSaved?.();
      onClose();
    } catch (failure) {
      notify(failure.message || '保存展示组件失败', 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>房间展示组件</DialogTitle>
      <DialogContent dividers>
        <Stack spacing={1.4}>
          <Alert severity="info">
            只在大厅房间卡片上展示组件名称/图标，不会让客户端下载或应用组件，也不代表后端已支持这些 Mod。
            组件来自该账号的已购列表；如需新增，请先在官方客户端领取/购买。
          </Alert>
          {loading && (
            <Stack alignItems="center" sx={{ py: 3 }}>
              <CircularProgress size={28} />
            </Stack>
          )}
          {error && <Alert severity="error">{error}</Alert>}
          {!loading && !error && components.length === 0 && (
            <Alert severity="warning">该账号暂未读取到已购组件。</Alert>
          )}
          {!loading && components.length > 0 && (
            <List dense disablePadding>
              {components.map(component => {
                const id = String(component.item_id);
                return (
                  <ListItemButton key={id} onClick={() => toggle(id)}>
                    <ListItemIcon sx={{ minWidth: 40 }}>
                      <Checkbox edge="start" checked={selected.has(id)} tabIndex={-1} disableRipple />
                    </ListItemIcon>
                    <ListItemText
                      primary={component.name || id}
                      secondary={[
                        component.developer,
                        component.size ? `${Math.round(Number(component.size) / 1024)} KB` : '',
                        component.diamond === 0 ? '免费' : '',
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    />
                  </ListItemButton>
                );
              })}
            </List>
          )}
          <Box>
            <Typography variant="caption" color="text.secondary">
              已选择 {selected.size} / {MAX_DISPLAY_MODS}
            </Typography>
          </Box>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>取消</Button>
        <Button variant="contained" onClick={save} disabled={saving || loading}>
          保存
        </Button>
      </DialogActions>
    </Dialog>
  );
}
