import React, { useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  List,
  ListItemButton,
  ListItemText,
  Radio,
} from '@mui/material';
import { ContentCopy } from '@mui/icons-material';
import Stack from './Stack.jsx';
import Typography from './Typography.jsx';
import { copyText } from './util.js';
import { useToast } from './App.jsx';
import {
  componentCode,
  componentImage,
  componentInitial,
  componentPriceLabel,
  componentSizeLabel,
  componentTypeLabel,
  isComponentFree,
} from './componentMeta.js';

const dialogPaper = { sx: { borderRadius: '12px' } };

function InfoRow({ label, children }) {
  return (
    <Stack direction="row" spacing={1} alignItems="flex-start">
      <Typography variant="caption" color="text.secondary" sx={{ width: 76, flexShrink: 0, pt: 0.4 }}>
        {label}
      </Typography>
      <Box sx={{ minWidth: 0, flexGrow: 1 }}>{children}</Box>
    </Stack>
  );
}

export default function ComponentDetailDialog({
  open,
  component,
  profiles = [],
  disabledProfileIDs = [],
  profileNames = [],
  owned = false,
  claiming = false,
  onClose,
  onAdd,
  onClaim,
  onOpenDeveloper,
}) {
  const notify = useToast();
  const [imageIndex, setImageIndex] = useState(0);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [profileID, setProfileID] = useState('');

  const images = useMemo(() => {
    if (!component) return [];
    if (component.images && component.images.length) return component.images;
    const single = componentImage(component);
    return single ? [single] : [];
  }, [component]);

  useEffect(() => {
    if (!open) return;
    setImageIndex(0);
    setPickerOpen(false);
    setProfileID(current => {
      if (profiles.some(profile => profile.id === current) && !disabledProfileIDs.includes(current)) {
        return current;
      }
      const first = profiles.find(profile => !disabledProfileIDs.includes(profile.id));
      return first?.id || profiles[0]?.id || '';
    });
  }, [open, component?.item_id]); // eslint-disable-line react-hooks/exhaustive-deps

  if (!component) return null;

  const code = componentCode(component);
  const image = images[imageIndex] || '';
  const free = isComponentFree(component);
  const selectedProfile = profiles.find(profile => profile.id === profileID) || null;
  const selectedContains = selectedProfile
    ? (selectedProfile.item_ids || []).map(String).includes(String(component.item_id))
    : false;

  const copy = async (value, label) => {
    if (!value) return;
    try {
      await copyText(String(value));
      notify(`${label}已复制`, 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  return (
    <>
      <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm" PaperProps={dialogPaper}>
        <DialogTitle sx={{ pb: 1 }}>{component.name || component.item_id}</DialogTitle>
        <DialogContent dividers>
          <Stack spacing={1.6}>
            <Box
              sx={{
                width: '100%',
                aspectRatio: '16 / 9',
                borderRadius: '8px',
                bgcolor: 'action.hover',
                backgroundImage: image ? `url("${image}")` : undefined,
                backgroundSize: 'cover',
                backgroundPosition: 'center',
                display: 'grid',
                placeItems: 'center',
                color: 'text.disabled',
                fontSize: 44,
                fontWeight: 800,
              }}
            >
              {!image && componentInitial(component)}
            </Box>
            {images.length > 1 && (
              <Stack direction="row" spacing={0.8} useFlexGap>
                {images.map((url, index) => (
                  <Box
                    key={`${url}-${index}`}
                    component="button"
                    type="button"
                    onClick={() => setImageIndex(index)}
                    sx={{
                      width: 64,
                      height: 40,
                      p: 0,
                      border: 2,
                      borderColor: index === imageIndex ? 'primary.main' : 'divider',
                      borderRadius: '6px',
                      backgroundImage: `url("${url}")`,
                      backgroundSize: 'cover',
                      backgroundPosition: 'center',
                      cursor: 'pointer',
                    }}
                  />
                ))}
              </Stack>
            )}

            <Stack direction="row" spacing={0.8} useFlexGap flexWrap="wrap">
              <Chip size="small" label={componentTypeLabel(component)} />
              <Chip
                size="small"
                label={componentPriceLabel(component)}
                color={free ? 'success' : 'default'}
                variant={free ? 'filled' : 'outlined'}
              />
              {owned && <Chip size="small" color="info" label="已拥有" />}
              {profileNames.map(name => (
                <Chip key={name} size="small" color="success" variant="outlined" label={`已加入：${name}`} />
              ))}
            </Stack>

            <Divider />

            <Stack spacing={1.1}>
              <InfoRow label="开发者">
                {component.developer ? (
                  <Button
                    size="small"
                    sx={{ px: 0, py: 0, minWidth: 0, textTransform: 'none' }}
                    onClick={() => {
                      onOpenDeveloper?.(component.developer);
                      onClose?.();
                    }}
                  >
                    查看 {component.developer} 的主页
                  </Button>
                ) : (
                  <Typography variant="body2" color="text.secondary">
                    未提供
                  </Typography>
                )}
              </InfoRow>
              <InfoRow label="大小">
                <Typography variant="body2">{componentSizeLabel(component.size) || '未知'}</Typography>
              </InfoRow>
              <InfoRow label="组件 ID">
                <Stack direction="row" spacing={1} alignItems="center" useFlexGap flexWrap="wrap">
                  <Typography variant="body2" sx={{ fontFamily: 'monospace', wordBreak: 'break-all' }}>
                    {component.item_id}
                  </Typography>
                  <Button
                    size="small"
                    startIcon={<ContentCopy fontSize="small" />}
                    onClick={() => copy(component.item_id, '组件 ID')}
                  >
                    复制
                  </Button>
                </Stack>
              </InfoRow>
              {code && (
                <InfoRow label="组件码">
                  <Stack direction="row" spacing={1} alignItems="center" useFlexGap flexWrap="wrap">
                    <Typography variant="body2" sx={{ fontFamily: 'monospace' }}>
                      {code}
                    </Typography>
                    <Button
                      size="small"
                      startIcon={<ContentCopy fontSize="small" />}
                      onClick={() => copy(code, '组件码')}
                    >
                      复制
                    </Button>
                  </Stack>
                </InfoRow>
              )}
            </Stack>

            <Alert severity="info">
              加入后组件 ID 会写入配置方案的开房请求，仅在大厅卡片展示；客户端可能下载但不会加载这些组件，
              实际加载的只有后端服务器的资源包。不需要账号已拥有。
            </Alert>
          </Stack>
        </DialogContent>
        <DialogActions sx={{ px: 2, py: 1.4, gap: 0.8, flexWrap: 'wrap' }}>
          <Button onClick={onClose} sx={{ mr: 'auto' }}>
            关闭
          </Button>
          {free && !owned && (
            <Button variant="outlined" onClick={() => onClaim?.(component)} disabled={claiming}>
              {claiming ? '领取中…' : '免费获取'}
            </Button>
          )}
          <Button
            variant="contained"
            disabled={!profiles.length}
            onClick={() => {
              setProfileID(current => {
                if (profiles.some(profile => profile.id === current) && !disabledProfileIDs.includes(current)) {
                  return current;
                }
                const first = profiles.find(profile => !disabledProfileIDs.includes(profile.id));
                return first?.id || profiles[0]?.id || '';
              });
              setPickerOpen(true);
            }}
          >
            加入配置方案
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={pickerOpen} onClose={() => setPickerOpen(false)} fullWidth maxWidth="xs" PaperProps={dialogPaper}>
        <DialogTitle>选择配置方案</DialogTitle>
        <DialogContent dividers>
          <List dense disablePadding>
            {profiles.map(profile => {
              const contains = (profile.item_ids || []).map(String).includes(String(component.item_id));
              const busy = disabledProfileIDs.includes(profile.id);
              return (
                <ListItemButton
                  key={profile.id}
                  selected={profileID === profile.id}
                  disabled={busy}
                  onClick={() => setProfileID(profile.id)}
                >
                  <Radio checked={profileID === profile.id} tabIndex={-1} disabled={busy} sx={{ mr: 0.5 }} />
                  <ListItemText
                    primary={profile.name}
                    secondary={
                      busy
                        ? '该方案有房间正在运行'
                        : contains
                          ? '已包含该组件'
                          : `${(profile.item_ids || []).length} 个组件`
                    }
                  />
                </ListItemButton>
              );
            })}
          </List>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setPickerOpen(false)}>取消</Button>
          <Button
            variant="contained"
            disabled={!selectedProfile || selectedContains || disabledProfileIDs.includes(selectedProfile.id)}
            onClick={() => {
              onAdd?.(profileID, component);
              setPickerOpen(false);
            }}
          >
            {selectedContains ? '已在方案中' : '加入'}
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
}
