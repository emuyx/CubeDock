import { homeView } from './roomView.js';
import React, { useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Dialog,
  DialogContent,
  DialogTitle,
  IconButton,
  InputAdornment,
  ListItemButton,
  TextField,
  Tooltip,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import {
  Add,
  CheckCircleOutlined,
  Close,
  FactCheck,
  PlayArrow,
  QrCode2,
  RestartAlt,
  Search,
  Stop,
  UploadFile,
} from './ui/index.js';
import { api, restartRoom, startRoom, stopRoom } from './api.js';
import { copyText, errorStageLabel, getStored, phaseLabel, setStored } from './util.js';
import { useConfirm, useToast } from './App.jsx';
import { jsonEqual, refreshServer, useServerStatus } from './serverStore.js';
import AccountAvatar from './AccountAvatar.jsx';
import AccountLogin from './AccountLogin.jsx';
import BulkImportDialog from './BulkImportDialog.jsx';
import NameAccountDialog from './NameAccountDialog.jsx';
import ShareRoomDialog from './ShareRoomDialog.jsx';
import PhaseDot from './StatusDot.jsx';
import AccountDashboard from './AccountDashboard.jsx';
import EmptyState from './EmptyState.jsx';
import useMutation from './mutation.js';
import { isSessionExpired, markNamePrompted, needsName, takeNamePrompt } from './accountMeta.js';

const EMPTY_HOME = {
  accounts: [],
  activeRooms: [],
  stopped: [],
  profiles: [],
  online: 0,
  offline: 0,
  allStarted: false,
  allOnline: false,
  running: false,
  phase: 'stopped',
  players: 0,
  connectedAt: '',
  retryAt: '',
  lastError: '',
  errorStage: '',
  errorHint: '',
};

const ROOM_CARD_GRID = {
  display: 'grid',
  gap: { xs: 1.4, sm: 1.6 },
  gridTemplateColumns: 'repeat(auto-fit, minmax(min(300px, 100%), 1fr))',
  alignItems: 'start',
};

const FILTER_OPTIONS = [
  ['all', '全部'],
  ['online', '在线'],
  ['error', '异常'],
  ['stopped', '未运行'],
];

const CHECKLIST_STORAGE_KEY = 'cubedock-checklist-collapsed';
const DIAGNOSTICS_STORAGE_KEY = 'cubedock-diagnostics-last';

// preflightStatus reads the last stored diagnostics run (the same localStorage
// entry DiagnosticsPanel writes): the preflight step counts as done once a run
// exists without failed checks.
function preflightStatus() {
  try {
    const raw = getStored(DIAGNOSTICS_STORAGE_KEY, '');
    if (!raw) return { exists: false, done: false };
    const summary = JSON.parse(raw)?.data?.summary;
    if (!summary) return { exists: false, done: false };
    return { exists: true, done: !(summary.fail > 0) };
  } catch {
    return { exists: false, done: false };
  }
}

function isAbnormal(room) {
  return Boolean(room?.last_error || room?.phase === 'retrying' || room?.phase === 'upstream_offline');
}

function accountLabel(account, index) {
  return account?.name || account?.label || account?.email || `房间 ${index + 1}`;
}

// RoomsPage is the room-centric entry for desktop and the Android app. On
// desktop it is a master-detail layout: the room list (search/filter, abnormal
// rooms pinned, add account actions) on the left and the selected room's
// workbench (AccountDashboard) on the right. On narrow screens it keeps the
// card grid that opens the workbench as a detail page. A summary bar with the
// batch actions sits on top in both layouts.
function RoomsPage({
  active = false,
  masterDetail = false,
  accountIndex = null,
  onOpenAccount,
  onOpenSetup,
  onOpenLogs,
  onOpenProfiles,
  onOpenDiagnostics,
}) {
  const notify = useToast();
  const confirm = useConfirm();
  const mutation = useMutation();
  // Batch actions use the bare path as key; per-room actions use kind:index.
  const busyAction = mutation.busy === 'start' || mutation.busy === 'stop' ? mutation.busy : '';
  const roomBusy = mutation.busy.includes(':') ? mutation.busy : '';
  const actionError = mutation.error;
  const [share, setShare] = useState(null);
  const [addOpen, setAddOpen] = useState(false);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [nameIndex, setNameIndex] = useState(null);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [checklistCollapsed, setChecklistCollapsed] = useState(() => getStored(CHECKLIST_STORAGE_KEY, '0') === '1');
  const view = useServerStatus(homeView, jsonEqual) || EMPTY_HOME;
  const { accounts, activeRooms, stopped, profiles, online, offline, allStarted, allOnline } = view;
  const retrying = activeRooms.filter(row => row.room.phase === 'retrying').length;
  const abnormal = activeRooms.filter(row => isAbnormal(row.room)).length;
  const activeOrdered = [...activeRooms].sort(
    (left, right) => Number(isAbnormal(right.room)) - Number(isAbnormal(left.room)),
  );
  const canAdd = !view.running;

  // Open the naming dialog automatically for a new account once, like the old
  // accounts page did.
  useEffect(() => {
    if (!active || view.running || nameIndex !== null || addOpen || bulkOpen) return;
    const pending = accounts.find(account => takeNamePrompt(account));
    if (pending) setNameIndex(pending.index);
  }, [active, view.running, nameIndex, addOpen, bulkOpen, accounts]);

  const call = async path => {
    if (path === 'stop') {
      const players = activeRooms.reduce((sum, row) => sum + (row.room.players || 0), 0);
      const ok = await confirm({
        title: '停止全部房间',
        message: `将停止 ${activeRooms.length} 个运行中的房间${players > 0 ? `并断开 ${players} 名在线玩家` : ''}，确定继续？`,
        confirmLabel: '停止全部房间',
        severity: 'warning',
      });
      if (!ok) return;
    }
    await mutation.run(path, () => api(path, {}), {
      formatError: failure =>
        path === 'start' ? `${failure?.message || '操作失败'}（已回滚本次启动的房间，详情见日志）` : '',
    });
  };

  const roomCall = async (kind, index, account) => {
    if (!account) return;
    await mutation.run(`${kind}:${index}`, () => {
      if (kind === 'start') return startRoom(index, account);
      if (kind === 'stop') return stopRoom(index, account);
      return restartRoom(index, account);
    });
  };

  const copyRoom = async roomId => {
    try {
      await copyText(String(roomId));
      notify('房间号已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const onLoginAdded = async result => {
    if (result?.status === 'need_name' && Number.isInteger(result.index)) {
      markNamePrompted({ uid: result.uid, index: result.index });
    }
    setAddOpen(false);
    await refreshServer();
  };

  // --- master list (desktop) -------------------------------------------------

  const activeByIndex = new Map(activeRooms.map(row => [row.index, row]));
  const stoppedByIndex = new Map(stopped.map(row => [row.index, row]));
  const entryOf = account => {
    const roomRow = activeByIndex.get(account.index);
    if (roomRow) {
      return {
        account,
        index: account.index,
        room: roomRow.room,
        roomId: roomRow.roomId,
        profileName: roomRow.profileName,
      };
    }
    return {
      account,
      index: account.index,
      room: null,
      roomId: null,
      profileName: stoppedByIndex.get(account.index)?.profileName || '方案未知',
    };
  };
  const hasError = account =>
    Boolean(account.profile_error || activeByIndex.get(account.index)?.room?.last_error || isSessionExpired(account));
  const needle = query.trim().toLowerCase();
  const visibleEntries = accounts
    .map(entryOf)
    .filter(({ account, room }) => {
      if (needle) {
        const haystack = [account.name, account.email, account.label, account.uid, room?.room_id]
          .filter(Boolean)
          .join(' ')
          .toLowerCase();
        if (!haystack.includes(needle)) return false;
      }
      const phase = room?.phase || 'stopped';
      switch (filter) {
        case 'online':
          return phase === 'online';
        case 'error':
          return hasError(account);
        case 'stopped':
          return phase === 'stopped' && !hasError(account);
        default:
          return true;
      }
    })
    .sort((left, right) => Number(isAbnormal(right.room)) - Number(isAbnormal(left.room)) || left.index - right.index);

  const caption = activeRooms.some(row => row.roomId)
    ? '按方案选择下方房间号，在「本地联机」中搜索。'
    : activeRooms.length
      ? '暂无可分享的房间号，请查看下方房间状态。'
      : '启动房间后，可在下方复制房间号。';

  // First-run checklist: 配置方案 → 添加账号 → 运行预检 → 启动房间. Each step
  // ticks itself from the live state; the card hides once everything is done
  // and can be collapsed (the preference is remembered).
  const preflight = preflightStatus();
  const setupSteps = [
    {
      key: 'profile',
      title: '配置连接方案',
      description: '在「配置方案」里填写服务器地址，代理或转服模式都可以',
      done: profiles.some(profile => (profile.upstream || '').trim() && (profile.name || '').trim()),
      action: onOpenProfiles,
      actionLabel: '去配置',
    },
    {
      key: 'account',
      title: '添加网易账号',
      description: '登录或导入一个网易账号；新账号没有游戏名时会自动提示起名',
      done: accounts.length > 0,
      action: () => setAddOpen(true),
      actionLabel: '添加账号',
    },
    {
      key: 'preflight',
      title: '运行预检',
      description:
        preflight.exists && !preflight.done
          ? '预检有失败项，请到诊断页查看并处理'
          : '只读检查服务器、账号与本地环境，不会登录网易账号',
      done: preflight.done,
      action: onOpenDiagnostics,
      actionLabel: '去预检',
    },
    {
      key: 'start',
      title: '启动房间',
      description: '启动后在游戏「本地联机」里用房间号加入',
      done: activeRooms.length > 0,
      action: () => call('start'),
      actionLabel: '启动房间',
    },
  ];
  const setupDone = setupSteps.filter(step => step.done).length;
  const showChecklist = setupDone < setupSteps.length;
  const toggleChecklist = () => {
    setChecklistCollapsed(current => {
      const next = !current;
      setStored(CHECKLIST_STORAGE_KEY, next ? '1' : '0');
      return next;
    });
  };

  return (
    <Stack spacing={{ xs: 2, sm: 2.4 }}>
      {actionError && (
        <Alert
          severity="error"
          onClose={mutation.clearError}
          action={
            onOpenLogs ? (
              <Button color="inherit" size="small" onClick={onOpenLogs}>
                查看日志
              </Button>
            ) : null
          }
        >
          {actionError}
        </Alert>
      )}

      <Box className="cd-reading-surface">
        <Stack spacing={{ xs: 1.2, sm: 1.4 }}>
          <Stack direction="row" spacing={1.2} alignItems="center" flexWrap="wrap" useFlexGap>
            <PhaseDot phase={view.phase} />
            <Typography variant="h5" fontWeight={800}>
              {accounts.length ? `${online} / ${accounts.length} 在线` : '未启动'}
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {activeRooms.length ? `${activeRooms.length} 个运行中` : '没有运行中的房间'}
              {abnormal > 0 ? ` · 异常 ${abnormal}` : ''}
              {retrying > 0 ? ` · 重试 ${retrying}` : ''}
              {offline > 0 ? ` · 后端离线 ${offline}` : ''}
            </Typography>
          </Stack>
          <Typography variant="body2" color="text.secondary">
            {caption}
          </Typography>
          {offline > 0 && (
            <Typography variant="caption" color="text.secondary" display="block">
              {offline} 个房间检测到后端服务器离线，正在等待恢复，暂不可加入。
            </Typography>
          )}
          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            spacing={1.2}
            flexWrap="wrap"
            useFlexGap
            alignItems={{ xs: 'stretch', sm: 'center' }}
          >
            <Button
              variant="contained"
              size="large"
              startIcon={<PlayArrow />}
              disabled={!!busyAction || allStarted || accounts.length === 0}
              onClick={() => call('start')}
            >
              {busyAction === 'start'
                ? '正在启动…'
                : allStarted
                  ? allOnline
                    ? '全部房间在线'
                    : '全部房间已启动'
                  : activeRooms.length
                    ? '启动其余房间'
                    : '启动全部房间'}
            </Button>
            <Button
              variant="outlined"
              size="large"
              color="inherit"
              startIcon={<Stop />}
              disabled={!!busyAction || activeRooms.length === 0}
              onClick={() => call('stop')}
            >
              {busyAction === 'stop' ? '正在停止…' : '停止全部房间'}
            </Button>
            <Box sx={{ flexGrow: 1 }} />
            <Tooltip title={view.running ? '请先停止房间' : ''}>
              <span>
                <Button variant="outlined" startIcon={<Add />} disabled={!canAdd} onClick={() => setAddOpen(true)}>
                  添加网易账号
                </Button>
              </span>
            </Tooltip>
            <Button variant="outlined" startIcon={<UploadFile />} disabled={!canAdd} onClick={() => setBulkOpen(true)}>
              批量导入
            </Button>
          </Stack>
        </Stack>
      </Box>

      {showChecklist && (
        <Card variant="outlined" className="cd-setup-checklist" sx={{ borderRadius: '18px' }}>
          <CardContent sx={{ p: { xs: 1.6, sm: 2 }, '&:last-child': { pb: { xs: 1.6, sm: 2 } } }}>
            <Stack
              direction="row"
              spacing={1}
              alignItems="center"
              justifyContent="space-between"
              flexWrap="wrap"
              useFlexGap
            >
              <Stack direction="row" spacing={0.8} alignItems="center" sx={{ minWidth: 0 }}>
                <FactCheck color="primary" />
                <Typography variant="subtitle1" fontWeight={800}>
                  入门检查清单
                </Typography>
                <Chip size="small" variant="outlined" label={`${setupDone} / ${setupSteps.length} 已完成`} />
              </Stack>
              <Button size="small" onClick={toggleChecklist} aria-expanded={!checklistCollapsed}>
                {checklistCollapsed ? '展开' : '收起'}
              </Button>
            </Stack>
            {!checklistCollapsed && (
              <Stack spacing={1} sx={{ mt: 1.4 }}>
                {setupSteps.map((step, index) => (
                  <Stack key={step.key} direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                    {step.done ? (
                      <CheckCircleOutlined color="success" fontSize="small" />
                    ) : (
                      <Box
                        sx={{
                          width: 20,
                          height: 20,
                          borderRadius: '50%',
                          border: 1,
                          borderColor: 'divider',
                          display: 'grid',
                          placeItems: 'center',
                          fontSize: 11,
                          fontWeight: 700,
                          color: 'text.secondary',
                          flexShrink: 0,
                        }}
                      >
                        {index + 1}
                      </Box>
                    )}
                    <Box sx={{ flexGrow: 1, minWidth: 180 }}>
                      <Typography
                        variant="body2"
                        fontWeight={700}
                        color={step.done ? 'text.secondary' : 'text.primary'}
                      >
                        {step.title}
                      </Typography>
                      <Typography variant="caption" color="text.secondary" display="block">
                        {step.description}
                      </Typography>
                    </Box>
                    {!step.done && step.action && (
                      <Button
                        size="small"
                        variant="outlined"
                        onClick={step.action}
                        disabled={step.key === 'start' && !!busyAction}
                      >
                        {step.actionLabel}
                      </Button>
                    )}
                  </Stack>
                ))}
                {onOpenSetup && (
                  <Box>
                    <Button size="small" onClick={onOpenSetup} sx={{ px: 0 }}>
                      重新打开首次设置向导
                    </Button>
                  </Box>
                )}
              </Stack>
            )}
          </CardContent>
        </Card>
      )}

      {accounts.length > 0 &&
        (masterDetail ? (
          <Box
            sx={{
              display: 'grid',
              gap: { md: 3 },
              gridTemplateColumns: { md: 'minmax(240px, 300px) minmax(0, 1fr)' },
              alignItems: 'start',
            }}
          >
            <Box sx={{ minWidth: 0 }}>
              <TextField
                size="small"
                placeholder="搜索游戏名 / 邮箱 / 房间号"
                value={query}
                onChange={event => setQuery(event.target.value)}
                fullWidth
                slotProps={{
                  input: {
                    startAdornment: (
                      <InputAdornment position="start">
                        <Search fontSize="small" />
                      </InputAdornment>
                    ),
                  },
                }}
              />
              <Stack direction="row" spacing={0.8} alignItems="center" flexWrap="wrap" useFlexGap sx={{ mt: 1 }}>
                {FILTER_OPTIONS.map(([value, label]) => (
                  <Chip
                    key={value}
                    size="small"
                    label={label}
                    clickable
                    color={filter === value ? 'primary' : 'default'}
                    variant={filter === value ? 'filled' : 'outlined'}
                    onClick={() => setFilter(value)}
                  />
                ))}
                <Box sx={{ flexGrow: 1 }} />
                <Typography variant="caption" color="text.secondary" sx={{ whiteSpace: 'nowrap' }}>
                  显示 {visibleEntries.length} / {accounts.length}
                </Typography>
              </Stack>
              <Stack spacing={0.7} sx={{ mt: 1 }}>
                {visibleEntries.length === 0 && (
                  <Typography variant="body2" color="text.secondary" sx={{ p: 1.5 }}>
                    没有匹配的房间，请调整搜索或筛选条件。
                  </Typography>
                )}
                {visibleEntries.map(({ account, index, room, roomId, profileName }) => {
                  const name = accountLabel(account, index);
                  const phase = room?.phase || 'stopped';
                  return (
                    <ListItemButton
                      key={index}
                      selected={index === accountIndex}
                      onClick={() => onOpenAccount?.(index)}
                      aria-label={`打开 ${name} 的仪表盘`}
                      aria-current={index === accountIndex ? 'true' : undefined}
                      sx={{
                        borderRadius: '14px',
                        border: 1,
                        borderColor: 'divider',
                        px: 1.2,
                        py: 0.9,
                        alignItems: 'flex-start',
                        gap: 1,
                      }}
                    >
                      <AccountAvatar account={account} size={34} />
                      <Box sx={{ minWidth: 0, flexGrow: 1 }}>
                        <Stack direction="row" spacing={0.6} alignItems="center" sx={{ minWidth: 0 }}>
                          <Typography fontWeight={750} noWrap sx={{ minWidth: 0 }}>
                            {name}
                          </Typography>
                          {needsName(account) && <Chip size="small" color="warning" label="需要起名" />}
                          {isSessionExpired(account) && <Chip size="small" color="error" label="登录已过期" />}
                        </Stack>
                        <Typography
                          variant="caption"
                          color="text.secondary"
                          display="block"
                          sx={{ overflowWrap: 'anywhere' }}
                        >
                          {profileName} ·{' '}
                          {roomId ? <span style={{ fontFamily: 'var(--cd-mono)' }}>{roomId}</span> : phaseLabel(phase)}
                        </Typography>
                        {room?.last_error && (
                          <Typography
                            variant="caption"
                            color="error.main"
                            display="block"
                            sx={{ overflowWrap: 'anywhere' }}
                          >
                            {room.last_error}
                          </Typography>
                        )}
                      </Box>
                      <PhaseDot phase={phase} sx={{ mt: 0.4, flexShrink: 0 }} />
                    </ListItemButton>
                  );
                })}
              </Stack>
            </Box>
            <Box sx={{ minWidth: 0 }}>
              {accountIndex !== null && accounts[accountIndex] ? (
                <AccountDashboard
                  key={accountIndex}
                  accountIndex={accountIndex}
                  embedded
                  onOpenProfiles={onOpenProfiles}
                />
              ) : (
                <Card variant="outlined" sx={{ borderRadius: '18px' }}>
                  <CardContent>
                    <EmptyState
                      description={
                        accounts.length
                          ? '在左侧选择一个房间查看工作台。'
                          : '还没有账号：登录一个网易账号后，房间会显示在这里。'
                      }
                    />
                  </CardContent>
                </Card>
              )}
            </Box>
          </Box>
        ) : (
          <Box sx={ROOM_CARD_GRID}>
            {activeOrdered.map(({ room, index, roomId, profileName, roomName, roomPassword }) => {
              const account = accounts[index];
              const name = accountLabel(account, index);
              const proxy = (room.connection_mode || account?.connection_mode || 'proxy') === 'proxy';
              const stopping = room.phase === 'starting' || room.phase === 'stopping';
              return (
                <Card key={index} variant="outlined" sx={{ borderRadius: '18px' }}>
                  <CardContent sx={{ p: { xs: 1.6, sm: 1.8 }, '&:last-child': { pb: { xs: 1.6, sm: 1.8 } } }}>
                    <Stack direction="row" spacing={1.2} alignItems="center">
                      <AccountAvatar account={account} size={40} />
                      <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                        <Typography fontWeight={750} noWrap>
                          {name}
                        </Typography>
                        <Typography
                          variant="caption"
                          color="text.secondary"
                          display="block"
                          sx={{ overflowWrap: 'anywhere' }}
                        >
                          {profileName} · {proxy ? `${room.players ?? 0} 人` : '转服模式'}
                        </Typography>
                      </Box>
                      <PhaseDot phase={room.phase} sx={{ flexShrink: 0 }} />
                    </Stack>

                    {roomId ? (
                      <Stack direction="row" spacing={0.6} alignItems="center" sx={{ mt: 1.2 }}>
                        {/* The big room number is the tap/click-to-copy control. */}
                        <Tooltip title="点按复制房间号" sx={{ flexGrow: 1, minWidth: 0 }}>
                          <button
                            type="button"
                            className="cd-room-id-copy"
                            aria-label="复制房间号"
                            onClick={() => copyRoom(roomId)}
                          >
                            {roomId}
                          </button>
                        </Tooltip>
                        <Tooltip title="分享房间二维码">
                          <span>
                            <IconButton
                              size="small"
                              aria-label="分享房间二维码"
                              disabled={!roomId || !account?.uid}
                              onClick={() =>
                                setShare({
                                  roomId,
                                  ownerUid: account?.uid,
                                  roomName,
                                  password: roomPassword,
                                })
                              }
                            >
                              <QrCode2 fontSize="small" />
                            </IconButton>
                          </span>
                        </Tooltip>
                      </Stack>
                    ) : (
                      <Typography
                        variant="body2"
                        color="text.secondary"
                        fontFamily="var(--cd-mono)"
                        sx={{ mt: 1.2, minHeight: 36, display: 'flex', alignItems: 'center' }}
                      >
                        {room.phase === 'online' ? '等待房号…' : phaseLabel(room.phase)}
                      </Typography>
                    )}

                    {room.last_error && (
                      <Typography variant="caption" color="error.main" display="block" sx={{ mt: 0.8 }}>
                        {room.last_error}
                        {room.error_hint
                          ? ` · ${room.error_stage ? `${errorStageLabel(room.error_stage)} · ` : ''}建议：${room.error_hint}`
                          : ''}
                      </Typography>
                    )}
                    {room.retry_at && !room.last_error && (
                      <Typography variant="caption" color="warning.main" display="block" sx={{ mt: 0.8 }}>
                        等待重连（{new Date(room.retry_at).toLocaleTimeString('zh-CN', { hour12: false })}）
                      </Typography>
                    )}

                    <Stack direction="row" spacing={0.8} alignItems="center" sx={{ mt: 1.4 }}>
                      <Button
                        size="small"
                        variant="outlined"
                        color="inherit"
                        startIcon={<Stop />}
                        disabled={!!roomBusy || stopping || room.phase === 'stopped'}
                        onClick={() => roomCall('stop', index, account)}
                      >
                        {roomBusy === `stop:${index}` ? '停止中…' : '停止'}
                      </Button>
                      <Button
                        size="small"
                        variant="outlined"
                        color="warning"
                        startIcon={<RestartAlt />}
                        disabled={!!roomBusy || stopping || room.phase === 'stopped'}
                        onClick={() => roomCall('restart', index, account)}
                      >
                        {roomBusy === `restart:${index}` ? '重连中…' : '重连'}
                      </Button>
                      <Box sx={{ flexGrow: 1 }} />
                      <Button
                        size="small"
                        variant="contained"
                        aria-label={`打开 ${name} 的仪表盘`}
                        onClick={() => onOpenAccount?.(index)}
                      >
                        仪表盘
                      </Button>
                    </Stack>
                  </CardContent>
                </Card>
              );
            })}

            {stopped.map(({ account, index, profileName }) => {
              const name = accountLabel(account, index);
              return (
                <Card key={index} variant="outlined" sx={{ borderRadius: '18px' }}>
                  <CardContent sx={{ p: { xs: 1.6, sm: 1.8 }, '&:last-child': { pb: { xs: 1.6, sm: 1.8 } } }}>
                    <Stack direction="row" spacing={1.2} alignItems="center">
                      <AccountAvatar account={account} size={40} />
                      <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                        <Typography fontWeight={750} noWrap>
                          {name}
                        </Typography>
                        <Typography
                          variant="caption"
                          color="text.secondary"
                          display="block"
                          sx={{ overflowWrap: 'anywhere' }}
                        >
                          {profileName} · 未开房
                        </Typography>
                      </Box>
                      <PhaseDot phase="stopped" sx={{ flexShrink: 0 }} />
                    </Stack>
                    {account.profile_error && (
                      <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.8 }}>
                        {account.profile_error}
                      </Typography>
                    )}
                    <Stack direction="row" spacing={0.8} alignItems="center" sx={{ mt: 1.4 }}>
                      <Button
                        size="small"
                        variant="contained"
                        startIcon={<PlayArrow />}
                        disabled={!!roomBusy}
                        onClick={() => roomCall('start', index, account)}
                      >
                        {roomBusy === `start:${index}` ? '启动中…' : '启动'}
                      </Button>
                      <Box sx={{ flexGrow: 1 }} />
                      <Button
                        size="small"
                        variant="outlined"
                        aria-label={`打开 ${name} 的仪表盘`}
                        onClick={() => onOpenAccount?.(index)}
                      >
                        仪表盘
                      </Button>
                    </Stack>
                  </CardContent>
                </Card>
              );
            })}
          </Box>
        ))}

      <ShareRoomDialog
        open={!!share}
        onClose={() => setShare(null)}
        roomId={share?.roomId}
        ownerUid={share?.ownerUid}
        roomName={share?.roomName}
        password={share?.password}
      />

      <NameAccountDialog
        open={nameIndex !== null}
        index={nameIndex}
        account={nameIndex !== null ? accounts[nameIndex] || null : null}
        initialName={nameIndex !== null ? accounts[nameIndex]?.name || '' : ''}
        rename={nameIndex !== null && !!accounts[nameIndex]?.name}
        onClose={() => setNameIndex(null)}
        onNamed={() => {
          setNameIndex(null);
          refreshServer();
        }}
      />

      <BulkImportDialog
        open={bulkOpen}
        onClose={() => setBulkOpen(false)}
        running={view.running}
        profiles={profiles}
        defaultProfileId={profiles[0]?.id || 'default'}
      />

      <Dialog
        open={addOpen}
        onClose={() => setAddOpen(false)}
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
          <span>登录网易账号</span>
          <IconButton aria-label="关闭" onClick={() => setAddOpen(false)} size="small">
            <Close />
          </IconButton>
        </DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <AccountLogin
              compact
              profiles={profiles}
              defaultProfileId={profiles[0]?.id || 'default'}
              initialProfileId={profiles[0]?.id || 'default'}
              onAdded={onLoginAdded}
            />
          </Box>
        </DialogContent>
      </Dialog>
    </Stack>
  );
}

export default React.memo(RoomsPage);
