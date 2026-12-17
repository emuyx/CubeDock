import React, { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Checkbox,
  CircularProgress,
  FormControlLabel,
  IconButton,
  InputAdornment,
  TextField,
  Tooltip,
  useMediaQuery,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { isAppMode } from './appMode.js';
import {
  ArrowForward,
  DarkMode,
  HideImage,
  LightMode,
  LockOutlined,
  Tune,
  Visibility,
  VisibilityOff,
  Wallpaper,
} from './ui/index.js';
import { completeSetup, getSetupStatus, login } from './api.js';
import { getStored, removeStored, setStored } from './util.js';
import AppearanceDialog from './AppearanceSettings.jsx';

const ADMIN_REMEMBER_KEY = 'cubedock-admin-remember';

function readRememberedAdmin() {
  try {
    const raw = getStored(ADMIN_REMEMBER_KEY, '');
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed.username !== 'string' || typeof parsed.password !== 'string') return null;
    return parsed;
  } catch {
    return null;
  }
}

function saveRememberedAdmin(enabled, username, password) {
  if (enabled) {
    setStored(ADMIN_REMEMBER_KEY, JSON.stringify({ username, password }));
  } else {
    removeStored(ADMIN_REMEMBER_KEY);
  }
}

export default function LoginView({ mode, toggleMode, background, toggleBackground }) {
  const appMode = isAppMode();
  const shortScreen = useMediaQuery('(max-height: 720px)');
  const compact = appMode && shortScreen;
  const [setup, setSetup] = useState(null);
  const [remembered] = useState(() => readRememberedAdmin());
  const [username, setUsername] = useState(remembered?.username || 'admin');
  const [password, setPassword] = useState(remembered?.password || '');
  const [remember, setRemember] = useState(!!remembered);
  const [setupUsername, setSetupUsername] = useState(remembered?.username || 'admin');
  const [setupPassword, setSetupPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  const [show, setShow] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [statusError, setStatusError] = useState('');
  const [appearanceOpen, setAppearanceOpen] = useState(false);

  const loadStatus = useCallback(async () => {
    setStatusError('');
    // The browser may open before the first HTTP response is ready. Retry a
    // few times instead of falling back to the login form: a first-run server
    // with no admin.json must show the setup form, not a password prompt.
    for (let attempt = 0; attempt < 3; attempt += 1) {
      try {
        const status = await getSetupStatus();
        setSetup(status);
        if (status.username) {
          if (!remembered?.username) setUsername(status.username);
          setSetupUsername(status.username);
        }
        return;
      } catch (failure) {
        if (attempt === 2) {
          setStatusError(failure.message || '读取初始化状态失败');
          return;
        }
        await new Promise(resolve => setTimeout(resolve, 500 * (attempt + 1)));
      }
    }
  }, [remembered]);

  useEffect(() => {
    loadStatus();
  }, [loadStatus]);

  const setupMode = !!setup?.required;

  const submitLogin = async event => {
    event.preventDefault();
    setBusy(true);
    setError('');
    try {
      await login(username.trim(), password);
      saveRememberedAdmin(remember, username.trim(), password);
      setPassword('');
      window.location.replace('/');
    } catch (failure) {
      setError(failure.message || '登录失败');
      setBusy(false);
    }
  };

  const submitSetup = async event => {
    event.preventDefault();
    setError('');
    if (!setup?.local) {
      setError('初始化只允许在运行 CubeDock 的电脑上完成。');
      return;
    }
    if (setupPassword !== confirm) {
      setError('两次输入的密码不一致');
      return;
    }
    setBusy(true);
    try {
      await completeSetup(setupUsername.trim(), setupPassword, confirm);
      saveRememberedAdmin(remember, setupUsername.trim(), setupPassword);
      // A freshly created administrator should see the room setup wizard even
      // if this browser previously dismissed it for another install.
      removeStored('cubedock-setup-done');
      window.location.replace('/');
    } catch (failure) {
      setError(failure.message || '创建管理员账户失败');
      setBusy(false);
    }
  };

  const passwordField = (label, value, onChange, autoComplete) => (
    <TextField
      label={label}
      type={show ? 'text' : 'password'}
      value={value}
      onChange={event => onChange(event.target.value)}
      autoComplete={autoComplete}
      fullWidth
      required
      size={appMode ? 'small' : 'medium'}
      slotProps={{
        input: {
          endAdornment: (
            <InputAdornment position="end">
              <IconButton onClick={() => setShow(current => !current)} edge="end" aria-label="显示或隐藏密码">
                {show ? <VisibilityOff /> : <Visibility />}
              </IconButton>
            </InputAdornment>
          ),
        },
      }}
    />
  );

  return (
    <Box
      className="cubedock-auth"
      sx={{
        minHeight: '100dvh',
        height: appMode ? '100dvh' : undefined,
        overflowY: appMode ? 'auto' : undefined,
        overscrollBehavior: appMode ? 'contain' : undefined,
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        p: compact ? 1 : appMode ? 1.5 : 2,
        pt: appMode ? 'calc(var(--cd-inset-top) + 12px)' : 2,
        pb: appMode ? 'calc(var(--cd-inset-bottom) + 12px)' : 2,
        position: 'relative',
      }}
    >
      <Stack
        direction="row"
        spacing={0.5}
        sx={{ position: 'absolute', top: appMode ? 'calc(24px + var(--cd-inset-top))' : 18, right: 18 }}
      >
        <Tooltip title="外观设置">
          <IconButton aria-label="外观设置" onClick={() => setAppearanceOpen(true)}>
            <Tune />
          </IconButton>
        </Tooltip>
        {!appMode && (
          <Tooltip title={background ? '隐藏星空背景' : '显示星空背景'}>
            <IconButton
              onClick={toggleBackground}
              color={background ? 'primary' : 'default'}
              aria-label={background ? '隐藏星空背景' : '显示星空背景'}
            >
              {background ? <Wallpaper /> : <HideImage />}
            </IconButton>
          </Tooltip>
        )}
        <Tooltip title={mode === 'dark' ? '切换浅色主题' : '切换深色主题'}>
          <IconButton onClick={toggleMode}>{mode === 'dark' ? <LightMode /> : <DarkMode />}</IconButton>
        </Tooltip>
      </Stack>
      <Card
        className="cd-glass"
        sx={{
          width: '100%',
          maxWidth: 470,
          borderRadius: appMode ? 2 : undefined,
          boxShadow: appMode ? 'none' : '0 24px 70px rgba(120, 80, 140, .18)',
          my: appMode ? 'auto' : 0,
        }}
      >
        <CardContent sx={{ p: compact ? 1.2 : appMode ? 1.5 : { xs: 3, sm: 4.5 } }}>
          <Stack spacing={compact ? 1.2 : appMode ? 1.5 : 3.2}>
            <Stack direction="row" spacing={1.6} alignItems="center">
              <Box
                component="img"
                src="icon.svg"
                alt=""
                draggable={false}
                sx={{
                  width: appMode ? 36 : 46,
                  height: appMode ? 36 : 46,
                  borderRadius: 3,
                  flexShrink: 0,
                  boxShadow: appMode ? 'none' : '0 10px 30px rgba(198,180,255,.35)',
                }}
              />
              <Box>
                <Typography variant="h6" fontWeight={850}>
                  CubeDock <span style={{ fontWeight: 500, opacity: 0.72 }}>方块码头</span>
                </Typography>
                {!appMode && (
                  <Typography variant="caption" color="text.secondary" letterSpacing=".08em">
                    DOCK CONSOLE
                  </Typography>
                )}
              </Box>
            </Stack>
            <Box>
              <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 1 }}>
                <LockOutlined color="primary" fontSize="small" />
                <Typography variant="overline" color="primary" fontWeight={800}>
                  {setupMode ? '管理员初始化' : '管理员登录'}
                </Typography>
              </Stack>
              <Typography variant="h4" sx={{ letterSpacing: '-0.035em' }}>
                {setupMode ? '先创建管理员账户' : '连接世界，从这里开始'}
              </Typography>
              {!compact && (
                <Typography color="text.secondary" sx={{ mt: 1 }}>
                  {setupMode
                    ? '账号和密码只保存在本机，之后用它登录控制台。'
                    : '管理网易账号、本地联机房间和网易协议服务器。'}
                </Typography>
              )}
            </Box>

            {statusError && !setup ? (
              <Stack spacing={1.5}>
                <Alert severity="error">{statusError}</Alert>
                <Button variant="outlined" onClick={loadStatus}>
                  重试读取初始化状态
                </Button>
                <Typography variant="caption" color="text.secondary">
                  如果控制台提示“管理员账户尚未创建”，请确认浏览器打开的是同一个端口，并确认程序已完全重启。
                </Typography>
              </Stack>
            ) : !setup ? (
              <Box sx={{ py: 4, display: 'grid', placeItems: 'center' }}>
                <CircularProgress />
              </Box>
            ) : setupMode ? (
              <Box component="form" onSubmit={submitSetup}>
                <Stack spacing={appMode ? 1.5 : 2}>
                  <TextField
                    label="管理员账号"
                    value={setupUsername}
                    onChange={event => setSetupUsername(event.target.value)}
                    autoComplete="username"
                    fullWidth
                    required
                    autoFocus={!appMode}
                    size={appMode ? 'small' : 'medium'}
                    helperText="用于登录，不能包含空格；建议不要继续使用默认的 admin"
                  />
                  {passwordField('设置密码', setupPassword, setSetupPassword, 'new-password')}
                  {passwordField('确认密码', confirm, setConfirm, 'new-password')}
                  <FormControlLabel
                    control={<Checkbox checked={remember} onChange={event => setRemember(event.target.checked)} />}
                    label="记住管理员密码"
                  />
                  {!compact && (
                    <Typography variant="caption" color="text.secondary">
                      勾选后，账号和密码会保存在此浏览器；共用电脑请勿勾选。 密码为 8–72
                      字节。请妥善保存，忘记后只能在本机删除管理员凭据并重新初始化。
                    </Typography>
                  )}
                  {!setup.local && (
                    <Alert severity="warning">
                      初始化只允许在运行 CubeDock 的电脑上完成。请在本机打开控制台完成设置。
                    </Alert>
                  )}
                  {error && <Alert severity="error">{error}</Alert>}
                  <Button
                    type="submit"
                    variant="contained"
                    size="large"
                    disabled={busy || !setup.local}
                    endIcon={<ArrowForward />}
                  >
                    {busy ? '正在创建…' : '创建管理员并进入'}
                  </Button>
                </Stack>
              </Box>
            ) : (
              <Box component="form" onSubmit={submitLogin}>
                <Stack spacing={appMode ? 1.5 : 2}>
                  <TextField
                    label="管理员账号"
                    value={username}
                    onChange={event => setUsername(event.target.value)}
                    autoComplete="username"
                    fullWidth
                    required
                    size={appMode ? 'small' : 'medium'}
                  />
                  <TextField
                    label="登录密码"
                    type={show ? 'text' : 'password'}
                    value={password}
                    onChange={event => setPassword(event.target.value)}
                    autoComplete="current-password"
                    fullWidth
                    required
                    autoFocus={!appMode}
                    slotProps={{
                      input: {
                        endAdornment: (
                          <InputAdornment position="end">
                            <IconButton
                              onClick={() => setShow(current => !current)}
                              edge="end"
                              aria-label="显示或隐藏密码"
                            >
                              {show ? <VisibilityOff /> : <Visibility />}
                            </IconButton>
                          </InputAdornment>
                        ),
                      },
                    }}
                  />
                  <FormControlLabel
                    control={<Checkbox checked={remember} onChange={event => setRemember(event.target.checked)} />}
                    label="记住密码（仅保存在此浏览器）"
                  />
                  {error && <Alert severity="error">{error}</Alert>}
                  <Button type="submit" variant="contained" size="large" disabled={busy} endIcon={<ArrowForward />}>
                    {busy ? '正在验证…' : '登录控制台'}
                  </Button>
                </Stack>
              </Box>
            )}

            <Typography variant="body2" color="text.secondary">
              {setupMode
                ? '初始化只允许在运行 CubeDock 的这台电脑上完成。'
                : '忘记密码：停止程序后备份并删除数据目录中的 admin.json，重启后在控制台重新创建管理员账户。'}
            </Typography>
          </Stack>
        </CardContent>
      </Card>
      <AppearanceDialog open={appearanceOpen} onClose={() => setAppearanceOpen(false)} />
    </Box>
  );
}
