import React from 'react';
import { Box, Button, IconButton, TextField, Tooltip } from './ui/index.js';
import { Add, ArrowDownward, ArrowUpward, DeleteOutlined } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';

export const MAX_TRANSFER_TARGETS = 8;

// TransferTargetsField edits the transfer-mode limbo menu targets (S3): an
// ordered list of {name, address, note} entries, at most eight. The limbo form
// shows one button per target once auto_transfer is off.
export default function TransferTargetsField({ targets = [], disabled = false, error = '', onChange }) {
  const list = Array.isArray(targets) ? targets : [];
  const update = (index, patch) => {
    onChange(list.map((target, position) => (position === index ? { ...target, ...patch } : target)));
  };
  const move = (index, delta) => {
    const next = [...list];
    const [item] = next.splice(index, 1);
    next.splice(index + delta, 0, item);
    onChange(next);
  };
  const remove = index => onChange(list.filter((_, position) => position !== index));
  const add = () => onChange([...list, { name: '', address: '', note: '' }]);

  return (
    <Stack spacing={1.2}>
      <Stack direction="row" justifyContent="space-between" alignItems="baseline">
        <Typography variant="subtitle2">转服目标菜单（最多 {MAX_TRANSFER_TARGETS} 个）</Typography>
        <Typography variant="caption" color="text.secondary">
          {list.length}/{MAX_TRANSFER_TARGETS}
        </Typography>
      </Stack>
      <Typography variant="caption" color="text.secondary" display="block">
        关闭「自动转服」后，提示页面会为每个目标显示一个按钮；玩家点哪个按钮就转服到哪个地址。留空时使用上面的「服务器地址」。
      </Typography>
      {list.length === 0 && (
        <Typography variant="caption" color="text.secondary" display="block">
          尚未配置目标。
        </Typography>
      )}
      {list.map((target, index) => (
        <Stack
          key={index}
          direction={{ xs: 'column', sm: 'row' }}
          spacing={1}
          alignItems={{ sm: 'center' }}
          data-testid={`transfer-target-${index + 1}`}
        >
          <TextField
            size="small"
            label={`目标 ${index + 1} 名称`}
            value={target.name ?? ''}
            onChange={event => update(index, { name: event.target.value })}
            disabled={disabled}
            sx={{ flex: '0 1 170px' }}
            slotProps={{ htmlInput: { maxLength: 24 } }}
          />
          <TextField
            size="small"
            label={`目标 ${index + 1} 地址 (IP:端口)`}
            value={target.address ?? ''}
            onChange={event => update(index, { address: event.target.value })}
            disabled={disabled}
            sx={{ flex: '1 1 210px' }}
          />
          <TextField
            size="small"
            label={`目标 ${index + 1} 备注（可选）`}
            value={target.note ?? ''}
            onChange={event => update(index, { note: event.target.value })}
            disabled={disabled}
            sx={{ flex: '1 1 160px' }}
            slotProps={{ htmlInput: { maxLength: 64 } }}
          />
          <Stack direction="row" spacing={0.25}>
            <Tooltip title="上移">
              <span>
                <IconButton
                  size="small"
                  aria-label={`上移目标 ${index + 1}`}
                  disabled={disabled || index === 0}
                  onClick={() => move(index, -1)}
                >
                  <ArrowUpward fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
            <Tooltip title="下移">
              <span>
                <IconButton
                  size="small"
                  aria-label={`下移目标 ${index + 1}`}
                  disabled={disabled || index === list.length - 1}
                  onClick={() => move(index, 1)}
                >
                  <ArrowDownward fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
            <Tooltip title="删除目标">
              <span>
                <IconButton
                  size="small"
                  color="error"
                  aria-label={`删除目标 ${index + 1}`}
                  disabled={disabled}
                  onClick={() => remove(index)}
                >
                  <DeleteOutlined fontSize="small" />
                </IconButton>
              </span>
            </Tooltip>
          </Stack>
        </Stack>
      ))}
      <Box>
        <Button
          size="small"
          variant="outlined"
          startIcon={<Add />}
          disabled={disabled || list.length >= MAX_TRANSFER_TARGETS}
          onClick={add}
        >
          添加转服目标
        </Button>
      </Box>
      {error && (
        <Typography variant="caption" color="error" display="block">
          {error}
        </Typography>
      )}
    </Stack>
  );
}
