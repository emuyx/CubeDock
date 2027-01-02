import React, { useEffect, useState } from 'react';
import { isAppMode } from './appMode.js';
import {
  Alert,
  Autocomplete,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Divider,
  FormControlLabel,
  IconButton,
  List,
  ListItemButton,
  ListItemText,
  MenuItem,
  Slider,
  Switch,
  Tab,
  TabPanel,
  Tabs,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Tooltip,
  useMediaQuery,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import NumericField from './NumericField.jsx';
import RoomComponentsField from './RoomComponentsField.jsx';
import {
  Add,
  ArrowBack,
  Casino,
  ChevronRight,
  CloudDownload,
  ContentCopy,
  DeleteOutlined,
  FactCheck,
  Refresh,
  RestartAlt,
  Save,
  Tune,
  UploadFile,
} from './ui/index.js';
import { checkPacks, getPacks, refreshPacks } from './api.js';
import { roomTagValues } from './util.js';
import { useConfigForm } from './configForm.jsx';
import { useConfirm, useToast } from './App.jsx';
import { loadProfileSchema, validateProfile } from './profileSchema.js';
import { jsonEqual, useServerStatus } from './serverStore.js';
import HelpTip, { FieldHint } from './HelpTip.jsx';
import { BUILT_IN_ROOM_NAME, MAX_ROOM_TAGS, ROOM_NAME_SUGGESTIONS, ROOM_TAGS, randomRoomName } from './roomPresets.js';

function formatBytes(size) {
  if (!size) return '0 B';
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function splitLimbo(value) {
  const text = value || '127.0.0.1:19133';
  const index = text.lastIndexOf(':');
  if (index < 0) return ['127.0.0.1', '19133'];
  return [text.slice(0, index) || '127.0.0.1', text.slice(index + 1) || '19133'];
}

const grid = { display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' } };

function selectProfilesView(status) {
  if (!status) return null;
  return { accounts: status.accounts || [], rooms: status.rooms || [], profiles: status.config?.profiles || [] };
}

function ProfilesPanel({ active, onOpenComponentCenter }) {
  const appMode = isAppMode();
  const narrow = useMediaQuery(theme => theme.breakpoints.down('md'));
  const mobile = appMode && narrow;
  const splitTablet = appMode && !narrow;
  const notify = useToast();
  const confirm = useConfirm();
  const {
    form,
    updateProfile,
    addProfile,
    duplicateProfile,
    removeProfile,
    save,
    busy,
    error,
    dirty,
    externalChanged,
    reload,
    discard,
  } = useConfigForm();
  const profiles = form?.profiles || [];
  const serverView = useServerStatus(selectProfilesView, jsonEqual);
  const accounts = serverView?.accounts || [];
  const serverProfiles = serverView?.profiles || [];
  const [selectedId, setSelectedId] = useState(null);
  const [tab, setTab] = useState(0);
  const [mobileEditing, setMobileEditing] = useState(false);
  const [packs, setPacks] = useState(null);
  const [packsBusy, setPacksBusy] = useState(false);
  const [packsRefreshing, setPacksRefreshing] = useState(false);
  const [packsError, setPacksError] = useState('');
  const [packsNotice, setPacksNotice] = useState('');
  const [packCheck, setPackCheck] = useState(null);
  const [packChecking, setPackChecking] = useState(false);
  const [profileSchema, setProfileSchema] = useState(null);

  // The server owns the field schema (labels, bounds, defaults, templates).
  useEffect(() => {
    let active = true;
    loadProfileSchema()
      .then(result => {
        if (active) setProfileSchema(result);
      })
      .catch(() => {
        // The editor still works without the schema; the server validates saves.
      });
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    if (!profiles.length) return;
    if (!profiles.some(profile => profile.id === selectedId)) {
      setSelectedId(profiles[0].id);
    }
  }, [profiles, selectedId]);

  useEffect(() => {
    if (!active) setMobileEditing(false);
  }, [active]);

  const openProfile = id => {
    setSelectedId(id);
    setTab(0);
    setMobileEditing(true);
  };

  const profile = profiles.find(item => item.id === selectedId) || profiles[0] || null;
  const profileId = profile?.id || '';
  const transfer = profile?.connection_mode === 'transfer';
  const fallbackProfile = serverProfiles[0]?.id || 'default';
  const assignedCount = id => accounts.filter(account => (account.profile_id || fallbackProfile) === id).length;
  const selectedAccounts = profile ? assignedCount(profile.id) : 0;
  // Only the profile whose own room is running is locked; unrelated profiles
  // remain editable while another room keeps running.
  const profileRunning = id =>
    accounts.some(account => {
      const assigned = account.profile_id || fallbackProfile;
      const phase = serverView?.rooms?.[account.index]?.phase;
      return assigned === id && !!phase && phase !== 'stopped';
    });
  const profileBusy = profile ? profileRunning(profile.id) : false;

  const applyTemplate = template => {
    if (!profile) return;
    for (const [key, value] of Object.entries(template.values || {})) {
      updateProfile(profile.id, key, value);
    }
    notify(`已套用模板「${template.label}」，可继续微调后保存`, 'success');
  };

  // Validate the draft against the server-provided field schema before saving
  // so problems show right away instead of coming back from the API.
  const submit = event => {
    event?.preventDefault();
    if (profileSchema && profile) {
      const errors = validateProfile(profile, profileSchema);
      if (errors.length) {
        notify(errors[0], 'error');
        return;
      }
    }
    return save(event);
  };

  useEffect(() => {
    setPacks(null);
    setPacksError('');
    setPacksNotice('');
    setPackCheck(null);
  }, [profileId]);

  const loadPacks = async () => {
    if (!profile || dirty) return;
    setPacksBusy(true);
    setPacksError('');
    try {
      setPacks(await getPacks(profile.id));
    } catch (failure) {
      setPacksError(failure.message || '读取资源包列表失败');
    } finally {
      setPacksBusy(false);
    }
  };

  useEffect(() => {
    window.cubedockPacksChanged = () => loadPacks();
    return () => {
      delete window.cubedockPacksChanged;
    };
  }, [profile?.id, dirty]);

  const pullPacks = async () => {
    if (!profile || dirty) return;
    setPacksRefreshing(true);
    setPacksError('');
    setPacksNotice('');
    try {
      const result = await refreshPacks(profile.id);
      setPacks(result);
      const pulled = result.pulled || 0;
      const skipped = result.skipped || 0;
      const removed = result.removed?.length || 0;
      let message = pulled > 0 ? `已从服务器拉取 ${pulled} 个资源包` : '本地资源包已是最新';
      if (skipped > 0) message += `，跳过 ${skipped} 个`;
      if (removed) message += `，删除 ${removed} 个重复包`;
      setPacksNotice(`${message}。`);
      if (result.warnings?.length) setPacksError(result.warnings.join('；'));
    } catch (failure) {
      setPacksError(failure.message || '从服务器拉取资源包失败');
    } finally {
      setPacksRefreshing(false);
    }
  };

  const checkPackConsistency = async () => {
    if (!profile || dirty) return;
    setPackChecking(true);
    setPacksError('');
    setPacksNotice('');
    try {
      const result = await checkPacks(profile.id);
      setPackCheck(result);
      const missing = result.missing?.length || 0;
      const extra = result.extra?.length || 0;
      if (missing === 0) {
        setPacksNotice(`资源包一致性检查通过：后端 ${result.upstream?.length || 0} 个，本地无缺失。`);
      } else {
        setPacksError(
          `后端 ${result.upstream?.length || 0} 个资源包，本地缺少 ${missing} 个${extra ? `，本地多出 ${extra} 个` : ''}。`,
        );
      }
    } catch (failure) {
      setPacksError(failure.message || '检查资源包一致性失败');
    } finally {
      setPackChecking(false);
    }
  };

  useEffect(() => {
    if (active && tab === 2 && profile && transfer && !dirty) {
      loadPacks();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active, tab, profileId, transfer, dirty]);

  const add = () => {
    const next = addProfile();
    if (next) setSelectedId(next.id);
    setTab(0);
    if (mobile) setMobileEditing(true);
  };

  const duplicate = () => {
    if (!profile) return;
    const next = duplicateProfile(profile.id);
    if (next) setSelectedId(next.id);
  };

  const remove = async () => {
    if (!profile) return;
    const confirmed = await confirm({
      title: '删除配置方案',
      message: `删除「${profile.name}」？仍有 ${selectedAccounts} 个账号使用它时不能删除。`,
      confirmLabel: '删除方案',
      severity: 'error',
    });
    if (confirmed) removeProfile(profile.id);
  };

  if (!form) {
    return (
      <Box sx={{ py: 8, display: 'grid', placeItems: 'center' }}>
        <CircularProgress />
      </Box>
    );
  }

  const [limboHost, limboPort] = splitLimbo(profile?.limbo_upstream);
  const updateLimbo = (host, port) => profile && updateProfile(profile.id, 'limbo_upstream', `${host}:${port}`);
  const roomTags = roomTagValues(profile?.room_tags);
  const toggleTag = tag => {
    if (!profile) return;
    if (roomTags.includes(tag)) {
      updateProfile(
        profile.id,
        'room_tags',
        roomTags.filter(value => value !== tag),
      );
      return;
    }
    if (roomTags.length >= MAX_ROOM_TAGS) {
      notify(`大厅标签最多选择 ${MAX_ROOM_TAGS} 个`, 'warning');
      return;
    }
    updateProfile(profile.id, 'room_tags', [...roomTags, tag]);
  };

  return (
    <Stack spacing={2.4}>
      <Box>
        {!mobile && (
          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            spacing={1.5}
            justifyContent="space-between"
            alignItems={{ xs: 'stretch', sm: 'center' }}
          >
            {!appMode && (
              <Box>
                <Stack direction="row" spacing={1} alignItems="center">
                  <Tune color="primary" />
                  <Typography variant="h5">配置方案</Typography>
                </Stack>
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.3 }}>
                  {profiles.length} 个方案 · 每个网易账号选择一个，同一方案可被多个账号共享。
                </Typography>
              </Box>
            )}
            <Stack
              direction="row"
              spacing={1}
              alignItems="center"
              justifyContent={{ xs: 'space-between', sm: 'flex-end' }}
            >
              <Button
                variant="contained"
                startIcon={<Add />}
                onClick={add}
                disabled={profiles.length >= 32}
                sx={{ whiteSpace: 'nowrap', flexGrow: { xs: 1, sm: 0 } }}
              >
                添加方案
              </Button>
              <Tooltip title="复制当前方案">
                <span>
                  <IconButton onClick={duplicate} disabled={!profile} aria-label="复制当前方案">
                    <ContentCopy />
                  </IconButton>
                </span>
              </Tooltip>
              <Tooltip title="删除当前方案">
                <span>
                  <IconButton
                    color="error"
                    onClick={remove}
                    aria-label="删除当前方案"
                    disabled={!profile || profileBusy || profiles.length <= 1 || selectedAccounts > 0}
                  >
                    <DeleteOutlined />
                  </IconButton>
                </span>
              </Tooltip>
            </Stack>
          </Stack>
        )}
        {profileBusy && (
          <Alert severity="info" sx={{ mt: 1.6 }}>
            该方案有房间正在运行，当前方案暂不可修改；其他未运行的方案仍可编辑。
          </Alert>
        )}
        {externalChanged && (
          <Alert
            severity="warning"
            sx={{ mt: 1.6 }}
            action={
              <Button color="inherit" size="small" onClick={reload}>
                加载最新
              </Button>
            }
          >
            服务端配置已在别处更新；当前修改尚未保存。
          </Alert>
        )}
        {error && (
          <Alert severity="error" sx={{ mt: 1.6 }}>
            {error}
          </Alert>
        )}
        {dirty && (
          <Alert severity="info" variant="outlined" sx={{ mt: 1.6 }}>
            方案有未保存的修改。
          </Alert>
        )}
      </Box>

      <Box
        sx={{
          display: 'grid',
          gap: mobile ? 1.5 : splitTablet ? 2 : { xs: 2, lg: 3 },
          gridTemplateColumns: mobile
            ? 'minmax(0, 1fr)'
            : splitTablet
              ? '220px minmax(0, 1fr)'
              : { xs: 'minmax(0, 1fr)', lg: '260px minmax(0, 1fr)' },
        }}
      >
        <Box
          sx={{
            display: mobile && mobileEditing ? 'none' : 'block',
            minWidth: 0,
            alignSelf: 'start',
            pr: splitTablet ? 2 : { lg: 2 },
            borderRight: splitTablet ? 1 : { lg: 1 },
            borderColor: 'divider',
          }}
        >
          {mobile && (
            <Stack spacing={1} sx={{ mb: 1.6 }}>
              <Button
                variant="contained"
                size="large"
                fullWidth
                startIcon={<Add />}
                onClick={add}
                disabled={profiles.length >= 32}
              >
                添加方案
              </Button>
              <Typography variant="caption" color="text.secondary">
                {profiles.length} 个方案 · 每个账号选择一个，同一方案可被多个账号共享。
              </Typography>
            </Stack>
          )}
          {!mobile && (
            <Typography variant="overline" color="text.secondary" fontWeight={800} sx={{ px: 1 }}>
              方案列表
            </Typography>
          )}
          <List disablePadding sx={{ mt: mobile ? 0 : 0.3 }}>
            {profiles.map(item => (
              <ListItemButton
                key={item.id}
                selected={item.id === profileId}
                onClick={() => {
                  if (mobile) {
                    openProfile(item.id);
                    return;
                  }
                  setSelectedId(item.id);
                  setTab(0);
                }}
                sx={
                  mobile
                    ? {
                        borderRadius: '18px',
                        mb: 1,
                        px: 1.6,
                        py: 1.2,
                        border: 1,
                        borderColor: 'divider',
                        bgcolor: 'background.paper',
                      }
                    : { borderRadius: 2, mb: 0.5, px: 1.2 }
                }
              >
                <ListItemText
                  primary={item.name}
                  secondary={`${item.connection_mode === 'transfer' ? '转服' : '代理'} · ${assignedCount(item.id)} 个账号`}
                  slotProps={{ primary: { fontWeight: 750 } }}
                />
                {mobile && <ChevronRight sx={{ color: 'text.disabled' }} />}
              </ListItemButton>
            ))}
          </List>
          {profiles.length === 0 && (
            <Typography variant="body2" color="text.secondary" sx={{ p: 1.5 }}>
              还没有配置方案，请添加一个。
            </Typography>
          )}
        </Box>

        {profile ? (
          <Card
            component="form"
            onSubmit={submit}
            noValidate
            sx={{ display: mobile && !mobileEditing ? 'none' : undefined }}
          >
            <CardContent
              sx={{
                p: { xs: 2.2, sm: 2.8 },
                pb: mobile ? 'calc(104px + var(--cd-inset-bottom))' : undefined,
              }}
            >
              <Stack spacing={2.2}>
                {mobile && (
                  <Stack direction="row" spacing={0.4} alignItems="center" sx={{ mb: -0.8 }}>
                    <IconButton aria-label="返回方案列表" edge="start" onClick={() => setMobileEditing(false)}>
                      <ArrowBack />
                    </IconButton>
                    <Typography variant="subtitle1" fontWeight={800} noWrap sx={{ flexGrow: 1, minWidth: 0 }}>
                      {profile.name}
                    </Typography>
                    <IconButton aria-label="复制当前方案" onClick={duplicate} disabled={!profile}>
                      <ContentCopy fontSize="small" />
                    </IconButton>
                    <IconButton
                      aria-label="删除当前方案"
                      color="error"
                      onClick={remove}
                      disabled={!profile || profileBusy || profiles.length <= 1 || selectedAccounts > 0}
                    >
                      <DeleteOutlined fontSize="small" />
                    </IconButton>
                  </Stack>
                )}
                <Box sx={{ minWidth: 0, display: mobile ? 'none' : undefined }}>
                  <Typography variant="h6" noWrap>
                    {profile.name}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {profile.connection_mode === 'transfer' ? '转服模式' : '代理模式'} ·{' '}
                    {profile.upstream || '未填写服务器'}
                    {selectedAccounts > 0 ? ` · ${selectedAccounts} 个账号使用` : ' · 暂无账号使用'}
                  </Typography>
                </Box>

                {profileSchema?.templates?.length > 0 && (
                  <Stack direction="row" spacing={0.8} alignItems="center" flexWrap="wrap" useFlexGap>
                    <Typography variant="caption" color="text.secondary">
                      模板
                    </Typography>
                    {profileSchema.templates.map(template => (
                      <Tooltip key={template.key} title={template.description || ''}>
                        <span>
                          <Button
                            size="small"
                            variant="outlined"
                            disabled={profileBusy}
                            onClick={() => applyTemplate(template)}
                          >
                            {template.label}
                          </Button>
                        </span>
                      </Tooltip>
                    ))}
                  </Stack>
                )}

                <Tabs
                  id="profile-tabs"
                  value={tab}
                  onChange={(_, value) => setTab(value)}
                  variant="scrollable"
                  allowScrollButtonsMobile
                >
                  <Tab label="连接" />
                  <Tab label="房间" />
                  <Tab label="资源包" />
                  <Tab label="提示页面" />
                </Tabs>

                {tab === 0 && (
                  <TabPanel owner="profile-tabs" index={0}>
                    <Stack spacing={2.2}>
                      <Box sx={grid}>
                        <TextField
                          label="方案名称"
                          value={profile.name || ''}
                          onChange={event => updateProfile(profile.id, 'name', event.target.value)}
                          disabled={profileBusy}
                          required
                          fullWidth
                          slotProps={{ htmlInput: { maxLength: 64 } }}
                          helperText="用于在账号和仪表盘中识别"
                        />
                        <TextField
                          select
                          label="连接方式"
                          value={profile.connection_mode || 'proxy'}
                          onChange={event => updateProfile(profile.id, 'connection_mode', event.target.value)}
                          disabled={profileBusy}
                          fullWidth
                          helperText={
                            <FieldHint help="两种方式都要求服务器支持网易协议。CubeDock 不会把网易协议转换成标准 Bedrock。">
                              每个方案可以独立选择
                            </FieldHint>
                          }
                        >
                          <MenuItem value="proxy">代理模式（推荐）</MenuItem>
                          <MenuItem value="transfer">转服模式（先进中转房间）</MenuItem>
                        </TextField>
                      </Box>
                      <TextField
                        label="服务器地址"
                        value={profile.upstream || ''}
                        onChange={event => updateProfile(profile.id, 'upstream', event.target.value)}
                        disabled={profileBusy}
                        required
                        fullWidth
                        helperText={
                          <FieldHint help="服务器必须支持网易协议（RakNet v8）。标准 Bedrock 服务器不能直接用。">
                            IP:端口，例如 127.0.0.1:19132
                          </FieldHint>
                        }
                      />
                      {!transfer && (
                        <Box>
                          <FormControlLabel
                            control={
                              <Switch
                                checked={!!profile.proxy_protocol_v2}
                                onChange={event => updateProfile(profile.id, 'proxy_protocol_v2', event.target.checked)}
                                disabled={profileBusy}
                              />
                            }
                            label="向上游发送 PROXY Protocol v2（玩家真实 IP）"
                          />
                          <Typography variant="caption" color="text.secondary" display="block">
                            上游必须支持 PPv2，并把 CubeDock 的出口 IP 加入白名单，否则连接会超时。 玩家经 TURN
                            中继加入时无法确定真实 IP，该连接会明确失败。
                          </Typography>
                        </Box>
                      )}
                      {transfer && (
                        <Box sx={grid}>
                          <TextField
                            label="中转房间监听地址"
                            value={limboHost}
                            onChange={event => updateLimbo(event.target.value, limboPort)}
                            disabled={profileBusy}
                            fullWidth
                            helperText={
                              <FieldHint help="每个转服方案使用独立端口，不能与其他方案重复。">
                                一般保持 127.0.0.1
                              </FieldHint>
                            }
                          />
                          <TextField
                            label="中转房间端口"
                            type="number"
                            value={limboPort}
                            onChange={event => updateLimbo(limboHost, event.target.value)}
                            disabled={profileBusy}
                            fullWidth
                            slotProps={{ htmlInput: { min: 1, max: 65535 } }}
                            helperText="每个转服方案独立监听"
                          />
                        </Box>
                      )}
                      <NumericField
                        label="房间协议版本"
                        value={profile.lobby_protocol_id ?? 43}
                        onValueChange={value => updateProfile(profile.id, 'lobby_protocol_id', value)}
                        disabled={profileBusy}
                        sx={{ maxWidth: 260 }}
                        slotProps={{ htmlInput: { min: 1, max: 255 } }}
                        helperText={
                          <FieldHint help="默认 43。只有确认客户端或服务器版本变化时才需要改。">默认 43</FieldHint>
                        }
                      />
                    </Stack>
                  </TabPanel>
                )}

                {tab === 1 && (
                  <TabPanel owner="profile-tabs" index={1}>
                    <Stack spacing={2.4}>
                      <Box>
                        <Typography variant="subtitle1" fontWeight={800}>
                          大厅房间
                        </Typography>
                        <Typography variant="caption" color="text.secondary" display="block">
                          这里只影响网易联机大厅里显示和可加入的房间属性；后端服务器/存档自己的规则不由 CubeDock 控制。
                        </Typography>
                      </Box>

                      <Box sx={grid}>
                        <Stack direction="row" spacing={0.5} alignItems="flex-start">
                          <Autocomplete
                            freeSolo
                            options={ROOM_NAME_SUGGESTIONS}
                            value={profile.room_name || ''}
                            inputValue={profile.room_name || ''}
                            onInputChange={(_, value) => updateProfile(profile.id, 'room_name', value)}
                            disabled={profileBusy}
                            noOptionsText="没有匹配的内置名称，可直接输入"
                            sx={{ flexGrow: 1, minWidth: 0 }}
                            renderInput={params => (
                              <TextField
                                {...params}
                                label="房间名称"
                                required
                                fullWidth
                                slotProps={{
                                  ...params.slotProps,
                                  htmlInput: { ...params.slotProps?.htmlInput, maxLength: 40 },
                                }}
                                helperText={
                                  <FieldHint help="普通账号只能选择内置名称；方块俱乐部/VIP 账号可自定义，自定义名称可能被网易拒绝。">
                                    从下拉栏选择，或直接输入
                                  </FieldHint>
                                }
                              />
                            )}
                          />
                          <Tooltip title="随机内置房间名">
                            <span>
                              <IconButton
                                size="small"
                                aria-label="随机内置房间名"
                                disabled={profileBusy}
                                onClick={() => updateProfile(profile.id, 'room_name', randomRoomName())}
                                sx={{ mt: 1 }}
                              >
                                <Casino fontSize="small" />
                              </IconButton>
                            </span>
                          </Tooltip>
                          <Tooltip title="复位为内置房间名（自定义名称可能需要 VIP）">
                            <span>
                              <IconButton
                                size="small"
                                aria-label="复位为内置房间名"
                                disabled={profileBusy || profile.room_name === BUILT_IN_ROOM_NAME}
                                onClick={() => updateProfile(profile.id, 'room_name', BUILT_IN_ROOM_NAME)}
                                sx={{ mt: 1 }}
                              >
                                <RestartAlt fontSize="small" />
                              </IconButton>
                            </span>
                          </Tooltip>
                        </Stack>
                        <TextField
                          label="房间密码（可选）"
                          type="password"
                          value={profile.room_password || ''}
                          onChange={event =>
                            updateProfile(
                              profile.id,
                              'room_password',
                              event.target.value.replace(/\D/g, '').slice(0, 6),
                            )
                          }
                          disabled={profileBusy}
                          fullWidth
                          autoComplete="off"
                          slotProps={{ htmlInput: { inputMode: 'numeric', maxLength: 6, pattern: '[0-9]*' } }}
                          helperText={
                            <FieldHint help="网易客户端使用 6 位数字密码；留空表示无密码。">6 位数字</FieldHint>
                          }
                        />
                      </Box>

                      <Box>
                        <Typography variant="subtitle2" sx={{ mb: 0.8 }}>
                          公开性
                        </Typography>
                        <ToggleButtonGroup
                          exclusive
                          size="small"
                          value={String(profile.privacy ?? (profile.friends_only ? 1 : 0))}
                          onChange={(_, value) => {
                            if (value !== null) {
                              updateProfile(profile.id, 'privacy', Number(value));
                              updateProfile(profile.id, 'friends_only', value !== '0');
                            }
                          }}
                          disabled={profileBusy}
                        >
                          <ToggleButton value="0">所有人</ToggleButton>
                          <ToggleButton value="1">好友可见</ToggleButton>
                          <ToggleButton value="2">仅受邀</ToggleButton>
                        </ToggleButtonGroup>
                        <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.6 }}>
                          仅受邀房间需要邀请好友；邀请时会自动加入白名单。
                        </Typography>
                        <FormControlLabel
                          sx={{ mt: 0.8 }}
                          control={
                            <Switch
                              checked={!profile.disallow_pc}
                              onChange={event => updateProfile(profile.id, 'disallow_pc', !event.target.checked)}
                              disabled={profileBusy}
                            />
                          }
                          label="允许电脑版玩家进入（创建时生效）"
                        />
                        <Typography variant="caption" color="text.secondary" display="block">
                          关闭后会在大厅写入「仅 PE」平台位；创建后可在房间设置里在线修改。
                        </Typography>
                      </Box>

                      <Box sx={{ ...grid, gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' } }}>
                        <TextField
                          select
                          label="默认成员权限"
                          value={String(profile.player_auth ?? 1)}
                          onChange={event => updateProfile(profile.id, 'player_auth', Number(event.target.value))}
                          disabled={profileBusy}
                          fullWidth
                          helperText="写入大厅房间字段；实际权限仍由后端服务器决定"
                        >
                          <MenuItem value="0">访客</MenuItem>
                          <MenuItem value="1">成员（默认）</MenuItem>
                          <MenuItem value="2">管理员</MenuItem>
                        </TextField>
                        <TextField
                          select
                          label="游戏模式（大厅标记）"
                          value={String(profile.game_type ?? 0)}
                          onChange={event => updateProfile(profile.id, 'game_type', Number(event.target.value))}
                          disabled={profileBusy}
                          fullWidth
                          helperText="创建房间时写入；实际游戏规则由后端服务器决定"
                        >
                          <MenuItem value="0">生存</MenuItem>
                          <MenuItem value="1">创造</MenuItem>
                          <MenuItem value="2">冒险</MenuItem>
                        </TextField>
                      </Box>

                      <Box sx={{ display: 'grid', gap: 2.4, gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' } }}>
                        <Box>
                          <Stack direction="row" justifyContent="space-between" alignItems="baseline">
                            <Typography variant="subtitle2">房间总人数（含 CubeDock）</Typography>
                            <Typography variant="caption" color="text.secondary">
                              {profile.max_players ?? 10} 人
                            </Typography>
                          </Stack>
                          <Slider
                            aria-label="房间总人数（含 CubeDock）"
                            min={2}
                            max={10}
                            step={1}
                            value={profile.max_players ?? 10}
                            onChange={(_, value) => updateProfile(profile.id, 'max_players', value)}
                            disabled={profileBusy}
                            valueLabelDisplay="auto"
                            marks={[
                              { value: 2, label: '2' },
                              { value: 10, label: '10' },
                            ]}
                          />
                          <Typography variant="caption" color="text.secondary">
                            网易房间最多 10 人，CubeDock 自己占 1 个名额。
                          </Typography>
                        </Box>
                        <Box>
                          <Stack direction="row" justifyContent="space-between" alignItems="baseline">
                            <Typography variant="subtitle2">准入等级</Typography>
                            <Typography variant="caption" color="text.secondary">
                              {profile.min_level ?? 0}
                            </Typography>
                          </Stack>
                          <Slider
                            aria-label="准入等级"
                            min={0}
                            max={50}
                            step={1}
                            value={Math.min(profile.min_level ?? 0, 50)}
                            onChange={(_, value) => updateProfile(profile.id, 'min_level', value)}
                            disabled={profileBusy}
                            valueLabelDisplay="auto"
                            marks={[
                              { value: 0, label: '0' },
                              { value: 50, label: '50' },
                            ]}
                          />
                          <Typography variant="caption" color="text.secondary">
                            大厅界面范围 0–50；0 表示不限制。
                          </Typography>
                          {(profile.min_level ?? 0) > 50 && (
                            <Alert severity="warning" sx={{ mt: 1 }}>
                              当前值为 {profile.min_level}，超出大厅滑块范围；拖动滑块会改为 0–50。
                            </Alert>
                          )}
                        </Box>
                      </Box>

                      <Box>
                        <Stack direction="row" justifyContent="space-between" alignItems="baseline">
                          <Typography variant="subtitle2">大厅标签（最多 {MAX_ROOM_TAGS} 个）</Typography>
                          <Typography variant="caption" color="text.secondary">
                            {roomTags.length}/{MAX_ROOM_TAGS}
                          </Typography>
                        </Stack>
                        <Stack direction="row" spacing={0.8} flexWrap="wrap" useFlexGap sx={{ mt: 0.8 }}>
                          {ROOM_TAGS.map((label, tag) => {
                            const selected = roomTags.includes(tag);
                            return (
                              <Chip
                                key={label}
                                label={label}
                                clickable
                                color={selected ? 'primary' : 'default'}
                                variant={selected ? 'filled' : 'outlined'}
                                onClick={() => toggleTag(tag)}
                                disabled={profileBusy || (!selected && roomTags.length >= MAX_ROOM_TAGS)}
                              />
                            );
                          })}
                        </Stack>
                        <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.8 }}>
                          用于联机大厅展示；和 PvP、默认权限等后端规则无关。
                        </Typography>
                        {roomTags.length > MAX_ROOM_TAGS && (
                          <Alert severity="warning" sx={{ mt: 1 }}>
                            该方案保存了 {roomTags.length} 个标签，超过大厅界面上限，请取消多余的标签。
                          </Alert>
                        )}
                      </Box>

                      <Divider />

                      <Box>
                        <Typography variant="subtitle2">大厅标记</Typography>
                        <Stack direction="row" spacing={0.2} alignItems="center">
                          <FormControlLabel
                            control={
                              <Switch
                                checked={!!profile.allow_pvp}
                                onChange={event => updateProfile(profile.id, 'allow_pvp', event.target.checked)}
                                disabled={profileBusy}
                              />
                            }
                            label="允许 PvP（大厅标记）"
                          />
                          <HelpTip title="只影响网易房间的 PvP 标记；实际 PvP 规则由后端服务器/存档决定。" />
                        </Stack>
                        <Typography variant="caption" color="text.secondary" display="block">
                          PvP、默认权限、游戏模式是写入网易大厅的标记；实际规则仍由后端服务器或存档决定。
                        </Typography>
                      </Box>

                      <Box>
                        <Stack direction="row" spacing={0.2} alignItems="center">
                          <FormControlLabel
                            control={
                              <Switch
                                checked={!!profile.auto_accept_friends}
                                onChange={event =>
                                  updateProfile(profile.id, 'auto_accept_friends', event.target.checked)
                                }
                                disabled={profileBusy}
                              />
                            }
                            label="自动同意好友申请"
                          />
                          <HelpTip title="开启「好友可见」时会自动跳过，避免陌生人通过好友申请进入房间。" />
                        </Stack>
                      </Box>

                      <Divider />

                      <Box>
                        <Typography variant="subtitle2" color="text.secondary">
                          房间组件
                        </Typography>
                        <Box sx={{ mt: 1.2 }}>
                          <RoomComponentsField
                            profile={profile}
                            accounts={accounts}
                            disabled={profileBusy}
                            onChange={ids => updateProfile(profile.id, 'item_ids', ids)}
                            onOpenComponentCenter={onOpenComponentCenter}
                          />
                        </Box>
                      </Box>

                      <Divider />

                      <Box>
                        <Typography variant="subtitle2" color="text.secondary">
                          高级（一般不用改）
                        </Typography>
                        <Box sx={{ ...grid, mt: 1.2 }}>
                          <TextField
                            label="房间版本"
                            value={profile.room_game_version || ''}
                            onChange={event => updateProfile(profile.id, 'room_game_version', event.target.value)}
                            disabled={profileBusy}
                            required
                            fullWidth
                            helperText={
                              <FieldHint help="一般保持 1.21.130.0。只有网易更新客户端、确认版本变化后才需要改。">
                                当前为 1.21.130.0
                              </FieldHint>
                            }
                          />
                          <NumericField
                            label="掉线重试间隔（秒）"
                            value={profile.retry_seconds ?? 10}
                            onValueChange={value => updateProfile(profile.id, 'retry_seconds', value)}
                            disabled={profileBusy}
                            fullWidth
                            slotProps={{ htmlInput: { min: 5, max: 300 } }}
                            helperText={<FieldHint help="房间掉线后等待多久重连，默认 10 秒。">5–300 秒</FieldHint>}
                          />
                          <TextField
                            select
                            label="登录平台字节（实验）"
                            value={String(profile.lobby_platform ?? 0)}
                            onChange={event => updateProfile(profile.id, 'lobby_platform', Number(event.target.value))}
                            disabled={profileBusy}
                            fullWidth
                            helperText="官方客户端会在 TanLobby 登录包末尾发送 1(PC)/2(PE)；默认不发送"
                          >
                            <MenuItem value="0">不发送（默认）</MenuItem>
                            <MenuItem value="2">2 · PE（CubeDock）</MenuItem>
                            <MenuItem value="1">1 · PC</MenuItem>
                          </TextField>
                          <NumericField
                            label="就绪广播间隔（秒）"
                            value={profile.ready_broadcast_seconds ?? 0}
                            onValueChange={value => updateProfile(profile.id, 'ready_broadcast_seconds', value)}
                            disabled={profileBusy}
                            fullWidth
                            slotProps={{ htmlInput: { min: 0, max: 300 } }}
                            helperText={
                              <FieldHint help="0 表示跟随全局设置（默认 2 秒）；高级用户可按方案覆盖。">
                                0 跟随全局，1–300 秒
                              </FieldHint>
                            }
                          />
                          <NumericField
                            label="定时刷新房间（分钟）"
                            value={profile.room_refresh_minutes ?? 0}
                            onValueChange={value => updateProfile(profile.id, 'room_refresh_minutes', value)}
                            disabled={profileBusy}
                            fullWidth
                            slotProps={{ htmlInput: { min: 0, max: 1440 } }}
                            helperText={
                              <FieldHint help="0 关闭（默认）；1–1440 分钟。到期会断开所有玩家并生成新的房间号。">
                                0 关闭，1–1440 分钟
                              </FieldHint>
                            }
                          />
                        </Box>
                      </Box>
                    </Stack>
                  </TabPanel>
                )}

                {tab === 2 && (
                  <TabPanel owner="profile-tabs" index={2}>
                    {transfer ? (
                      <Stack spacing={2.2}>
                        <TextField
                          label="资源包目录"
                          value={profile.limbo_packs_dir || ''}
                          onChange={event => updateProfile(profile.id, 'limbo_packs_dir', event.target.value)}
                          disabled={profileBusy}
                          fullWidth
                          helperText={
                            <FieldHint help="留空时使用数据目录下 packs/<方案ID>/，避免不同服务器的资源包混在一起。">
                              留空时按方案自动创建
                            </FieldHint>
                          }
                        />
                        <Stack direction="row" spacing={0.2} alignItems="center">
                          <FormControlLabel
                            control={
                              <Switch
                                checked={!!profile.limbo_auto_pull_packs}
                                onChange={event =>
                                  updateProfile(profile.id, 'limbo_auto_pull_packs', event.target.checked)
                                }
                                disabled={profileBusy}
                              />
                            }
                            label="开房时自动从服务器拉取资源包"
                          />
                          <HelpTip title="关闭后只使用本地资源包；可以随时在下方手动拉取。自动拉取失败不会阻止开房。" />
                        </Stack>
                        <Divider />
                        <Stack
                          direction="row"
                          justifyContent="space-between"
                          alignItems="flex-start"
                          spacing={1.5}
                          flexWrap="wrap"
                          useFlexGap
                        >
                          <Box sx={{ minWidth: 0 }}>
                            <Typography variant="subtitle2" color="text.secondary">
                              本地资源包
                            </Typography>
                            <Typography variant="caption" color="text.secondary" sx={{ wordBreak: 'break-all' }}>
                              目录：{packs?.dir || profile.limbo_packs_dir || '保存后自动生成'}
                            </Typography>
                          </Box>
                          <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                            <Button
                              type="button"
                              size="small"
                              variant="contained"
                              startIcon={<CloudDownload />}
                              onClick={pullPacks}
                              disabled={dirty || packsRefreshing || packsBusy}
                            >
                              {packsRefreshing ? '拉取中…' : '从服务器拉取'}
                            </Button>
                            <Button
                              type="button"
                              size="small"
                              variant="outlined"
                              startIcon={<FactCheck />}
                              onClick={checkPackConsistency}
                              disabled={dirty || packsBusy || packsRefreshing || packChecking}
                            >
                              {packChecking ? '检查中…' : '检查一致性'}
                            </Button>
                            <Button
                              type="button"
                              size="small"
                              variant="outlined"
                              startIcon={<Refresh />}
                              onClick={loadPacks}
                              disabled={dirty || packsBusy || packsRefreshing || packChecking}
                            >
                              {packsBusy ? '刷新中…' : '刷新列表'}
                            </Button>
                            {window.CubeDockNative?.importPacks && (
                              <Button
                                type="button"
                                size="small"
                                variant="outlined"
                                startIcon={<UploadFile />}
                                onClick={() => window.CubeDockNative.importPacks(profile.id)}
                                disabled={dirty || packsBusy || packsRefreshing}
                              >
                                从手机导入
                              </Button>
                            )}
                          </Stack>
                        </Stack>
                        {dirty && (
                          <Alert severity="info" variant="outlined">
                            请先保存方案，再拉取或刷新资源包。
                          </Alert>
                        )}
                        {packChecking && <Alert severity="info">正在登录后端服探测资源包列表…</Alert>}
                        {packsError && <Alert severity="error">{packsError}</Alert>}
                        {packsNotice && <Alert severity="success">{packsNotice}</Alert>}
                        {packCheck?.missing?.length > 0 && (
                          <Alert severity="warning">
                            缺少的后端资源包：
                            {packCheck.missing.slice(0, 5).map(pack => (
                              <Box
                                component="span"
                                key={`${pack.uuid}-${pack.version}`}
                                sx={{ display: 'block', mt: 0.5 }}
                              >
                                {pack.uuid} · v{pack.version || '—'}
                              </Box>
                            ))}
                            {packCheck.missing.length > 5 && (
                              <Box component="span" sx={{ display: 'block', mt: 0.5 }}>
                                …另有 {packCheck.missing.length - 5} 个
                              </Box>
                            )}
                          </Alert>
                        )}
                        {packs && packs.packs?.length === 0 && (
                          <Typography variant="body2" color="text.secondary">
                            目录中没有资源包。
                          </Typography>
                        )}
                        {packs && packs.packs?.length > 0 && (
                          <Stack spacing={0}>
                            {packs.packs.map(pack => (
                              <Box key={pack.file} sx={{ py: 1, borderTop: 1, borderColor: 'divider' }}>
                                <Typography variant="body2">{pack.name}</Typography>
                                <Typography variant="caption" color="text.secondary">
                                  {pack.file} · {pack.uuid || '无 UUID'} · v{pack.version || '—'} ·{' '}
                                  {formatBytes(pack.size)}
                                </Typography>
                                {pack.error && (
                                  <Typography variant="caption" color="error" display="block">
                                    {pack.error}
                                  </Typography>
                                )}
                              </Box>
                            ))}
                          </Stack>
                        )}
                      </Stack>
                    ) : (
                      <Alert severity="info">代理模式不使用本地资源包。切换到转服模式后再配置。</Alert>
                    )}
                  </TabPanel>
                )}

                {tab === 3 && (
                  <TabPanel owner="profile-tabs" index={3}>
                    {transfer ? (
                      <Stack spacing={2.2}>
                        <Box>
                          <FormControlLabel
                            control={
                              <Switch
                                checked={profile.auto_transfer === false}
                                onChange={event => updateProfile(profile.id, 'auto_transfer', !event.target.checked)}
                                disabled={profileBusy}
                              />
                            }
                            label="显示转服菜单"
                          />
                          <Typography variant="caption" color="text.secondary" display="block">
                            默认关闭：资源包完成后自动转服。开启后玩家需要在菜单里点击按钮才 Transfer。
                          </Typography>
                        </Box>
                        <Box sx={grid}>
                          <TextField
                            label="表单标题"
                            value={profile.limbo_form_title || ''}
                            onChange={event => updateProfile(profile.id, 'limbo_form_title', event.target.value)}
                            disabled={profileBusy}
                            fullWidth
                            helperText="默认 CubeDock Limbo"
                          />
                          <TextField
                            label="按钮文字"
                            value={profile.limbo_form_button || ''}
                            onChange={event => updateProfile(profile.id, 'limbo_form_button', event.target.value)}
                            disabled={profileBusy}
                            fullWidth
                            helperText="表单固定包含「断开连接」按钮"
                          />
                        </Box>
                        <TextField
                          label="表单内容"
                          value={profile.limbo_form_content || ''}
                          onChange={event => updateProfile(profile.id, 'limbo_form_content', event.target.value)}
                          disabled={profileBusy}
                          fullWidth
                          multiline
                          minRows={3}
                          helperText="支持换行；默认 点击下方按钮进入服务器。"
                        />
                        <Typography variant="caption" color="text.secondary">
                          玩家误关提示页面时会在 1 秒后自动重新打开；点击「断开连接」会正常退出中转房间。
                        </Typography>
                      </Stack>
                    ) : (
                      <Alert severity="info">提示页面只在中转房间使用。代理模式不需要配置。</Alert>
                    )}
                  </TabPanel>
                )}

                <Stack
                  direction="row"
                  justifyContent="flex-end"
                  spacing={1}
                  className={mobile ? 'cd-mobile-savebar' : undefined}
                  sx={mobile ? { justifyContent: 'stretch' } : undefined}
                >
                  {dirty && (
                    <Button type="button" color="inherit" onClick={discard} disabled={busy}>
                      取消修改
                    </Button>
                  )}
                  <Button type="submit" variant="contained" startIcon={<Save />} disabled={busy || !dirty}>
                    {busy ? '保存中…' : '保存配置方案'}
                  </Button>
                </Stack>
              </Stack>
            </CardContent>
          </Card>
        ) : (
          <Box sx={{ py: 8, textAlign: 'center' }}>
            <Typography color="text.secondary">还没有配置方案，点击「添加方案」开始。</Typography>
          </Box>
        )}
      </Box>
    </Stack>
  );
}

export default React.memo(ProfilesPanel);
