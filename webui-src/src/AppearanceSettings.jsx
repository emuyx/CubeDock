import React from 'react';
import {
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  Stack,
  Switch,
  ToggleButton,
  ToggleButtonGroup,
} from './ui/index.js';
import Typography from './Typography.jsx';
import { useAppearance } from './appearance.js';
import { isAppMode } from './appMode.js';

export function AppearanceSettings() {
  const { themePref, mode, animations, glass, background, setThemePref, setAnimations, setGlass, setBackground } =
    useAppearance();
  const appMode = isAppMode();

  return (
    <Stack spacing={2.4}>
      <Stack spacing={0.8}>
        <Typography variant="subtitle2" fontWeight={750}>
          主题模式
        </Typography>
        <ToggleButtonGroup
          exclusive
          fullWidth
          size="small"
          value={themePref}
          onChange={(_, next) => next && setThemePref(next)}
          aria-label="主题模式"
        >
          <ToggleButton value="dark">深色</ToggleButton>
          <ToggleButton value="light">浅色</ToggleButton>
          <ToggleButton value="system">跟随系统</ToggleButton>
        </ToggleButtonGroup>
        <Typography variant="caption" color="text.secondary">
          当前生效：{mode === 'dark' ? '深色' : '浅色'}。跟随系统时，
          {appMode ? '手机 App 跟随系统外观设置。' : '桌面网页跟随浏览器/系统外观设置。'}
        </Typography>
      </Stack>

      <Stack spacing={0.8}>
        <Typography variant="subtitle2" fontWeight={750}>
          玻璃效果
        </Typography>
        <ToggleButtonGroup
          exclusive
          fullWidth
          size="small"
          value={glass}
          onChange={(_, next) => next && setGlass(next)}
          aria-label="玻璃效果"
        >
          <ToggleButton value="auto">自动</ToggleButton>
          <ToggleButton value="lite">轻量玻璃</ToggleButton>
          <ToggleButton value="frosted">毛玻璃</ToggleButton>
          <ToggleButton value="liquid">液体玻璃</ToggleButton>
          <ToggleButton value="off">关闭</ToggleButton>
        </ToggleButtonGroup>
        <Typography variant="caption" color="text.secondary">
          {glass === 'auto'
            ? '自动（默认）：根据设备内存、CPU 核心数与系统「减少透明」偏好选择；低端设备自动改用不透明表面，中端设备使用轻量玻璃。'
            : glass === 'lite'
              ? '轻量玻璃：较小的模糊半径，适合中端设备。'
              : glass === 'frosted'
                ? '毛玻璃：磨砂模糊与柔和描边，性能均衡。'
                : glass === 'liquid'
                  ? '液体玻璃：更通透的高光、随指针移动的反光与胶囊式圆角控件。'
                  : '关闭：使用不透明纯色表面，不进行背景模糊。'}
        </Typography>
      </Stack>

      <Stack spacing={0.4}>
        <FormControlLabel
          control={<Switch checked={animations} onChange={event => setAnimations(event.target.checked)} />}
          label="界面动画与过渡效果"
        />
        <Typography variant="caption" color="text.secondary" sx={{ ml: 6 }}>
          关闭后页面切换、弹窗、菜单等不再播放动画（系统“减少动态效果”设置始终生效）。
        </Typography>
      </Stack>

      <Stack spacing={0.4}>
        <FormControlLabel
          control={<Switch checked={background} onChange={event => setBackground(event.target.checked)} />}
          label="星空背景"
        />
        <Typography variant="caption" color="text.secondary" sx={{ ml: 6 }}>
          桌面/网页显示星空背景；关闭后使用纯色渐变背景。
        </Typography>
      </Stack>
    </Stack>
  );
}

export default function AppearanceDialog({ open, onClose }) {
  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="xs">
      <DialogTitle>外观设置</DialogTitle>
      <DialogContent>
        <AppearanceSettings />
      </DialogContent>
      <DialogActions>
        <Button variant="contained" onClick={onClose}>
          完成
        </Button>
      </DialogActions>
    </Dialog>
  );
}
