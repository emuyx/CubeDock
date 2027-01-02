import React, { useEffect, useState } from 'react';
import { isAppMode } from './appMode.js';
import {
  Alert,
  Autocomplete,
  Box,
  Button,
  Card,
  CardContent,
  CircularProgress,
  Divider,
  FormControlLabel,
  IconButton,
  List,
  ListItemButton,
  ListItemText,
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
import RoomComponentsField from './RoomComponentsField.jsx';
import TransferTargetsField from './TransferTargetsField.jsx';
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
import { useConfigForm } from './configForm.jsx';
import { useConfirm, useToast } from './App.jsx';
import { loadProfileSchema, validateProfileFields } from './profileSchema.js';
import SchemaForm from './SchemaForm.jsx';
import EmptyState from './EmptyState.jsx';
import { jsonEqual, useServerStatus } from './serverStore.js';
import { FieldHint } from './HelpTip.jsx';
import { BUILT_IN_ROOM_NAME, ROOM_NAME_SUGGESTIONS, randomRoomName } from './roomPresets.js';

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

// Tab groups shown before the server schema arrives; the schema's own groups
// (same keys and labels) take over once loaded.
const DEFAULT_GROUPS = [
  { key: 'connection', label: '连接' },
  { key: 'room', label: '房间' },
  { key: 'packs', label: '资源包' },
  { key: 'limbo', label: '提示页面' },
];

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
  const [schemaError, setSchemaError] = useState('');
  const [schemaAttempt, setSchemaAttempt] = useState(0);
  const [fieldErrors, setFieldErrors] = useState({});

  // The server owns the field schema (labels, bounds, defaults, templates).
  useEffect(() => {
    let active = true;
    setSchemaError('');
    loadProfileSchema()
      .then(result => {
        if (active) setProfileSchema(result);
      })
      .catch(() => {
        // Without the schema the schema-driven tabs cannot render their
        // fields; the user can retry (the server still validates saves).
        if (active) setSchemaError('字段定义加载失败');
      });
    return () => {
      active = false;
    };
  }, [schemaAttempt]);

  useEffect(() => {
    if (!profiles.length) return;
    if (!profiles.some(profile => profile.id === selectedId)) {
      setSelectedId(profiles[0].id);
    }
  }, [profiles, selectedId]);

  useEffect(() => {
    if (!active) setMobileEditing(false);
  }, [active]);

  const profile = profiles.find(item => item.id === selectedId) || profiles[0] || null;
  const profileId = profile?.id || '';
  const transfer = profile?.connection_mode === 'transfer';
  // The tab order follows the server schema groups (falling back to the known
  // groups before the schema arrives).
  const groups = profileSchema?.groups?.length ? profileSchema.groups : DEFAULT_GROUPS;
  const groupTab = key => {
    const index = groups.findIndex(group => group.key === key);
    return index < 0 ? 0 : index;
  };
  const connectionTab = groupTab('connection');
  const roomTab = groupTab('room');
  const packsTab = groupTab('packs');
  const limboTab = groupTab('limbo');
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

  useEffect(() => {
    setFieldErrors({});
  }, [profileId]);

  const openProfile = id => {
    setSelectedId(id);
    setTab(groupTab('connection'));
    setMobileEditing(true);
  };

  // updateField writes one draft field and clears its inline validation error
  // so the message disappears as soon as the user edits the field.
  const updateField = (key, value) => {
    if (!profile) return;
    updateProfile(profile.id, key, value);
    setFieldErrors(current => {
      if (!current[key]) return current;
      const next = { ...current };
      delete next[key];
      return next;
    });
  };

  const applyTemplate = template => {
    if (!profile) return;
    for (const [key, value] of Object.entries(template.values || {})) {
      updateProfile(profile.id, key, value);
    }
    setFieldErrors({});
    notify(`已套用模板「${template.label}」，可继续微调后保存`, 'success');
  };

  // The limbo address is edited as a host + port pair and the transfer menu
  // targets have their own list editor; SchemaForm calls this for those fields
  // and falls back to its generic widgets for the rest of the group.
  const renderLimboField = (field, { value, onChange, disabled, error }) => {
    if (field.key === 'transfer_targets') {
      return (
        <Box sx={{ gridColumn: '1 / -1' }}>
          <TransferTargetsField targets={value || []} disabled={disabled} error={error} onChange={onChange} />
        </Box>
      );
    }
    if (field.key !== 'limbo_upstream') return undefined;
    return (
      <Box sx={{ ...grid, gridColumn: '1 / -1' }}>
        <TextField
          label="中转房间监听地址"
          value={limboHost}
          onChange={event => updateLimbo(event.target.value, limboPort)}
          disabled={disabled}
          fullWidth
          helperText={<FieldHint help="每个转服方案使用独立端口，不能与其他方案重复。">一般保持 127.0.0.1</FieldHint>}
        />
        <TextField
          label="中转房间端口"
          type="number"
          value={limboPort}
          onChange={event => updateLimbo(limboHost, event.target.value)}
          disabled={disabled}
          fullWidth
          slotProps={{ htmlInput: { min: 1, max: 65535 } }}
          helperText="每个转服方案独立监听"
        />
      </Box>
    );
  };

  // --- room tab custom fields (everything else comes from SchemaForm) ------

  const renderRoomName = (field, { disabled, error }) => (
    <Stack direction="row" spacing={0.5} alignItems="flex-start">
      <Autocomplete
        freeSolo
        options={ROOM_NAME_SUGGESTIONS}
        value={profile.room_name || ''}
        inputValue={profile.room_name || ''}
        onInputChange={(_, value) => updateField('room_name', value)}
        disabled={disabled}
        noOptionsText="没有匹配的内置名称，可直接输入"
        sx={{ flexGrow: 1, minWidth: 0 }}
        renderInput={params => (
          <TextField
            {...params}
            label={field.label}
            required
            fullWidth
            error={!!error}
            slotProps={{
              ...params.slotProps,
              htmlInput: { ...params.slotProps?.htmlInput, maxLength: field.max_length || 40 },
            }}
            helperText={error || <FieldHint help={field.help}>从下拉栏选择，或直接输入</FieldHint>}
          />
        )}
      />
      <Tooltip title="随机内置房间名">
        <span>
          <IconButton
            size="small"
            aria-label="随机内置房间名"
            disabled={disabled}
            onClick={() => updateField('room_name', randomRoomName())}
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
            disabled={disabled || profile.room_name === BUILT_IN_ROOM_NAME}
            onClick={() => updateField('room_name', BUILT_IN_ROOM_NAME)}
            sx={{ mt: 1 }}
          >
            <RestartAlt fontSize="small" />
          </IconButton>
        </span>
      </Tooltip>
    </Stack>
  );

  const renderRoomPassword = (field, { disabled, error }) => (
    <TextField
      label={field.label}
      type="password"
      value={profile.room_password || ''}
      onChange={event => updateField('room_password', event.target.value.replace(/\D/g, '').slice(0, 6))}
      disabled={disabled}
      fullWidth
      autoComplete="off"
      error={!!error}
      slotProps={{ htmlInput: { inputMode: 'numeric', maxLength: 6, pattern: '[0-9]*' } }}
      helperText={error || <FieldHint help={field.help}>6 位数字</FieldHint>}
    />
  );

  const renderPrivacyField = (field, { disabled, error }) => {
    const value = String(profile.privacy ?? (profile.friends_only ? 1 : 0));
    return (
      <Box>
        <Typography variant="subtitle2" sx={{ mb: 0.8 }}>
          {field.label}
        </Typography>
        <ToggleButtonGroup
          exclusive
          size="small"
          aria-label={field.label}
          value={value}
          onChange={(_, next) => {
            if (next !== null) {
              updateField('privacy', Number(next));
              updateField('friends_only', next !== '0');
            }
          }}
          disabled={disabled}
        >
          {(field.options || []).map(option => (
            <ToggleButton key={option.value} value={option.value}>
              {option.label}
            </ToggleButton>
          ))}
        </ToggleButtonGroup>
        <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.6 }}>
          {field.help}
        </Typography>
        {error && (
          <Typography variant="caption" color="error" display="block" sx={{ mt: 0.4 }}>
            {error}
          </Typography>
        )}
      </Box>
    );
  };

  // disallow_pc is stored inverted on purpose: the switch reads「允许电脑版玩家
  // 进入」and writes the opposite into disallow_pc.
  const renderAllowPC = (field, { disabled }) => (
    <Box>
      <FormControlLabel
        control={
          <Switch
            checked={!profile.disallow_pc}
            onChange={event => updateField('disallow_pc', !event.target.checked)}
            disabled={disabled}
          />
        }
        label="允许电脑版玩家进入（创建时生效）"
      />
      <Typography variant="caption" color="text.secondary" display="block">
        {field.help}
      </Typography>
    </Box>
  );

  const renderRoomSlider = (field, { disabled, error }) => {
    const raw = profile[field.key];
    const current = typeof raw === 'number' ? raw : (field.default ?? field.min ?? 0);
    // The lobby UI only shows 0–50 for the level slider; larger stored values
    // are clamped for display and flagged below.
    const rangeMax = field.key === 'min_level' ? 50 : field.max;
    const value = Math.min(Math.max(current, field.min ?? 0), rangeMax);
    return (
      <Box>
        <Stack direction="row" justifyContent="space-between" alignItems="baseline">
          <Typography variant="subtitle2">{field.label}</Typography>
          <Typography variant="caption" color="text.secondary">
            {field.key === 'max_players' ? `${current} 人` : current}
          </Typography>
        </Stack>
        <Slider
          aria-label={field.label}
          min={field.min}
          max={rangeMax}
          step={1}
          value={value}
          onChange={(_, next) => updateField(field.key, next)}
          disabled={disabled}
          valueLabelDisplay="auto"
          marks={[
            { value: field.min, label: String(field.min) },
            { value: rangeMax, label: String(rangeMax) },
          ]}
        />
        <Typography variant="caption" color="text.secondary" display="block">
          {field.help}
        </Typography>
        {current > rangeMax && (
          <Alert severity="warning" sx={{ mt: 1 }}>
            当前值为 {current}，超出大厅滑块范围；拖动滑块会改为 {field.min}–{rangeMax}。
          </Alert>
        )}
        {error && (
          <Typography variant="caption" color="error" display="block" sx={{ mt: 0.4 }}>
            {error}
          </Typography>
        )}
      </Box>
    );
  };

  const renderItemIds = (field, { disabled }) => (
    <Box>
      <Typography variant="subtitle2" color="text.secondary">
        {field.label}
      </Typography>
      <Box sx={{ mt: 1.2 }}>
        <RoomComponentsField
          profile={profile}
          accounts={accounts}
          disabled={disabled}
          onChange={ids => updateField('item_ids', ids)}
          onOpenComponentCenter={onOpenComponentCenter}
        />
      </Box>
    </Box>
  );

  const renderRoomField = (field, state) => {
    switch (field.key) {
      case 'room_name':
        return renderRoomName(field, state);
      case 'room_password':
        return renderRoomPassword(field, state);
      case 'privacy':
        return renderPrivacyField(field, state);
      case 'disallow_pc':
        return renderAllowPC(field, state);
      case 'max_players':
      case 'min_level':
        return renderRoomSlider(field, state);
      case 'item_ids':
        return renderItemIds(field, state);
      default:
        return undefined;
    }
  };

  // Validate the draft against the server-provided field schema before saving
  // so problems show right away: inline next to the field (switching to its
  // tab if needed) and as a toast.
  const submit = event => {
    event?.preventDefault();
    if (profileSchema && profile) {
      const errors = validateProfileFields(profile, profileSchema);
      if (errors.length) {
        const next = {};
        for (const item of errors) {
          if (!next[item.key]) next[item.key] = item.message;
        }
        setFieldErrors(next);
        const firstField = profileSchema.fields.find(field => field.key === errors[0].key);
        const target = firstField ? groups.findIndex(group => group.key === firstField.group) : -1;
        if (target >= 0 && target !== tab) setTab(target);
        notify(errors[0].message, 'error');
        return;
      }
    }
    setFieldErrors({});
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
    if (active && tab === packsTab && profile && transfer && !dirty) {
      loadPacks();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active, tab, profileId, transfer, dirty, packsTab]);

  const add = () => {
    const next = addProfile();
    if (next) setSelectedId(next.id);
    setTab(groupTab('connection'));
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
                  setTab(groupTab('connection'));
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

                {schemaError && (
                  <Alert
                    severity="warning"
                    action={
                      <Button color="inherit" size="small" onClick={() => setSchemaAttempt(attempt => attempt + 1)}>
                        重试
                      </Button>
                    }
                  >
                    {schemaError}：字段暂时无法编辑，保存仍由服务端校验。
                  </Alert>
                )}

                <Tabs
                  id="profile-tabs"
                  value={tab}
                  onChange={(_, value) => setTab(value)}
                  variant="scrollable"
                  allowScrollButtonsMobile
                >
                  {groups.map(group => (
                    <Tab key={group.key} label={group.label} />
                  ))}
                </Tabs>

                {tab === connectionTab && (
                  <TabPanel owner="profile-tabs" index={connectionTab}>
                    <SchemaForm
                      schema={profileSchema}
                      group="connection"
                      value={profile}
                      onChange={updateField}
                      disabled={profileBusy}
                      errors={fieldErrors}
                      filterField={field => !(field.key === 'proxy_protocol_v2' && transfer)}
                    />
                  </TabPanel>
                )}

                {tab === roomTab && (
                  <TabPanel owner="profile-tabs" index={roomTab}>
                    <Stack spacing={2.4}>
                      <Box>
                        <Typography variant="subtitle1" fontWeight={800}>
                          大厅房间
                        </Typography>
                        <Typography variant="caption" color="text.secondary" display="block">
                          这里只影响网易联机大厅里显示和可加入的房间属性；后端服务器/存档自己的规则不由 CubeDock 控制。
                        </Typography>
                      </Box>
                      <SchemaForm
                        schema={profileSchema}
                        group="room"
                        value={profile}
                        onChange={updateField}
                        disabled={profileBusy}
                        errors={fieldErrors}
                        renderField={renderRoomField}
                        wideFields={['privacy']}
                      />
                    </Stack>
                  </TabPanel>
                )}

                {tab === packsTab && (
                  <TabPanel owner="profile-tabs" index={packsTab}>
                    {transfer ? (
                      <Stack spacing={2.2}>
                        <SchemaForm
                          schema={profileSchema}
                          group="packs"
                          value={profile}
                          onChange={updateField}
                          disabled={profileBusy}
                          errors={fieldErrors}
                        />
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

                {tab === limboTab && (
                  <TabPanel owner="profile-tabs" index={limboTab}>
                    {transfer ? (
                      <>
                        <SchemaForm
                          schema={profileSchema}
                          group="limbo"
                          value={profile}
                          onChange={updateField}
                          disabled={profileBusy}
                          errors={fieldErrors}
                          renderField={renderLimboField}
                        />
                        {(profile.transfer_targets?.length || 0) > 0 && profile.auto_transfer !== false && (
                          <Alert severity="info" sx={{ mt: 1.6 }}>
                            已开启「自动转服」：玩家完成资源包后会直接转服到「服务器地址」，不会显示转服目标菜单。关闭「自动转服」后，提示页面会为每个目标显示一个按钮。
                          </Alert>
                        )}
                        <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 1.6 }}>
                          玩家误关提示页面时会在 1 秒后自动重新打开；点击「断开连接」会正常退出中转房间。
                        </Typography>
                      </>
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
          <EmptyState description="还没有配置方案，点击「添加方案」开始。" />
        )}
      </Box>
    </Stack>
  );
}

export default React.memo(ProfilesPanel);
