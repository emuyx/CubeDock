import { shareableId } from './roomView.js';
import React, { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  CircularProgress,
  Dialog,
  DialogContent,
  DialogTitle,
  Divider,
  FormControlLabel,
  IconButton,
  MenuItem,
  Switch,
  Tab,
  TabPanel,
  Tabs,
  TextField,
  Tooltip,
  useMediaQuery,
} from './ui/index.js';
import { useTheme } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { isAppMode } from './appMode.js';
import {
  ArrowBack,
  Check,
  Close,
  CloudDownload,
  ContentCopy,
  DeleteOutlined,
  Edit,
  Group,
  Key,
  MonitorHeart,
  PersonAdd,
  PlayArrow,
  QrCode2,
  Refresh,
  RestartAlt,
  Stop,
  Tune,
} from './ui/index.js';
import {
  acceptFriendRequest,
  assignProfile,
  getDiagnostics,
  getFriendRequests,
  getPacks,
  refreshPacks,
  refreshProfile,
  removeAccount,
  restartRoom,
  setAccountKeepOnline,
  setAutoFriendMembers,
  startRoom,
  stopRoom,
} from './api.js';
import { copyText, errorStageLabel, roomTagValues } from './util.js';
import { jsonEqual, refreshServer, useAutoRefresh, useServerStatus } from './serverStore.js';
import { authMethodLabel, isSessionExpired, markNamePrompted, needsName as accountNeedsName } from './accountMeta.js';
import { useConfirm, useToast } from './App.jsx';
import LiveDuration from './LiveDuration.jsx';
import NameAccountDialog from './NameAccountDialog.jsx';
import AccountAvatar from './AccountAvatar.jsx';
import AccountLogin from './AccountLogin.jsx';
import ShareRoomDialog from './ShareRoomDialog.jsx';
import RoomSettingsDialog from './RoomSettingsDialog.jsx';
import InviteFriendsDialog from './InviteFriendsDialog.jsx';
import SocialPanel from './SocialPanel.jsx';
import PhaseDot, { StatusDot } from './StatusDot.jsx';
import RoomPlayers from './RoomPlayers.jsx';
import LogsPanel from './LogsPanel.jsx';
import roomCover from './assets/background.webp';

const ROOM_TAG_LABELS = ['生存', '创造', '冒险', '模拟', '动作', '建筑', '竞技', '休闲'];

const STATUS = {
  ok: { label: '通过', color: 'success' },
  warn: { label: '注意', color: 'warning' },
  fail: { label: '失败', color: 'error' },
  skip: { label: '跳过', color: 'default' },
};

function statusMeta(status) {
  return STATUS[status] || STATUS.skip;
}

function Metric({ label, value, hint }) {
  return (
    <Box sx={{ minWidth: 104 }}>
      <Typography variant="caption" color="text.secondary" display="block">
        {label}
      </Typography>
      <Typography variant="h6" fontWeight={800} sx={{ lineHeight: 1.25, wordBreak: 'break-all' }}>
        {value}
      </Typography>
      {hint && (
        <Typography variant="caption" color="text.secondary" display="block" noWrap>
          {hint}
        </Typography>
      )}
    </Box>
  );
}

function selectDashboardView(status, accountIndex) {
  if (!status) return null;
  return {
    account: status.accounts?.[accountIndex] || null,
    room: status.rooms?.[accountIndex] || { phase: 'stopped' },
    profiles: status.config?.profiles || [],
    running: !!status.running,
  };
}

