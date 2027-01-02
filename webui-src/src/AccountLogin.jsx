import React, { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Checkbox,
  Divider,
  FormControlLabel,
  IconButton,
  InputAdornment,
  MenuItem,
  Tab,
  TabPanel,
  Tabs,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { ContentCopy, Visibility, VisibilityOff } from './ui/index.js';
import { api, getSavedPassword, saveAccountPassword } from './api.js';
import { useToast } from './App.jsx';
import { copyText } from './util.js';
import NameAccountForm from './NameAccountForm.jsx';

const normalizePlatform = value => (value === 'mobile_netease' || value === 'mobile_4399' ? value : 'interop');

const CAPTCHA_IMAGE_TYPES = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp']);
const safeCaptchaType = value => (CAPTCHA_IMAGE_TYPES.has(value) ? value : 'image/png');

// Only render http(s) links returned by the backend as clickable anchors.
function safeVerifyURL(value) {
  if (!value) return '';
  try {
    const parsed = new URL(value);
    return parsed.protocol === 'https:' || parsed.protocol === 'http:' ? parsed.href : '';
  } catch {
    return '';
  }
}

export default function AccountLogin({
  onAdded,
  compact = false,
  wizard = false,
  replaceIndex = null,
  initialEmail = '',
  profiles = [],
  defaultProfileId = '',
  initialProfileId = '',
  initialAuthMethod = '',
}) {
  const notify = useToast();
  const [mode, setMode] = useState('password');
  const [platform, setPlatform] = useState(normalizePlatform(initialAuthMethod));
  const [email, setEmail] = useState(initialEmail);
  const [profileId, setProfileId] = useState(initialProfileId || defaultProfileId || profiles[0]?.id || '');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [rememberPassword, setRememberPassword] = useState(false);
  const [savedPassword, setSavedPassword] = useState(false);
  const [label, setLabel] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [verifyURL, setVerifyURL] = useState('');
  const [sauth, setSauth] = useState('');
  const [sauthLabel, setSauthLabel] = useState('');
  const [sauthBusy, setSauthBusy] = useState(false);
  const [sauthError, setSauthError] = useState('');
  const [sauthProfile, setSauthProfile] = useState(null);
  const [captchaID, setCaptchaID] = useState('');
  const [captchaImage, setCaptchaImage] = useState('');
  const [captchaImageType, setCaptchaImageType] = useState('image/png');
  const [captchaInput, setCaptchaInput] = useState('');
  const [captchaMessage, setCaptchaMessage] = useState('');
  const [pendingName, setPendingName] = useState(null);
  const requestRef = useRef(false);
  const importRef = useRef(false);

  const platformLabel =
    platform === 'mobile_netease' ? '网易手游' : platform === 'mobile_4399' ? '4399 手游' : '基岩互通版';
  const locked = busy || sauthBusy;

  useEffect(() => {
    if (initialEmail) setEmail(initialEmail);
  }, [initialEmail, replaceIndex]);

  useEffect(() => {
    setPlatform(normalizePlatform(initialAuthMethod));
  }, [initialAuthMethod, replaceIndex]);

  useEffect(() => {
    const next = initialProfileId || defaultProfileId || profiles[0]?.id || '';
    if (next) setProfileId(current => current || next);
  }, [initialProfileId, defaultProfileId, profiles]);

  useEffect(() => {
    let active = true;
    setSavedPassword(false);
    setPassword('');
    setRememberPassword(false);
    if (replaceIndex === null || replaceIndex === undefined) {
      return undefined;
    }
    getSavedPassword(replaceIndex)
      .then(result => {
        // The server only reports whether a password is saved, never the
        // plaintext itself; an empty password field reuses it server-side.
        if (!active || !result?.saved) return;
        setSavedPassword(true);
        setRememberPassword(true);
      })
      .catch(() => {
        /* 没有本地密码或读取失败时继续手输 */
      });
    return () => {
      active = false;
    };
  }, [replaceIndex]);

  const persistPassword = async (index, value) => {
    if (index === null || index === undefined || index < 0) return;
    try {
      if (rememberPassword && value) await saveAccountPassword(index, value);
      // Only an explicitly typed password may clear the saved one; leaving the
      // field empty on update-login keeps the password already stored.
      else if (replaceIndex !== null && value) await saveAccountPassword(index, '');
    } catch {
      /* 保存密码是可选功能，失败不影响登录 */
    }
  };

  const clearCaptcha = () => {
    setCaptchaID('');
    setCaptchaImage('');
    setCaptchaImageType('image/png');
    setCaptchaInput('');
    setCaptchaMessage('');
  };

  const changePlatform = (_, next) => {
    if (!next || next === platform) return;
    setPlatform(next);
    setError('');
    setMessage('');
    setVerifyURL('');
    setSauth('');
    setSauthLabel('');
    setSauthError('');
    setSauthProfile(null);
    setPendingName(null);
    clearCaptcha();
  };

  const changeMode = (_, next) => {
    if (!next) return;
    setMode(next);
  };

  const runLogin = async () => {
    if (requestRef.current) return;
    const is4399 = platform === 'mobile_4399';
    const credentials = {
      [is4399 ? 'username' : 'email']: email.trim(),
      password,
      label: label.trim(),
      profile_id: profileId,
    };
    if (is4399) {
      if (captchaID) credentials.captcha_id = captchaID;
      if (captchaInput.trim()) credentials.captcha = captchaInput.trim();
    }
    if (replaceIndex !== null) credentials.index = replaceIndex;
    const useSavedPassword = replaceIndex !== null && savedPassword && !credentials.password;
    if (!credentials[is4399 ? 'username' : 'email'] || (!credentials.password && !useSavedPassword)) {
      setError(is4399 ? '请填写 4399 账号和密码' : '请填写网易邮箱和密码');
      return;
    }
    const submittedPassword = password;
    requestRef.current = true;
    setBusy(true);
    setError('');
    setMessage('');
    setVerifyURL('');
    try {
      const endpoint =
        platform === 'mobile_4399'
          ? 'session/4399-login'
          : platform === 'mobile_netease'
            ? 'session/mobile-login'
            : 'session/interop-login';
      const result = await api(endpoint, credentials);
      if (result.status === 'need_captcha') {
        setCaptchaID(result.captcha_id || '');
        setCaptchaImage(result.captcha_image || '');
        setCaptchaImageType(safeCaptchaType(result.captcha_image_type));
        setCaptchaInput('');
        setCaptchaMessage(result.message || '请输入图形验证码');
        return;
      }
      if (result.status === 'need_verify') {
        setVerifyURL(current => result.verify_url || current || '');
        setMessage(result.message || '需要完成网易安全验证');
        return;
      }
      if (result.status === 'need_name') {
        await persistPassword(result.index, submittedPassword);
        setPendingName(result);
        setMessage(result.message || '该账号还没有游戏名');
        setPassword('');
        return;
      }
      await persistPassword(result.index, submittedPassword);
      clearCaptcha();
      setVerifyURL('');
      setMessage('');
      notify(
        replaceIndex !== null
          ? `已更新房间 ${(result.index ?? replaceIndex) + 1} 的登录：${result.name}`
          : `已添加${platformLabel}账号：${result.name} → 房间 ${(result.index ?? 0) + 1}`,
        'success',
      );
      setPassword('');
      if (onAdded) onAdded(result);
    } catch (failure) {
      const text = failure.message || `${platformLabel}直登失败`;
      if (is4399 && failure.code === 'captcha') {
        // Keep the captcha panel visible so the operator can retry without
        // restarting the whole login flow. A new challenge replaces it.
        setCaptchaMessage(text);
      }
      setError(text);
    } finally {
      requestRef.current = false;
      setBusy(false);
    }
  };

  const importSauth = async () => {
    if (importRef.current) return;
    const value = sauth.trim();
    if (!value) {
      setSauthError('请粘贴登录凭证');
      return;
    }
    importRef.current = true;
    setSauthBusy(true);
    setSauthError('');
    setSauthProfile(null);
    try {
      const payload = {
        sauth: value,
        auth_method: platform,
        label: sauthLabel.trim(),
        profile_id: profileId,
      };
      if (replaceIndex !== null) payload.index = replaceIndex;
      const result = await api('session/import', payload);
      if (result.status === 'need_name') {
        setPendingName(result);
        setSauth('');
        setSauthLabel('');
        return;
      }
      notify(
        replaceIndex !== null
          ? `已更新房间 ${(result.index ?? replaceIndex) + 1} 的登录：${result.name}`
          : `已导入${platformLabel}会话：${result.name} → 房间 ${(result.index ?? 0) + 1}`,
        'success',
      );
      setSauthProfile(result);
      setSauth('');
      setSauthLabel('');
      if (onAdded) onAdded(result);
    } catch (failure) {
      setSauthError(failure.message || `${platformLabel}会话验证失败`);
    } finally {
      importRef.current = false;
      setSauthBusy(false);
    }
  };

  const copyVerify = async () => {
    try {
      await copyText(verifyURL);
      notify('验证链接已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const copyError = async text => {
    if (!text) return;
    try {
      await copyText(text);
      notify('完整错误已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const errorAlert = text => (
    <Alert severity="error">
      <Stack
        direction={{ xs: 'column', sm: 'row' }}
        spacing={1}
        alignItems={{ xs: 'stretch', sm: 'flex-start' }}
        justifyContent="space-between"
      >
        <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word', flex: 1 }}>
          {text}
        </Typography>
        <Button
          size="small"
          color="inherit"
          startIcon={<ContentCopy />}
          onClick={() => copyError(text)}
          sx={{ flexShrink: 0, whiteSpace: 'nowrap', alignSelf: { xs: 'flex-end', sm: 'auto' } }}
        >
          复制完整错误
        </Button>
      </Stack>
    </Alert>
  );

  const verifyLink = safeVerifyURL(verifyURL);

  const profileField = profiles.length > 0 && (
    <TextField
      select
      size="small"
      label="配置方案"
      value={profileId}
      onChange={event => setProfileId(event.target.value)}
      fullWidth
      helperText="这个网易账号使用哪套服务器和房间设置"
    >
      {profiles.map(profile => (
        <MenuItem key={profile.id} value={profile.id}>
          {profile.name}（{profile.connection_mode === 'transfer' ? '转服' : '代理'} · {profile.upstream}）
        </MenuItem>
      ))}
    </TextField>
  );

  const passwordPanel = (
    <Stack spacing={1.6}>
      {!wizard && profileField}
      <TextField
        label={platform === 'mobile_4399' ? '4399 账号' : '网易邮箱'}
        type={platform === 'mobile_4399' ? 'text' : 'email'}
        value={email}
        onChange={event => setEmail(event.target.value)}
        autoComplete="off"
        fullWidth
      />
      <TextField
        label="密码"
        type={showPassword ? 'text' : 'password'}
        value={password}
        onChange={event => setPassword(event.target.value)}
        placeholder={savedPassword ? '留空则使用已保存的密码' : ''}
        helperText={savedPassword ? '已保存本机密码：留空密码将使用已保存的密码登录' : ''}
        autoComplete="new-password"
        fullWidth
        slotProps={{
          input: {
            endAdornment: (
              <InputAdornment position="end">
                <IconButton edge="end" onClick={() => setShowPassword(current => !current)} aria-label="显示或隐藏密码">
                  {showPassword ? <VisibilityOff /> : <Visibility />}
                </IconButton>
              </InputAdornment>
            ),
          },
        }}
      />
      {!wizard && (
        <Box>
          <FormControlLabel
            control={
              <Checkbox
                size="small"
                checked={rememberPassword}
                onChange={event => setRememberPassword(event.target.checked)}
              />
            }
            label={
              <Typography variant="caption" color="text.secondary">
                在本机保存密码（仅保存在当前设备）
              </Typography>
            }
          />
          {savedPassword && (
            <Typography variant="caption" color="success.main" display="block">
              本机已保存该账号的密码；留空密码即可直接登录（不需要重新输入）
            </Typography>
          )}
        </Box>
      )}
      {platform === 'mobile_4399' && captchaImage && (
        <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.2} alignItems={{ xs: 'stretch', sm: 'center' }}>
          <Box
            component="img"
            src={`data:${captchaImageType || 'image/png'};base64,${captchaImage}`}
            alt="4399 图形验证码"
            sx={{
              width: 148,
              height: 'auto',
              borderRadius: 1,
              bgcolor: '#fff',
              p: 0.5,
              alignSelf: 'flex-start',
            }}
          />
          <TextField
            size="small"
            label="图形验证码"
            value={captchaInput}
            onChange={event => setCaptchaInput(event.target.value)}
            fullWidth
            helperText={captchaMessage}
          />
        </Stack>
      )}
      {!wizard && (
        <TextField
          size="small"
          label="备注（可选）"
          value={label}
          onChange={event => setLabel(event.target.value)}
          fullWidth
        />
      )}
      <Button variant="contained" onClick={runLogin} disabled={busy} fullWidth>
        {busy ? (replaceIndex !== null ? '更新中…' : '登录中…') : replaceIndex !== null ? '登录并更新' : '登录并添加'}
      </Button>
      {verifyURL && (
        <Alert severity="warning">
          <Stack spacing={1.2}>
            <Typography variant="body2">{message || '网易要求完成一次安全验证。'}</Typography>
            <Typography variant="body2">
              请点击下方按钮完成验证，然后回到这里再次点击
              {replaceIndex !== null ? '「登录并更新」' : '「登录并添加」'}。 CubeDock
              不会自动重试，也不会在后台重复登录。
            </Typography>
            <TextField
              value={verifyURL}
              multiline
              minRows={2}
              maxRows={4}
              fullWidth
              slotProps={{ input: { readOnly: true } }}
              sx={{ '& textarea': { fontFamily: 'ui-monospace, monospace', fontSize: 12 } }}
            />
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} flexWrap="wrap" useFlexGap>
              {verifyLink && (
                <Button variant="contained" color="warning" href={verifyLink} target="_blank" rel="noopener noreferrer">
                  打开网易验证页面
                </Button>
              )}
              <Button variant="outlined" color="warning" startIcon={<ContentCopy />} onClick={copyVerify}>
                复制链接
              </Button>
              <Button
                variant="outlined"
                color="warning"
                startIcon={<ContentCopy />}
                onClick={() => copyError([message, verifyURL].filter(Boolean).join('\n'))}
              >
                复制完整信息
              </Button>
            </Stack>
          </Stack>
        </Alert>
      )}
      {!verifyURL && message && <Alert severity="warning">{message}</Alert>}
      {error && errorAlert(error)}
      {!wizard && (
        <Typography variant="caption" color="text.secondary">
          默认不保存密码；勾选后仅保存在本机，凭据过期时开房会自动用保存的密码更新登录（需要安全验证或图形验证码时仍需手动更新）。保存失败不会影响登录。
        </Typography>
      )}
    </Stack>
  );

  const sauthPanel = (
    <Stack spacing={1.6}>
      {!wizard && profileField}
      {!wizard && (
        <Typography variant="caption" color="text.secondary">
          已有 {platformLabel} 登录凭证时，可直接粘贴 sauth 会话导入。
        </Typography>
      )}
      <TextField
        multiline
        minRows={wizard ? 3 : 4}
        maxRows={10}
        label={
          platform === 'mobile_netease'
            ? '手游 sauth/session JSON'
            : platform === 'mobile_4399'
              ? '4399 手游 sauth/session JSON'
              : '登录凭证（互通版 sauth 会话）'
        }
        placeholder={
          platform === 'mobile_netease'
            ? '粘贴包含 platform=ad、app_channel、sessionid、access_token 的 JSON'
            : platform === 'mobile_4399'
              ? '粘贴包含 platform=ad、app_channel=4399com、sessionid、access_token 的 JSON'
              : '每行一个会话，或粘贴完整 JSON'
        }
        value={sauth}
        onChange={event => setSauth(event.target.value)}
        fullWidth
        sx={{ '& textarea': { fontFamily: 'ui-monospace, monospace', fontSize: 12 } }}
      />
      {!wizard && (
        <TextField
          size="small"
          label="备注（可选）"
          value={sauthLabel}
          onChange={event => setSauthLabel(event.target.value)}
          fullWidth
        />
      )}
      <Button variant="contained" onClick={importSauth} disabled={sauthBusy} fullWidth>
        {sauthBusy ? '验证中…' : replaceIndex !== null ? '验证并更新' : '验证并添加'}
      </Button>
      {sauthProfile && (
        <Alert severity="success" sx={{ wordBreak: 'break-word' }}>
          游戏名：<b>{sauthProfile.name}</b>
          {sauthProfile.uid ? ` ｜ UID ${sauthProfile.uid}` : ''}
          {sauthProfile.auth_method === 'mobile_netease'
            ? ' ｜ 网易手游'
            : sauthProfile.auth_method === 'mobile_4399'
              ? ' ｜ 4399 手游'
              : ' ｜ 基岩互通版'}
          {sauthProfile.expires_at ? ` ｜ 会话到期 ${new Date(sauthProfile.expires_at).toLocaleString('zh-CN')}` : ''}
        </Alert>
      )}
      {sauthError && errorAlert(sauthError)}
    </Stack>
  );

  if (pendingName) {
    return (
      <Stack spacing={compact ? 1.8 : 2.2}>
        <Alert severity="info">
          账号已保存到房间 {(pendingName.index ?? 0) + 1}，但网易还没有返回游戏名。 设置游戏名后即可正常开房。
        </Alert>
        <NameAccountForm
          index={pendingName.index}
          account={{ uid: pendingName.uid || '', email }}
          compact={compact}
          onDone={result => {
            const merged = { ...pendingName, ...result, status: 'named' };
            setPendingName(null);
            setMessage('');
            onAdded?.(merged);
          }}
          onSkip={() => {
            const skipped = pendingName;
            setPendingName(null);
            notify('账号已保存；可以稍后到账号列表点击「起名」', 'info');
            onAdded?.(skipped);
          }}
        />
        <Typography variant="caption" color="text.secondary">
          也可以关闭此窗口，稍后到账号列表点击「起名」。
        </Typography>
      </Stack>
    );
  }

  return (
    <Stack spacing={compact ? (wizard ? 1.2 : 1.8) : 2.2}>
      {replaceIndex !== null && (
        <Alert severity="info">
          正在更新房间 {replaceIndex + 1} 的登录。旧凭据过期后，请用账号密码或新的 sauth 重新登录。
        </Alert>
      )}

      <Box>
        <Tabs
          id="login-mode-tabs"
          value={mode}
          onChange={changeMode}
          variant="fullWidth"
          aria-label="登录方式"
          sx={{
            minHeight: 42,
            '& .cd-tab': { minHeight: 42, py: 1, px: 1 },
          }}
        >
          <Tab value="password" label="普通登录" disabled={locked} />
          <Tab value="sauth" label="Sauth 登录" disabled={locked} />
        </Tabs>
        <Box sx={{ pt: 1.5 }}>
          <ToggleButtonGroup
            exclusive
            fullWidth
            size="small"
            value={platform}
            onChange={changePlatform}
            aria-label="登录平台"
            sx={{ '& .cd-toggle': { px: 0.6, fontSize: 13, whiteSpace: 'nowrap' } }}
          >
            <ToggleButton value="interop" disabled={locked}>
              互通版
            </ToggleButton>
            <ToggleButton value="mobile_netease" disabled={locked}>
              网易手游
            </ToggleButton>
            <ToggleButton value="mobile_4399" disabled={locked}>
              4399
            </ToggleButton>
          </ToggleButtonGroup>
          {!wizard && (
            <Typography variant="caption" color="text.secondary" sx={{ display: 'block', mt: 0.75 }}>
              {platform === 'mobile_netease'
                ? '手游邮箱/密码，或手游 sauth 会话'
                : platform === 'mobile_4399'
                  ? '4399 账号/密码（4399 手游 OAuth），或 4399 sauth 会话'
                  : '互通版邮箱/密码，或互通版 sauth 会话'}
            </Typography>
          )}
        </Box>
      </Box>

      <Divider />

      <TabPanel owner="login-mode-tabs" index={mode === 'password' ? 0 : 1}>
        {mode === 'password' ? passwordPanel : sauthPanel}
      </TabPanel>

      {!compact && (
        <>
          <Divider />
          <Typography variant="caption" color="text.secondary">
            账号登录只允许在本机控制台操作；密码不会保存，登录凭证保存在本机。
          </Typography>
        </>
      )}
    </Stack>
  );
}