function AccountDashboard({ accountIndex, embedded = false, onBack, onOpenProfiles }) {
  const notify = useToast();
  const confirm = useConfirm();
  const theme = useTheme();
  const appMode = isAppMode();
  const fullScreen = useMediaQuery(theme.breakpoints.down('sm'));
  const [autoRefresh, setAutoRefresh] = useAutoRefresh();
  const view = useServerStatus(status => selectDashboardView(status, accountIndex), jsonEqual);
  const account = view?.account;
  const room = view?.room || { phase: 'stopped' };
  const profiles = view?.profiles || [];
  const profile = profiles.find(item => item.id === (account?.profile_id || profiles[0]?.id)) || profiles[0];
  const roomSettings = room.settings || null;
  const effectiveRoom = roomSettings || profile;
  const roomPrivacy = effectiveRoom?.privacy ?? (effectiveRoom?.friends_only ? 1 : 0);
  const roomPrivacyLabel = roomPrivacy === 2 ? '仅受邀' : roomPrivacy === 1 ? '好友可见' : '所有人可见';
  const proxy = (room.connection_mode || account?.connection_mode || 'proxy') === 'proxy';
  const transfer = profile?.connection_mode === 'transfer';
  const roomTagText = roomTagValues(effectiveRoom?.room_tags)
    .map(tag => ROOM_TAG_LABELS[tag])
    .filter(Boolean)
    .join(' · ');
  const phase = room.phase || 'stopped';
  const busyPhase = phase === 'starting' || phase === 'stopping';
  const needsName = accountNeedsName(account);
  const sessionExpired = isSessionExpired(account);
  const [busy, setBusy] = useState('');
  const [assigning, setAssigning] = useState(false);
  const [nameOpen, setNameOpen] = useState(false);
  const [shareOpen, setShareOpen] = useState(false);
  const [roomSettingsOpen, setRoomSettingsOpen] = useState(false);
  const [inviteOpen, setInviteOpen] = useState(false);
  const [socialOpen, setSocialOpen] = useState(false);
  const [reloginOpen, setReloginOpen] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [keepOnlineBusy, setKeepOnlineBusy] = useState(false);
  const [autoFriendBusy, setAutoFriendBusy] = useState(false);
  const [diagnostics, setDiagnostics] = useState(null);
  const [diagnosticsBusy, setDiagnosticsBusy] = useState(false);
  const [diagnosticsError, setDiagnosticsError] = useState('');
  const [packs, setPacks] = useState(null);
  const [packsBusy, setPacksBusy] = useState(false);
  const [packsError, setPacksError] = useState('');
  const [packsNotice, setPacksNotice] = useState('');
  const [friendRequests, setFriendRequests] = useState([]);
  const [friendsLoading, setFriendsLoading] = useState(false);
  const [friendsError, setFriendsError] = useState('');
  const [friendBusy, setFriendBusy] = useState('');
  const [tab, setTab] = useState(0);
  const packsSeqRef = useRef(0);
  const diagnosticsSeqRef = useRef(0);

  const loadPacks = async () => {
    if (!profile || profile.connection_mode !== 'transfer') return;
    const seq = ++packsSeqRef.current;
    const profileId = profile.id;
    setPacksBusy(true);
    setPacksError('');
    try {
      const result = await getPacks(profileId);
      if (packsSeqRef.current !== seq) return;
      setPacks(result);
    } catch (failure) {
      if (packsSeqRef.current === seq) setPacksError(failure.message || '读取资源包失败');
    } finally {
      if (packsSeqRef.current === seq) setPacksBusy(false);
    }
  };

  useEffect(() => {
    packsSeqRef.current += 1;
    diagnosticsSeqRef.current += 1;
    setDiagnosticsBusy(false);
    setPacksBusy(false);
    setDiagnostics(null);
    setDiagnosticsError('');
    setPacks(null);
    setPacksError('');
    setPacksNotice('');
    if (profile?.connection_mode === 'transfer') loadPacks();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [profile?.id]);

  const copy = async text => {
    try {
      await copyText(String(text));
      notify('已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const changeProfile = async event => {
    const next = event.target.value;
    if (!account) {
      notify('账号列表已变化，请刷新页面', 'warning');
      return;
    }
    setAssigning(true);
    try {
      await assignProfile(accountIndex, next, account);
      notify('已切换配置方案', 'success');
      await refreshServer();
    } catch (failure) {
      notify(failure.message || '切换配置方案失败', 'error');
    } finally {
      setAssigning(false);
    }
  };

  const removeThisAccount = async () => {
    if (!account) return;
    const ok = await confirm({
      title: '移除网易账号',
      message: `移除房间 ${accountIndex + 1} 的网易账号？该账号保存的登录凭证也会删除。`,
      confirmLabel: '移除账号',
      severity: 'error',
    });
    if (!ok) return;
    setRemoving(true);
    try {
      await removeAccount(accountIndex, account);
      notify('账号已移除', 'success');
      await refreshServer();
    } catch (failure) {
      notify(failure.message || '移除账号失败', 'error');
    } finally {
      setRemoving(false);
    }
  };

  const act = async (kind, action, message) => {
    if (!account) {
      notify('账号列表已变化，请刷新页面', 'warning');
      return;
    }
    setBusy(kind);
    try {
      await action(accountIndex, account);
      notify(message, 'success');
      await refreshServer();
    } catch (failure) {
      notify(failure.message || '操作失败', 'error');
    } finally {
      setBusy('');
    }
  };

  const friendSeqRef = useRef(0);

  const loadFriends = async () => {
    if (phase === 'stopped' || phase === 'starting' || phase === 'authenticating' || phase === 'creating') {
      setFriendRequests([]);
      return;
    }
    const seq = ++friendSeqRef.current;
    setFriendsLoading(true);
    setFriendsError('');
    try {
      const result = await getFriendRequests(accountIndex);
      if (friendSeqRef.current !== seq) return;
      setFriendRequests(result.requests || []);
    } catch (failure) {
      if (friendSeqRef.current === seq) setFriendsError(failure.message || '读取好友申请失败');
    } finally {
      if (friendSeqRef.current === seq) setFriendsLoading(false);
    }
  };

  useEffect(() => {
    if (phase === 'online' || phase === 'upstream_offline') {
      loadFriends();
    } else {
      setFriendRequests([]);
      setFriendsError('');
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [accountIndex, phase]);

  const acceptFriend = async request => {
    setFriendBusy(request.uid);
    try {
      await acceptFriendRequest(accountIndex, request.uid);
      notify(`已同意 ${request.name || request.uid} 的好友申请`, 'success');
      loadFriends();
    } catch (failure) {
      notify(failure.message || '同意好友申请失败', 'error');
    } finally {
      setFriendBusy('');
    }
  };

  const loadDiagnostics = async () => {
    if (!profile) return;
    const seq = ++diagnosticsSeqRef.current;
    const profileId = profile.id;
    setDiagnosticsBusy(true);
    setDiagnosticsError('');
    try {
      const result = await getDiagnostics(profileId);
      if (diagnosticsSeqRef.current !== seq) return;
      setDiagnostics(result);
    } catch (failure) {
      if (diagnosticsSeqRef.current === seq) setDiagnosticsError(failure.message || '运行诊断失败');
    } finally {
      if (diagnosticsSeqRef.current === seq) setDiagnosticsBusy(false);
    }
  };

  const pullPacks = async () => {
    if (!profile) return;
    const seq = ++packsSeqRef.current;
    const profileId = profile.id;
    setPacksBusy(true);
    setPacksError('');
    setPacksNotice('');
    try {
      const result = await refreshPacks(profileId);
      if (packsSeqRef.current !== seq) return;
      setPacks(result);
      setPacksNotice(`已拉取 ${result.pulled || 0} 个资源包，跳过 ${result.skipped || 0} 个。`);
      if (result.warnings?.length) setPacksError(result.warnings.join('；'));
    } catch (failure) {
      if (packsSeqRef.current === seq) setPacksError(failure.message || '拉取资源包失败');
    } finally {
      if (packsSeqRef.current === seq) setPacksBusy(false);
    }
  };

  const summary = diagnostics?.summary;
  const checks = diagnostics?.checks || [];

  return (
    <Stack spacing={2.2}>
      <Stack spacing={1}>
        {!appMode && (
          <Stack direction="row" spacing={1} alignItems="center">
            {!embedded && (
              <>
                <IconButton
                  size="small"
                  aria-label="返回"
                  onClick={onBack}
                  sx={{ display: { xs: 'inline-flex', sm: 'none' }, ml: -0.8 }}
                >
                  <ArrowBack />
                </IconButton>
                <Button
                  startIcon={<ArrowBack />}
                  onClick={onBack}
                  color="inherit"
                  sx={{ display: { xs: 'none', sm: 'inline-flex' }, flexShrink: 0 }}
                >
                  返回
                </Button>
              </>
            )}
            <Typography variant="h5" fontWeight={850} sx={{ minWidth: 0, flexGrow: 1 }} noWrap>
              {account?.name || account?.label || `房间 ${accountIndex + 1}`} 的仪表盘
            </Typography>
          </Stack>
        )}
        <Stack
          direction="row"
          spacing={1.4}
          alignItems="center"
          justifyContent="space-between"
          flexWrap="wrap"
          useFlexGap
        >
          <Stack direction="row" spacing={1.4} alignItems="center" flexWrap="wrap" useFlexGap>
            <PhaseDot phase={phase} />
            {profile && (
              <Typography variant="caption" color="text.secondary">
                配置方案 · {profile.name}
              </Typography>
            )}
          </Stack>
          <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
            <Tooltip title="对所有页面生效（每 2 秒刷新状态），刷新页面后保留此设置">
              <FormControlLabel
                control={
                  <Switch size="small" checked={autoRefresh} onChange={event => setAutoRefresh(event.target.checked)} />
                }
                label={
                  <Typography variant="caption" color="text.secondary">
                    自动刷新（全局）
                  </Typography>
                }
                sx={{ m: 0 }}
              />
            </Tooltip>
            <Button size="small" variant="outlined" startIcon={<Group />} onClick={() => setSocialOpen(true)}>
              账号社交
            </Button>
          </Stack>
        </Stack>
      </Stack>

      {needsName && (
        <Alert
          severity="warning"
          action={
            <Button
              color="inherit"
              size="small"
              startIcon={<Edit />}
              disabled={phase !== 'stopped'}
              onClick={() => setNameOpen(true)}
            >
              设置游戏名
            </Button>
          }
        >
          该账号还没有游戏名。设置游戏名后才能正常开房和进服。
        </Alert>
      )}

      <Card sx={{ overflow: 'hidden' }}>
        <Box
          sx={{
            px: { xs: 2.2, sm: 3 },
            py: 2,
            color: appMode ? 'text.primary' : '#fff',
            bgcolor: appMode ? 'action.hover' : undefined,
            backgroundImage: appMode ? 'none' : `var(--cd-cover-overlay), url(${roomCover})`,
            backgroundSize: appMode ? undefined : 'cover',
            backgroundPosition: appMode ? undefined : 'center 35%',
          }}
        >
          <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1.5}>
            <Stack direction="row" spacing={1.3} alignItems="center" sx={{ minWidth: 0 }}>
              <AccountAvatar account={account} size={44} />
              <Box sx={{ minWidth: 0 }}>
                <Typography fontWeight={800} noWrap>
                  {account?.name || '未命名账号'}
                </Typography>
                <Typography
                  variant="caption"
                  sx={{ color: appMode ? 'text.secondary' : 'var(--cd-cover-text)' }}
                  noWrap
                >
                  {account?.level ? `Lv.${account.level} · ` : ''}
                  {profile?.name || '默认配置'}
                </Typography>
              </Box>
            </Stack>
            <PhaseDot
              phase={phase}
              sx={{
                flexShrink: 0,
                px: 1,
                py: 0.35,
                borderRadius: 999,
                bgcolor: appMode ? 'background.paper' : 'var(--cd-cover-chip-bg)',
                backdropFilter: appMode ? 'none' : 'blur(6px)',
                '& .cd-type': {
                  color: appMode ? 'text.secondary' : 'var(--cd-cover-chip-text)',
                },
              }}
            />
          </Stack>
        </Box>
        <CardContent sx={{ p: { xs: 2.2, sm: 3 } }}>
          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            spacing={2}
            justifyContent="space-between"
            alignItems={{ xs: 'stretch', sm: 'flex-start' }}
          >
            <Box sx={{ minWidth: 0 }}>
              <Typography variant="overline" color="text.secondary" fontWeight={800}>
                本地联机房间
              </Typography>
              {shareableId(room) ? (
                <Stack direction="row" spacing={1} alignItems="center" sx={{ mt: 0.4 }}>
                  <Typography variant="h3" fontFamily="ui-monospace, monospace" sx={{ wordBreak: 'break-all' }}>
                    {room.room_id}
                  </Typography>
                  <Tooltip title="复制房间号">
                    <span>
                      <IconButton size="small" aria-label="复制房间号" onClick={() => copy(room.room_id)}>
                        <ContentCopy />
                      </IconButton>
                    </span>
                  </Tooltip>
                  <Tooltip title="分享房间二维码">
                    <span>
                      <IconButton size="small" aria-label="分享房间二维码" onClick={() => setShareOpen(true)}>
                        <QrCode2 />
                      </IconButton>
                    </span>
                  </Tooltip>
                  <Tooltip title={phase === 'online' ? '在线修改房间设置' : '房间在线后可修改设置'}>
                    <span>
                      <IconButton
                        size="small"
                        aria-label="在线修改房间设置"
                        disabled={phase !== 'online'}
                        onClick={() => setRoomSettingsOpen(true)}
                      >
                        <Tune />
                      </IconButton>
                    </span>
                  </Tooltip>
                  <Tooltip title={phase === 'online' ? '邀请好友进房' : '房间在线后可邀请好友'}>
                    <span>
                      <IconButton
                        size="small"
                        aria-label="邀请好友进房"
                        disabled={phase !== 'online'}
                        onClick={() => setInviteOpen(true)}
                      >
                        <PersonAdd />
                      </IconButton>
                    </span>
                  </Tooltip>
                </Stack>
              ) : (
                <Typography variant="h5" color="text.disabled" sx={{ mt: 1 }}>
                  房间未启动
                </Typography>
              )}
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.8 }}>
                {effectiveRoom?.room_name || '未设置房间名'}
              </Typography>
              <Stack direction="row" spacing={1.2} flexWrap="wrap" useFlexGap sx={{ mt: 0.4 }}>
                <Typography variant="caption" color="text.secondary">
                  {roomPrivacyLabel}
                </Typography>
                <Typography variant="caption" color="text.secondary">
                  {proxy ? `${room.players ?? 0} / ${effectiveRoom?.max_players ?? 10} 人` : '转服模式'}
                </Typography>
                {roomTagText && (
                  <Typography variant="caption" color="text.secondary">
                    {roomTagText}
                  </Typography>
                )}
              </Stack>
            </Box>
            <Box
              sx={{
                display: 'grid',
                gap: 1,
                width: { xs: '100%', sm: 336 },
                gridTemplateColumns: { xs: '1fr 1fr', sm: 'repeat(3, minmax(0, 1fr))' },
                '& > :first-of-type': { gridColumn: { xs: '1 / -1', sm: 'auto' } },
                flexShrink: 0,
                alignSelf: 'flex-start',
              }}
            >
              <Button
                variant="contained"
                startIcon={<PlayArrow />}
                disabled={!!busy || busyPhase || phase !== 'stopped'}
                onClick={() => act('start', startRoom, '房间正在启动')}
              >
                {busy === 'start' ? '启动中…' : '启动'}
              </Button>
              <Button
                variant="outlined"
                color="inherit"
                startIcon={<Stop />}
                disabled={!!busy || busyPhase || phase === 'stopped'}
                onClick={() => act('stop', stopRoom, '正在停止房间')}
              >
                {busy === 'stop' ? '停止中…' : '停止'}
              </Button>
              <Button
                variant="outlined"
                color="warning"
                startIcon={<RestartAlt />}
                disabled={!!busy || busyPhase || phase === 'stopped'}
                onClick={() => act('restart', restartRoom, '正在重连房间')}
              >
                {busy === 'restart' ? '重连中…' : '重连'}
              </Button>
            </Box>
          </Stack>
          <Divider sx={{ my: 2 }} />
          <Box
            sx={{
              display: 'grid',
              gap: { xs: 1.5, sm: 2 },
              gridTemplateColumns: {
                xs: 'repeat(2, minmax(0, 1fr))',
                sm: 'repeat(auto-fit, minmax(120px, max-content))',
              },
            }}
          >
            <Metric
              label={proxy ? '已进入服务器' : '已进入房间'}
              value={proxy ? (room.players ?? 0) : (room.room_members ?? 0)}
              hint={proxy ? '大厅内等待的玩家见下方' : '详情见下方房间成员'}
            />
            <Metric
              label="在线时间"
              value={<LiveDuration since={room.connected_at} />}
              hint={room.retry_at ? '等待重连' : undefined}
            />
            <Metric label="连接方式" value={transfer ? '转服' : '代理'} />
            <Metric
              label="服务器"
              value={room.upstream_online ? '已连接' : phase === 'stopped' ? '—' : '未连接'}
              hint={room.upstream_version || profile?.upstream || undefined}
            />
            {room.room_refresh_seconds > 0 && (
              <Metric
                label="定时刷新"
                value={`每 ${Math.round(room.room_refresh_seconds / 60)} 分钟`}
                hint={
                  room.next_room_refresh_at
                    ? `下次 ${new Date(room.next_room_refresh_at).toLocaleTimeString('zh-CN', { hour12: false })}`
                    : undefined
                }
              />
            )}
          </Box>
          {room.retry_at && (
            <Alert severity="warning" sx={{ mt: 1.6 }}>
              房间正在等待重连（{new Date(room.retry_at).toLocaleTimeString('zh-CN', { hour12: false })}）。
            </Alert>
          )}
          {room.last_error && (
            <Alert severity="error" sx={{ mt: 1.6 }}>
              <Stack spacing={0.5}>
                <Typography variant="body2">{room.last_error}</Typography>
                {room.error_hint && (
                  <Typography variant="caption" color="text.secondary" display="block">
                    {room.error_stage ? `${errorStageLabel(room.error_stage)} · ` : ''}建议：{room.error_hint}
                  </Typography>
                )}
              </Stack>
            </Alert>
          )}
        </CardContent>
      </Card>

      <Tabs
        id="dashboard-tabs"
        value={tab}
        onChange={(_, value) => setTab(value)}
        variant="scrollable"
        allowScrollButtonsMobile
      >
        <Tab label="概览" />
        <Tab label="玩家与成员" />
        <Tab label="资源包与诊断" />
        <Tab label="日志" />
      </Tabs>

      {tab === 0 && (
        <TabPanel owner="dashboard-tabs" index={0}>
          <Card>
            <CardContent sx={{ p: { xs: 2.2, sm: 3 } }}>
              <Divider sx={{ my: 2 }} />
              <FormControlLabel
                control={
                  <Switch
                    checked={!!account?.keep_online}
                    disabled={keepOnlineBusy}
                    onChange={async event => {
                      const enabled = event.target.checked;
                      setKeepOnlineBusy(true);
                      try {
                        await setAccountKeepOnline(accountIndex, enabled, account);
                        notify(enabled ? '已开启账号在线保活' : '已关闭账号在线保活', 'success');
                        await refreshServer();
                      } catch (failure) {
                        notify(failure.message || '切换在线保活失败', 'error');
                      } finally {
                        setKeepOnlineBusy(false);
                      }
                    }}
                  />
                }
                label="保持账号在线（聊天/Presence）"
              />
              <Typography variant="caption" color="text.secondary" display="block" sx={{ ml: 6 }}>
                通过聊天连接让好友看到账号在线，并用于发送房间邀请卡片；房间运行中也可随时开关。
              </Typography>
              <Divider sx={{ my: 2 }} />
              <FormControlLabel
                control={
                  <Switch
                    checked={!!room.auto_friend_members}
                    disabled={autoFriendBusy || phase !== 'online'}
                    onChange={async event => {
                      const enabled = event.target.checked;
                      if (enabled) {
                        const ok = await confirm({
                          title: '开启自动好友邀请',
                          message:
                            '自动向房间成员发送好友申请可能触发网易风控，存在封号风险。该开关只对当前运行房间生效，停止房间后自动关闭；每个成员最多发送一次。确认开启？',
                          confirmLabel: '开启',
                          severity: 'warning',
                        });
                        if (!ok) return;
                      }
                      setAutoFriendBusy(true);
                      try {
                        await setAutoFriendMembers(accountIndex, enabled, account);
                        notify(enabled ? '已开启自动好友邀请（有封号风险）' : '已关闭自动好友邀请', 'success');
                        await refreshServer();
                      } catch (failure) {
                        notify(failure.message || '切换自动好友邀请失败', 'error');
                      } finally {
                        setAutoFriendBusy(false);
                      }
                    }}
                  />
                }
                label="自动向房间成员发送好友申请"
              />
              <Alert severity="warning" sx={{ mt: 1.2 }}>
                有封号风险：自动发送好友申请可能触发网易风控。仅对当前运行房间生效，停止房间后自动归零；
                好友判定使用云端好友列表，已是好友的成员会跳过。
              </Alert>
              <Divider sx={{ my: 2 }} />
              <Stack spacing={1}>
                <TextField
                  select
                  size="small"
                  label="该账号使用的配置方案"
                  value={account?.profile_id || profile?.id || ''}
                  onChange={changeProfile}
                  disabled={!!view?.running || assigning || profiles.length === 0}
                  sx={{ maxWidth: 360 }}
                >
                  {profiles.map(item => (
                    <MenuItem key={item.id} value={item.id}>
                      {item.name}（{item.connection_mode === 'transfer' ? '转服' : '代理'} · {item.upstream}）
                    </MenuItem>
                  ))}
                </TextField>
                <Typography variant="caption" color="text.secondary">
                  {profile?.name || '—'}
                  {transfer
                    ? ` · 中转 ${profile?.limbo_upstream || '—'} → ${profile?.upstream || '—'}`
                    : ` · 服务器 ${profile?.upstream || '—'}`}
                </Typography>
                <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                  <Button size="small" startIcon={<Tune />} onClick={onOpenProfiles}>
                    编辑配置方案
                  </Button>
                  <Button
                    size="small"
                    startIcon={<Edit />}
                    disabled={phase !== 'stopped'}
                    onClick={() => setNameOpen(true)}
                  >
                    {account?.name ? '修改游戏名' : '设置游戏名'}
                  </Button>
                  <Button
                    size="small"
                    startIcon={<Refresh />}
                    disabled={!!view?.running || !!busy}
                    onClick={() => act('profile', refreshProfile, '账号资料已刷新')}
                  >
                    {busy === 'profile' ? '刷新中…' : '刷新资料'}
                  </Button>
                </Stack>
              </Stack>
              <Divider sx={{ my: 2 }} />
              <Stack spacing={0.8}>
                <Typography variant="subtitle2">网易账号</Typography>
                <Typography variant="caption" color="text.secondary" display="block" sx={{ wordBreak: 'break-all' }}>
                  {account?.email || account?.label || '未命名'} · {authMethodLabel(account)}
                  {account?.expires_at
                    ? ` · ${
                        sessionExpired
                          ? account.session_error || '登录已过期，请更新登录'
                          : `${new Date(account.expires_at).toLocaleDateString('zh-CN')} 到期`
                      }`
                    : ''}
                </Typography>
                <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                  <Button
                    size="small"
                    startIcon={<Key />}
                    disabled={!!view?.running || !!busy}
                    onClick={() => setReloginOpen(true)}
                  >
                    更新登录
                  </Button>
                  <Button
                    size="small"
                    color="error"
                    startIcon={<DeleteOutlined />}
                    disabled={!!view?.running || removing}
                    onClick={removeThisAccount}
                  >
                    {removing ? '移除中…' : '移除账号'}
                  </Button>
                </Stack>
                <Typography variant="caption" color="text.secondary" display="block">
                  房间运行中不能更新登录或移除账号；更新登录会沿用该账号当前的登录方式。
                </Typography>
              </Stack>
            </CardContent>
          </Card>
        </TabPanel>
      )}

      {tab === 1 && (
        <TabPanel owner="dashboard-tabs" index={1}>
          <RoomPlayers variant="panel" roomIndex={accountIndex} phase={phase} proxy={proxy} autoRefresh={autoRefresh} />
        </TabPanel>
      )}

      {tab === 2 && (
        <TabPanel owner="dashboard-tabs" index={2}>
          <Card>
            <CardContent sx={{ p: 0, '&:last-child': { pb: 0 } }}>
              <Box sx={{ p: { xs: 2, sm: 2.4 } }}>
                <Typography variant="subtitle1" fontWeight={800}>
                  资源包
                </Typography>
                {transfer ? (
                  <>
                    <Typography variant="body2" color="text.secondary" sx={{ mt: 0.8, wordBreak: 'break-all' }}>
                      {packs?.dir || profile?.limbo_packs_dir || '保存方案后自动创建目录'}
                    </Typography>
                    <Typography variant="caption" color="text.secondary">
                      {packs ? `${packs.packs?.length || 0} 个资源包` : '尚未读取'}
                    </Typography>
                    {packsError && (
                      <Alert severity="error" sx={{ mt: 1 }}>
                        {packsError}
                      </Alert>
                    )}
                    {packsNotice && (
                      <Alert severity="success" sx={{ mt: 1 }}>
                        {packsNotice}
                      </Alert>
                    )}
                    <Stack direction="row" spacing={1} sx={{ mt: 1.2 }} alignItems="center">
                      <Button
                        size="small"
                        variant="contained"
                        startIcon={<CloudDownload />}
                        onClick={pullPacks}
                        disabled={packsBusy}
                      >
                        {packsBusy ? '处理中…' : '从服务器拉取'}
                      </Button>
                      <Tooltip title="刷新列表">
                        <span>
                          <IconButton size="small" onClick={loadPacks} disabled={packsBusy} aria-label="刷新资源包列表">
                            <Refresh fontSize="small" />
                          </IconButton>
                        </span>
                      </Tooltip>
                    </Stack>
                  </>
                ) : (
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 0.8 }}>
                    代理模式不使用本地资源包；资源包由服务器直接下发。
                  </Typography>
                )}
              </Box>

              <Divider />

              <Box sx={{ p: { xs: 2, sm: 2.4 } }}>
                <Stack direction="row" justifyContent="space-between" alignItems="center">
                  <Typography variant="subtitle1" fontWeight={800}>
                    好友申请
                  </Typography>
                  <Tooltip title="刷新好友申请">
                    <span>
                      <IconButton
                        size="small"
                        onClick={loadFriends}
                        disabled={friendsLoading || phase === 'stopped'}
                        aria-label="刷新好友申请"
                      >
                        {friendsLoading ? <CircularProgress size={16} /> : <Refresh fontSize="small" />}
                      </IconButton>
                    </span>
                  </Tooltip>
                </Stack>
                {phase === 'stopped' || phase === 'starting' || phase === 'authenticating' || phase === 'creating' ? (
                  <Typography variant="body2" color="text.secondary" sx={{ mt: 0.8 }}>
                    房间运行后可以在这里读取并手动同意好友申请。
                  </Typography>
                ) : (
                  <>
                    {friendsError && (
                      <Alert severity="error" sx={{ mt: 1 }}>
                        {friendsError}
                      </Alert>
                    )}
                    {friendRequests.length === 0 && !friendsError && (
                      <Typography variant="body2" color="text.secondary" sx={{ mt: 0.8 }}>
                        {friendsLoading ? '读取中…' : '没有待处理的好友申请。'}
                      </Typography>
                    )}
                    {friendRequests.length > 0 && (
                      <Stack spacing={0.8} sx={{ mt: 1 }}>
                        {friendRequests.map(request => (
                          <Stack
                            key={request.uid}
                            direction="row"
                            spacing={1}
                            alignItems="center"
                            justifyContent="space-between"
                            sx={{ p: 0.9, borderRadius: 1.5, bgcolor: 'action.hover' }}
                          >
                            <Stack direction="row" spacing={1} alignItems="center" sx={{ minWidth: 0 }}>
                              <PersonAdd fontSize="small" color="primary" />
                              <Box sx={{ minWidth: 0 }}>
                                <Typography variant="body2" fontWeight={700} noWrap>
                                  {request.name || '未知玩家'}
                                </Typography>
                                {request.apply_time && (
                                  <Typography variant="caption" color="text.secondary" noWrap display="block">
                                    申请时间 {String(request.apply_time)}
                                  </Typography>
                                )}
                              </Box>
                            </Stack>
                            <Button
                              size="small"
                              variant="outlined"
                              startIcon={<Check />}
                              onClick={() => acceptFriend(request)}
                              disabled={friendBusy === request.uid}
                            >
                              同意
                            </Button>
                          </Stack>
                        ))}
                      </Stack>
                    )}
                  </>
                )}
              </Box>

              <Divider />

              <Box sx={{ p: { xs: 2, sm: 2.4 } }}>
                <Stack direction="row" justifyContent="space-between" alignItems="center">
                  <Typography variant="subtitle1" fontWeight={800}>
                    诊断
                  </Typography>
                  <Tooltip title={diagnostics ? '重新检测' : '检测该方案'}>
                    <span>
                      <IconButton
                        size="small"
                        onClick={loadDiagnostics}
                        disabled={diagnosticsBusy || !profile}
                        aria-label="运行诊断"
                      >
                        {diagnosticsBusy ? <CircularProgress size={16} /> : <MonitorHeart fontSize="small" />}
                      </IconButton>
                    </span>
                  </Tooltip>
                </Stack>
                {diagnosticsError && (
                  <Alert severity="error" sx={{ mt: 1 }}>
                    {diagnosticsError}
                  </Alert>
                )}
                {summary && (
                  <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.6 }}>
                    通过 {summary.ok || 0} · 注意 {summary.warn || 0} · 失败 {summary.fail || 0} · 跳过{' '}
                    {summary.skip || 0}
                  </Typography>
                )}
                {checks.length > 0 && (
                  <Stack spacing={0.8} sx={{ mt: 1.2, maxHeight: 220, overflowY: 'auto' }}>
                    {checks.map(check => {
                      const meta = statusMeta(check.status);
                      return (
                        <Box key={check.id} sx={{ py: 0.7, borderBottom: 1, borderColor: 'divider' }}>
                          <Stack direction="row" spacing={0.8} alignItems="center" flexWrap="wrap" useFlexGap>
                            <StatusDot color={meta.color} />
                            <Typography variant="body2" fontWeight={650}>
                              {check.label}
                            </Typography>
                            <Typography variant="caption" color="text.secondary">
                              {meta.label}
                            </Typography>
                          </Stack>
                          {check.detail && (
                            <Typography
                              variant="caption"
                              color="text.secondary"
                              display="block"
                              sx={{ wordBreak: 'break-all' }}
                            >
                              {check.detail}
                            </Typography>
                          )}
                        </Box>
                      );
                    })}
                  </Stack>
                )}
                {!diagnostics && !diagnosticsBusy && !diagnosticsError && (
                  <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.6 }}>
                    检测配置、服务器、中转房间和资源包，不会登录网易账号。
                  </Typography>
                )}
              </Box>
            </CardContent>
          </Card>
        </TabPanel>
      )}

      {tab === 3 && (
        <TabPanel owner="dashboard-tabs" index={3}>
          <LogsPanel roomFilter={accountIndex + 1} embedded />
        </TabPanel>
      )}

      <NameAccountDialog
        open={nameOpen}
        index={accountIndex}
        initialName={account?.name || ''}
        rename={!!account?.name}
        onClose={() => setNameOpen(false)}
        onNamed={() => {
          setNameOpen(false);
          refreshServer();
        }}
      />

      <ShareRoomDialog
        open={shareOpen}
        onClose={() => setShareOpen(false)}
        roomId={shareableId(room)}
        ownerUid={account?.uid}
        roomName={effectiveRoom?.room_name}
        password={effectiveRoom?.room_password}
      />

      <RoomSettingsDialog
        open={roomSettingsOpen}
        index={accountIndex}
        account={account}
        profile={profile}
        settings={room.settings}
        onClose={() => setRoomSettingsOpen(false)}
        onSaved={() => refreshServer()}
      />

      <InviteFriendsDialog
        open={inviteOpen}
        index={accountIndex}
        account={account}
        invitedOnly={roomPrivacy === 2}
        onClose={() => setInviteOpen(false)}
        onInvited={async result => {
          const parts = [`后端通知 ${result.invited || 0} 位`, `聊天邀请卡 ${result.cards || 0} 位`];
          if (result.whitelisted) parts.push(`白名单 ${result.whitelisted} 位`);
          if (result.warnings?.length) parts.push(result.warnings.join('；'));
          notify(parts.join('，'), result.warnings?.length ? 'warning' : 'success');
          await refreshServer();
        }}
      />

      <Dialog
        open={reloginOpen}
        onClose={() => setReloginOpen(false)}
        fullWidth
        maxWidth="sm"
        scroll="paper"
        presentation="sheet"
        slotProps={{ paper: { sx: { maxWidth: 560 } } }}
      >
        <DialogTitle
          sx={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 1,
            borderBottom: 1,
            borderColor: 'divider',
          }}
        >
          <span>更新房间 {accountIndex + 1} 的登录</span>
          <IconButton aria-label="关闭" onClick={() => setReloginOpen(false)} size="small">
            <Close />
          </IconButton>
        </DialogTitle>
        <DialogContent>
          {reloginOpen && account && (
            <AccountLogin
              compact
              replaceIndex={accountIndex}
              initialEmail={account.email || ''}
              profiles={profiles}
              defaultProfileId={profiles[0]?.id || 'default'}
              initialProfileId={account.profile_id || profiles[0]?.id || 'default'}
              initialAuthMethod={account.auth_method || account.platform || 'interop'}
              onAdded={async result => {
                if (result?.status === 'need_name' && Number.isInteger(result.index)) {
                  markNamePrompted({ uid: result.uid, index: result.index });
                }
                setReloginOpen(false);
                await refreshServer();
              }}
            />
          )}
        </DialogContent>
      </Dialog>

      <Dialog open={socialOpen} onClose={() => setSocialOpen(false)} fullWidth maxWidth="lg" fullScreen={fullScreen}>
        <DialogTitle
          sx={{
            display: 'flex',
            alignItems: 'center',
            gap: 1,
            position: 'sticky',
            top: 0,
            zIndex: 1,
            bgcolor: 'background.paper',
            borderBottom: 1,
            borderColor: 'divider',
          }}
        >
          <Box component="span" sx={{ flexGrow: 1 }}>
            账号社交
          </Box>
          <IconButton aria-label="关闭" onClick={() => setSocialOpen(false)} size="small">
            <Close />
          </IconButton>
        </DialogTitle>
        <DialogContent>
          <SocialPanel active={socialOpen} fixedAccountIndex={accountIndex} />
        </DialogContent>
      </Dialog>
    </Stack>
  );
}

export default React.memo(AccountDashboard);
