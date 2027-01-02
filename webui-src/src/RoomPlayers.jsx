import React, { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  Avatar,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  Tab,
  TabPanel,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Tabs,
  TextField,
  Tooltip,
  useMediaQuery,
  useTheme,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { Article, Block, ContentCopy, ExitToApp, PersonAdd, PersonOff, Refresh, Search } from './ui/index.js';
import {
  addFriendFromRoom,
  addFriendToRoomMember,
  api,
  clearPlayerDirectory,
  getFriendList,
  getPlayerDirectory,
  getRoomMembers,
  kickRoomMember,
  roomKickPlayer,
} from './api.js';
import { copyText, peUID } from './util.js';
import { useConfirm, useToast } from './App.jsx';
import { jsonEqual, useServerStatus } from './serverStore.js';

const STATE = {
  connecting: { label: '连接中', color: 'info' },
  authenticating: { label: '登录中', color: 'info' },
  joined: { label: '在线', color: 'success' },
  login_failed: { label: '登录失败', color: 'error' },
  kicked: { label: '已断开', color: 'default' },
};

function stateMeta(state) {
  return STATE[state] || { label: state || '未知', color: 'default' };
}

function formatUptime(seconds) {
  const total = Math.max(0, Number(seconds) || 0);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  if (hours > 0) return `${hours} 时 ${minutes} 分`;
  if (minutes > 0) return `${minutes} 分 ${Math.floor(total % 60)} 秒`;
  return `${Math.floor(total)} 秒`;
}

const ENDPOINT_KINDS = {
  host: '直连',
  srflx: 'NAT 直连',
  prflx: 'NAT 直连',
  'srflx-fallback': 'NAT 直连（回退）',
  'prflx-fallback': '直连（回退）',
  'host-fallback': '直连（回退）',
  relay: 'TURN 中继',
};

// observationSummary renders the read-only player observation snapshot (S1):
// device/version, connection kind and idle time.
function observationSummary(player) {
  const parts = [];
  const device = [player.device_os, player.device_model].filter(Boolean).join(' ');
  if (device) parts.push(device);
  if (player.client_version) parts.push(`v${player.client_version}`);
  if (player.endpoint_kind) parts.push(`连接 ${ENDPOINT_KINDS[player.endpoint_kind] || player.endpoint_kind}`);
  if (Number(player.idle_seconds) > 0) parts.push(`空闲 ${formatUptime(player.idle_seconds)}`);
  return parts.join(' · ');
}

function selectPlayersContext(status, roomIndex) {
  if (!status || roomIndex === null || roomIndex === undefined) return null;
  return { account: status.accounts?.[roomIndex] || null, room: status.rooms?.[roomIndex] || null };
}

// RoomPlayers is the single players/members view, embedded in the room
// workbench (account dashboard tab). It replaces the old sidebar/accounts
// dialog plus dashboard panel pair.
function RoomPlayers({ roomIndex = null, proxy: proxyOverride, phase, autoRefresh = true }) {
  const notify = useToast();
  const context = useServerStatus(status => selectPlayersContext(status, roomIndex), jsonEqual);
  const confirm = useConfirm();
  const theme = useTheme();
  const fullScreen = useMediaQuery(theme.breakpoints.down('sm'));
  const [players, setPlayers] = useState([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState('');
  const [transfer, setTransfer] = useState(null);
  const [address, setAddress] = useState('');
  const [tab, setTab] = useState(0);
  const [members, setMembers] = useState([]);
  const [membersLoading, setMembersLoading] = useState(false);
  const [membersError, setMembersError] = useState('');
  const [memberBusy, setMemberBusy] = useState(null);
  const [friendUIDs, setFriendUIDs] = useState(() => new Set());
  const [friendBusy, setFriendBusy] = useState('');
  const [directoryOpen, setDirectoryOpen] = useState(false);
  const [directoryQuery, setDirectoryQuery] = useState('');
  const [directoryEntries, setDirectoryEntries] = useState([]);
  const [directoryEnabled, setDirectoryEnabled] = useState(true);
  const [directoryLoading, setDirectoryLoading] = useState(false);
  const [directoryError, setDirectoryError] = useState('');
  const [directoryBusy, setDirectoryBusy] = useState(false);
  // Player management is only meaningful in proxy mode. In transfer mode the
  // guest is handed to limbo/the target server and is no longer ours to manage.
  const resolvedMode = context?.room?.connection_mode || context?.account?.connection_mode;
  const proxy = proxyOverride !== undefined ? proxyOverride : resolvedMode ? resolvedMode === 'proxy' : true;
  // The dashboard panel passes the room phase so a stopped room does not poll.
  const running = phase === undefined ? true : phase !== 'stopped';

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setPlayers(await api('players', undefined, 'GET'));
      setError('');
    } catch (failure) {
      setError(failure.message || '读取玩家列表失败');
    } finally {
      setLoading(false);
    }
  }, []);

  const loadDirectory = useCallback(async query => {
    setDirectoryLoading(true);
    try {
      const result = await getPlayerDirectory(query || '');
      setDirectoryEntries(result.players || []);
      setDirectoryEnabled(result.enabled !== false);
      setDirectoryError('');
    } catch (failure) {
      setDirectoryError(failure.message || '读取玩家档案失败');
    } finally {
      setDirectoryLoading(false);
    }
  }, []);

  const openDirectory = query => {
    setDirectoryOpen(true);
    setDirectoryQuery(query || '');
    loadDirectory(query || '');
  };

  const clearDirectory = async () => {
    const confirmed = await confirm({
      title: '清空玩家档案',
      message: '将删除本机保存的全部玩家档案（昵称、曾用名、来源地址、设备摘要）。此操作不可恢复。',
      confirmLabel: '清空',
      severity: 'warning',
    });
    if (!confirmed) return;
    setDirectoryBusy(true);
    try {
      await clearPlayerDirectory();
      notify('已清空玩家档案', 'success');
      loadDirectory(directoryQuery);
    } catch (failure) {
      notify(failure.message || '清空玩家档案失败', 'error');
    } finally {
      setDirectoryBusy(false);
    }
  };

  const loadMembers = useCallback(async () => {
    if (roomIndex === null) return;
    setMembersLoading(true);
    try {
      const result = await getRoomMembers(roomIndex);
      setMembers(result.members || []);
      setMembersError('');
    } catch (failure) {
      setMembersError(failure.message || '读取房间成员失败');
    } finally {
      setMembersLoading(false);
    }
  }, [roomIndex]);

  useEffect(() => {
    if (!running) {
      setPlayers([]);
      setMembers([]);
      setError('');
      setMembersError('');
      setFriendUIDs(new Set());
      return undefined;
    }
    setTransfer(null);
    setAddress('');
    setTab(0);
    if (proxy) {
      load();
    } else {
      // Guests are owned by the target server in transfer mode; do not keep
      // polling /api/players for a list the console cannot manage.
      setPlayers([]);
      setLoading(false);
      setError('');
    }
    loadMembers();
    const timer = setInterval(() => {
      // Pause the 2-second refresh while the page is hidden.
      if (document.hidden) return;
      if (proxy) load();
      loadMembers();
    }, 2000);
    return () => clearInterval(timer);
  }, [running, load, loadMembers, proxy]);

  // PlayerStatus.Room is 1-based; roomIndex is the 0-based account index.
  const visible = players.filter(player => roomIndex === null || player.room === roomIndex + 1);

  useEffect(() => {
    if (!running || roomIndex === null || roomIndex === undefined) return;
    getFriendList(roomIndex)
      .then(result => {
        setFriendUIDs(new Set((result.friends || []).map(friend => peUID(friend.pe_uid ?? friend.uid))));
      })
      .catch(() => {
        // Friend lookup needs a live social session; leave the buttons enabled.
      });
  }, [running, proxy, roomIndex]);

  const addFriend = async player => {
    const uid = peUID(player.uid || player.room_player_id);
    if (!uid) {
      notify('该玩家还没有网易 UID，暂时不能添加好友', 'warning');
      return;
    }
    setFriendBusy(player.id);
    try {
      await addFriendFromRoom(roomIndex, player.id, context?.account || null);
      setFriendUIDs(current => new Set(current).add(peUID(uid)));
      notify(`已向 ${player.name || uid} 发送好友申请`, 'success');
    } catch (failure) {
      notify(failure.message || '发送好友申请失败', 'error');
    } finally {
      setFriendBusy('');
    }
  };

  const addFriendMember = async member => {
    const uid = peUID(member.uid || member.room_player_id);
    if (!uid) {
      notify('该玩家还没有网易 UID，暂时不能添加好友', 'warning');
      return;
    }
    const key = member.id || `r${member.room_player_id}`;
    setFriendBusy(key);
    try {
      await addFriendToRoomMember(roomIndex, member.room_player_id, context?.account || null);
      setFriendUIDs(current => new Set(current).add(peUID(uid)));
      notify(`已向 ${member.name || uid} 发送好友申请`, 'success');
    } catch (failure) {
      notify(failure.message || '发送好友申请失败', 'error');
    } finally {
      setFriendBusy('');
    }
  };

  const kick = async player => {
    const confirmed = await confirm({
      title: '断开玩家',
      message: `确定断开 ${player.name || player.id} 吗？`,
      confirmLabel: '断开玩家',
      severity: 'warning',
    });
    if (!confirmed) return;
    setBusy(player.id);
    try {
      await api('player/kick', { target: player.id });
      notify(`已请求断开 ${player.name || player.id}`, 'success');
      load();
    } catch (failure) {
      notify(failure.message || '断开玩家失败', 'error');
    } finally {
      setBusy('');
    }
  };

  const roomKick = async player => {
    if (!player.room_player_id) {
      notify('该玩家还没有分配房间玩家 ID，暂时不能从房间踢出', 'warning');
      return;
    }
    const confirmed = await confirm({
      title: '从房间踢出玩家',
      message: `通过网易房间控制通道踢出 ${player.name || player.id}？该操作会由房间节点执行。`,
      confirmLabel: '房间踢出',
      severity: 'warning',
    });
    if (!confirmed) return;
    setBusy(player.id);
    try {
      await roomKickPlayer(player.id);
      notify(`已请求从房间踢出 ${player.name || player.id}`, 'success');
      load();
    } catch (failure) {
      notify(failure.message || '房间踢出失败', 'error');
    } finally {
      setBusy('');
    }
  };

  const kickMember = async member => {
    const confirmed = await confirm({
      title: '从网易房间踢出',
      message: `通过房间控制通道踢出 ${member.name || member.room_player_id}？该玩家可能还没有进入世界。`,
      confirmLabel: '房间踢出',
      severity: 'warning',
    });
    if (!confirmed) return;
    setMemberBusy(member.room_player_id);
    try {
      await kickRoomMember(roomIndex, member.room_player_id);
      notify(`已请求从房间踢出 ${member.name || member.room_player_id}`, 'success');
      loadMembers();
      load();
    } catch (failure) {
      notify(failure.message || '房间踢出失败', 'error');
    } finally {
      setMemberBusy(null);
    }
  };

  const sendTransfer = async () => {
    if (!transfer) return;
    if (!address.trim()) {
      notify('请填写目标服务器地址', 'warning');
      return;
    }
    setBusy(transfer.id);
    try {
      await api('player/transfer', { target: transfer.id, address: address.trim() });
      notify(`已请求 ${transfer.name || transfer.id} 转服`, 'success');
      setTransfer(null);
      setAddress('');
      load();
    } catch (failure) {
      notify(failure.message || '发送转服失败', 'error');
    } finally {
      setBusy('');
    }
  };

  const copy = async text => {
    try {
      await copyText(String(text));
      notify('已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const refresh = () => {
    load();
    loadMembers();
  };

  const content = (
    <Stack spacing={1.6}>
      {roomIndex !== null && (
        <Tabs
          id="players-tabs"
          value={tab}
          onChange={(_, value) => setTab(value)}
          variant="scrollable"
          allowScrollButtonsMobile
        >
          <Tab label={proxy ? `已进入世界（${visible.length}）` : '世界玩家（目标服务器）'} />
          <Tab label={`网易房间成员（${members.length}）`} />
        </Tabs>
      )}
      {tab === 0 && (
        <TabPanel owner="players-tabs" index={0}>
          {!proxy && (
            <Alert severity="info">
              当前为转服模式。世界玩家由目标服务器管理，这里不提供世界玩家列表、踢人或转服； 「网易房间成员」仍会显示
              TanLobby 房间成员（可能已进入目标服务器），可按房间踢出。
            </Alert>
          )}
          {proxy && error && <Alert severity="error">{error}</Alert>}
          {transfer && (
            <Alert severity="warning">
              <Stack spacing={1}>
                <Typography variant="body2">
                  将 {transfer.name || transfer.id} 转服到其他服务器。这是实验功能，目标服务器仍需支持网易协议。
                </Typography>
                <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                  <TextField
                    size="small"
                    label="目标地址"
                    placeholder="例如 127.0.0.1:19132"
                    value={address}
                    onChange={event => setAddress(event.target.value)}
                    fullWidth
                  />
                  <Button variant="contained" color="warning" onClick={sendTransfer} disabled={busy === transfer.id}>
                    发送转服
                  </Button>
                  <Button onClick={() => setTransfer(null)}>取消</Button>
                </Stack>
              </Stack>
            </Alert>
          )}
          {!proxy ? null : loading && !players.length ? (
            <Box sx={{ py: 5, display: 'grid', placeItems: 'center' }}>
              <CircularProgress />
            </Box>
          ) : visible.length === 0 ? (
            <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
              {roomIndex === null ? '当前没有在线玩家。' : '这个房间暂时没有玩家。'}
            </Typography>
          ) : fullScreen ? (
            <Stack spacing={1.2}>
              {visible.map(player => {
                const meta = stateMeta(player.state);
                return (
                  <Card key={player.id} variant="outlined">
                    <CardContent sx={{ p: 1.5, '&:last-child': { pb: 1.5 } }}>
                      <Stack direction="row" spacing={1} alignItems="flex-start" justifyContent="space-between">
                        <Stack direction="row" spacing={1} alignItems="center" sx={{ minWidth: 0 }}>
                          <Avatar src={player.avatar_url || undefined} sx={{ width: 36, height: 36, fontSize: 14 }}>
                            {(player.name || '?').slice(0, 1)}
                          </Avatar>
                          <Box sx={{ minWidth: 0 }}>
                            <Stack direction="row" spacing={0.5} alignItems="center">
                              <Typography fontWeight={750} noWrap>
                                {player.name || player.id}
                              </Typography>
                              <IconButton
                                size="small"
                                aria-label="复制玩家 ID"
                                onClick={() => copy(player.id)}
                                sx={{ p: 0.5 }}
                              >
                                <ContentCopy fontSize="small" />
                              </IconButton>
                            </Stack>
                            <Typography variant="caption" color="text.secondary" display="block" noWrap>
                              {player.uid ? `UID ${player.uid} · ` : ''}
                              {player.account || '未知账号'}
                            </Typography>
                          </Box>
                        </Stack>
                        <Chip size="small" color={meta.color} label={meta.label} />
                      </Stack>
                      <Stack direction="row" spacing={1.5} flexWrap="wrap" useFlexGap sx={{ mt: 1 }}>
                        <Typography variant="caption">
                          房间 {player.room}
                          {player.room_id ? ` · ${player.room_id}` : ''}
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          在线 {formatUptime(player.uptime_seconds)}
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          ↑ {player.up_packets ?? 0} / ↓ {player.down_packets ?? 0}
                        </Typography>
                      </Stack>
                      {observationSummary(player) && (
                        <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.6 }}>
                          {observationSummary(player)}
                        </Typography>
                      )}
                      <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap sx={{ mt: 1.2 }}>
                        {proxy && player.state === 'joined' && (
                          <Button
                            size="small"
                            color="warning"
                            startIcon={<ExitToApp />}
                            disabled={busy === player.id}
                            onClick={() => {
                              setTransfer(player);
                              setAddress('');
                            }}
                          >
                            转服
                          </Button>
                        )}
                        <Button
                          size="small"
                          startIcon={<PersonAdd />}
                          disabled={
                            !player.uid ||
                            friendUIDs.has(peUID(player.uid || player.room_player_id)) ||
                            friendBusy === player.id
                          }
                          onClick={() => addFriend(player)}
                        >
                          {friendUIDs.has(peUID(player.uid || player.room_player_id)) ? '已是好友' : '加好友'}
                        </Button>
                        <Button
                          size="small"
                          color="warning"
                          startIcon={<Block />}
                          disabled={busy === player.id || !player.room_player_id}
                          onClick={() => roomKick(player)}
                        >
                          房间踢出
                        </Button>
                        <Button
                          size="small"
                          color="error"
                          startIcon={<PersonOff />}
                          disabled={busy === player.id}
                          onClick={() => kick(player)}
                        >
                          断开
                        </Button>
                        <Button
                          size="small"
                          startIcon={<Article />}
                          onClick={() => openDirectory(player.uid || player.name || '')}
                        >
                          档案
                        </Button>
                      </Stack>
                    </CardContent>
                  </Card>
                );
              })}
            </Stack>
          ) : (
            <TableContainer sx={{ maxHeight: 420 }}>
              <Table size="small" stickyHeader sx={{ minWidth: 680 }}>
                <TableHead>
                  <TableRow>
                    <TableCell>玩家</TableCell>
                    <TableCell>房间</TableCell>
                    <TableCell>状态</TableCell>
                    <TableCell>在线时长</TableCell>
                    <TableCell>流量</TableCell>
                    <TableCell align="right">操作</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {visible.map(player => {
                    const meta = stateMeta(player.state);
                    return (
                      <TableRow key={player.id} hover>
                        <TableCell>
                          <Stack direction="row" spacing={0.8} alignItems="center">
                            <Avatar src={player.avatar_url || undefined} sx={{ width: 28, height: 28, fontSize: 12 }}>
                              {(player.name || '?').slice(0, 1)}
                            </Avatar>
                            <Stack direction="row" spacing={0.5} alignItems="center">
                              <Typography variant="body2" fontWeight={700}>
                                {player.name || player.id}
                              </Typography>
                              <Tooltip title="复制玩家 ID">
                                <IconButton size="small" aria-label="复制玩家 ID" onClick={() => copy(player.id)}>
                                  <ContentCopy fontSize="inherit" />
                                </IconButton>
                              </Tooltip>
                            </Stack>
                          </Stack>
                          <Typography variant="caption" color="text.secondary">
                            {player.uid ? `UID ${player.uid} · ` : ''}
                            {player.account || '未知账号'}
                          </Typography>
                        </TableCell>
                        <TableCell>
                          <Typography variant="body2">房间 {player.room}</Typography>
                          {player.room_id ? (
                            <Typography variant="caption" color="text.secondary">
                              {player.room_id}
                            </Typography>
                          ) : null}
                        </TableCell>
                        <TableCell>
                          <Chip size="small" color={meta.color} label={meta.label} />
                        </TableCell>
                        <TableCell>
                          <Typography variant="body2">{formatUptime(player.uptime_seconds)}</Typography>
                          {observationSummary(player) && (
                            <Typography variant="caption" color="text.secondary" display="block">
                              {observationSummary(player)}
                            </Typography>
                          )}
                        </TableCell>
                        <TableCell>
                          <Typography variant="caption" color="text.secondary">
                            ↑ {player.up_packets ?? 0} / ↓ {player.down_packets ?? 0}
                          </Typography>
                        </TableCell>
                        <TableCell align="right">
                          <Tooltip title="查看玩家档案">
                            <span>
                              <IconButton
                                size="small"
                                aria-label="查看玩家档案"
                                onClick={() => openDirectory(player.uid || player.name || '')}
                              >
                                <Article fontSize="small" />
                              </IconButton>
                            </span>
                          </Tooltip>
                          <Tooltip
                            title={
                              friendUIDs.has(peUID(player.uid || player.room_player_id)) ? '已是好友' : '发送好友申请'
                            }
                          >
                            <span>
                              <IconButton
                                size="small"
                                aria-label="加好友"
                                onClick={() => addFriend(player)}
                                disabled={
                                  !player.uid ||
                                  friendUIDs.has(peUID(player.uid || player.room_player_id)) ||
                                  friendBusy === player.id
                                }
                              >
                                <PersonAdd fontSize="small" />
                              </IconButton>
                            </span>
                          </Tooltip>
                          {proxy && player.state === 'joined' && (
                            <Tooltip title="转服到其他服务器（实验）">
                              <span>
                                <IconButton
                                  size="small"
                                  color="warning"
                                  aria-label="转服玩家"
                                  onClick={() => {
                                    setTransfer(player);
                                    setAddress('');
                                  }}
                                  disabled={busy === player.id}
                                >
                                  <ExitToApp fontSize="small" />
                                </IconButton>
                              </span>
                            </Tooltip>
                          )}
                          <Tooltip title="从房间踢出（网易房间管理）">
                            <span>
                              <IconButton
                                size="small"
                                color="warning"
                                aria-label="从房间踢出"
                                onClick={() => roomKick(player)}
                                disabled={busy === player.id || !player.room_player_id}
                              >
                                <Block fontSize="small" />
                              </IconButton>
                            </span>
                          </Tooltip>
                          <Tooltip title="断开玩家">
                            <span>
                              <IconButton
                                size="small"
                                color="error"
                                aria-label="断开玩家"
                                onClick={() => kick(player)}
                                disabled={busy === player.id}
                              >
                                <PersonOff fontSize="small" />
                              </IconButton>
                            </span>
                          </Tooltip>
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </TableContainer>
          )}
        </TabPanel>
      )}
      {tab === 1 && (
        <TabPanel owner="players-tabs" index={1}>
          <Stack spacing={1.4}>
            <Alert severity="info" variant="outlined">
              {proxy
                ? '这里显示网易房间里的成员，包括已进房但还没进入世界的玩家；状态来自房间控制连接。'
                : '这里显示 TanLobby 房间成员。转服模式下 CubeDock 无法判断成员是否已进入目标服务器；房间踢出会向对方客户端发起离开房间流程。'}
            </Alert>
            {membersError && <Alert severity="error">{membersError}</Alert>}
            {membersLoading && members.length === 0 ? (
              <Box sx={{ py: 5, display: 'grid', placeItems: 'center' }}>
                <CircularProgress />
              </Box>
            ) : members.length === 0 ? (
              <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
                当前没有网易房间成员。
              </Typography>
            ) : fullScreen ? (
              <Stack spacing={1.2}>
                {members.map(member => {
                  const memberStatus = !proxy
                    ? { label: '房间成员', color: 'info' }
                    : member.in_world
                      ? { label: '已进入世界', color: 'success' }
                      : member.connected
                        ? { label: '已连接，等待进入世界', color: 'info' }
                        : { label: '在房间中', color: 'warning' };
                  return (
                    <Card key={member.id || member.room_player_id} variant="outlined">
                      <CardContent sx={{ p: 1.5, '&:last-child': { pb: 1.5 } }}>
                        <Stack direction="row" spacing={1.2} alignItems="center">
                          <Avatar src={member.avatar_url || undefined} sx={{ width: 40, height: 40, fontSize: 15 }}>
                            {(member.name || '?').slice(0, 1)}
                          </Avatar>
                          <Box sx={{ minWidth: 0, flexGrow: 1 }}>
                            <Typography fontWeight={750} noWrap>
                              {member.name || `房间玩家 ${member.room_player_id}`}
                            </Typography>
                            <Typography variant="caption" color="text.secondary" display="block" noWrap>
                              {member.uid ? `UID ${member.uid} · ` : ''}房间玩家 {member.room_player_id}
                            </Typography>
                          </Box>
                          <Chip size="small" color={memberStatus.color} label={memberStatus.label} />
                        </Stack>
                        <Stack
                          direction="row"
                          justifyContent="space-between"
                          alignItems="center"
                          spacing={1}
                          sx={{ mt: 1 }}
                        >
                          <Typography variant="caption" color="text.secondary">
                            加入 {member.joined_at || '—'}
                          </Typography>
                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap justifyContent="flex-end">
                            <Button
                              size="small"
                              startIcon={<PersonAdd />}
                              disabled={
                                !member.room_player_id ||
                                friendUIDs.has(peUID(member.uid || member.room_player_id)) ||
                                friendBusy === (member.id || `r${member.room_player_id}`)
                              }
                              onClick={() => addFriendMember(member)}
                            >
                              {friendUIDs.has(peUID(member.uid || member.room_player_id)) ? '已是好友' : '加好友'}
                            </Button>
                            <Button
                              size="small"
                              color="warning"
                              startIcon={<Block />}
                              disabled={memberBusy === member.room_player_id}
                              onClick={() => kickMember(member)}
                            >
                              房间踢出
                            </Button>
                          </Stack>
                        </Stack>
                      </CardContent>
                    </Card>
                  );
                })}
              </Stack>
            ) : (
              <TableContainer sx={{ maxHeight: 420 }}>
                <Table size="small" stickyHeader>
                  <TableHead>
                    <TableRow>
                      <TableCell>房间玩家</TableCell>
                      <TableCell>状态</TableCell>
                      <TableCell>加入时间</TableCell>
                      <TableCell align="right">操作</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {members.map(member => {
                      const status = !proxy
                        ? { label: '房间成员', color: 'info' }
                        : member.in_world
                          ? { label: '已进入世界', color: 'success' }
                          : member.connected
                            ? { label: '已连接，等待进入世界', color: 'info' }
                            : { label: '在房间中', color: 'warning' };
                      return (
                        <TableRow key={member.id || member.room_player_id} hover>
                          <TableCell>
                            <Stack direction="row" spacing={1} alignItems="center">
                              <Avatar src={member.avatar_url || undefined} sx={{ width: 30, height: 30, fontSize: 13 }}>
                                {(member.name || '?').slice(0, 1)}
                              </Avatar>
                              <Box sx={{ minWidth: 0 }}>
                                <Typography variant="body2" fontWeight={700}>
                                  {member.name || `房间玩家 ${member.room_player_id}`}
                                </Typography>
                                <Typography variant="caption" color="text.secondary" display="block">
                                  {member.uid ? `UID ${member.uid} · ` : ''}房间玩家 {member.room_player_id}
                                </Typography>
                              </Box>
                            </Stack>
                          </TableCell>
                          <TableCell>
                            <Chip size="small" color={status.color} label={status.label} />
                          </TableCell>
                          <TableCell>{member.joined_at || '—'}</TableCell>
                          <TableCell align="right">
                            <Tooltip
                              title={
                                friendUIDs.has(peUID(member.uid || member.room_player_id)) ? '已是好友' : '发送好友申请'
                              }
                            >
                              <span>
                                <IconButton
                                  size="small"
                                  aria-label="加好友"
                                  onClick={() => addFriendMember(member)}
                                  disabled={
                                    !member.room_player_id ||
                                    friendUIDs.has(peUID(member.uid || member.room_player_id)) ||
                                    friendBusy === (member.id || `r${member.room_player_id}`)
                                  }
                                >
                                  <PersonAdd fontSize="small" />
                                </IconButton>
                              </span>
                            </Tooltip>
                            <Tooltip title="从网易房间踢出">
                              <span>
                                <IconButton
                                  size="small"
                                  color="warning"
                                  aria-label="从网易房间踢出"
                                  onClick={() => kickMember(member)}
                                  disabled={memberBusy === member.room_player_id}
                                >
                                  <Block fontSize="small" />
                                </IconButton>
                              </span>
                            </Tooltip>
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
              </TableContainer>
            )}
          </Stack>
        </TabPanel>
      )}
    </Stack>
  );

  return (
    <Card>
      <CardContent>
        <Stack
          direction={{ xs: 'column', sm: 'row' }}
          justifyContent="space-between"
          alignItems={{ xs: 'stretch', sm: 'center' }}
          spacing={1}
        >
          <Box>
            <Typography variant="h6">房间玩家</Typography>
            <Typography variant="caption" color="text.secondary">
              {!running
                ? '房间未运行'
                : proxy
                  ? `${members.length} 人在房间 · ${visible.length} 人已进入服务器`
                  : `${members.length} 个房间成员 · 世界状态由目标服务器管理`}
              {' · '}
              {autoRefresh ? '每 2 秒刷新' : '自动刷新已暂停'}
            </Typography>
          </Box>
          <Stack direction="row" spacing={0.5} alignItems="center" justifyContent="flex-end">
            <Button size="small" startIcon={<Article />} onClick={() => openDirectory('')}>
              玩家档案
            </Button>
            <Tooltip title="刷新玩家列表">
              <span>
                <IconButton
                  size="small"
                  onClick={refresh}
                  disabled={loading || membersLoading || !running}
                  aria-label="刷新玩家列表"
                >
                  {loading || membersLoading ? <CircularProgress size={16} /> : <Refresh fontSize="small" />}
                </IconButton>
              </span>
            </Tooltip>
          </Stack>
        </Stack>
        {!running ? (
          <Typography variant="body2" color="text.secondary" sx={{ py: 2, textAlign: 'center' }}>
            {proxy
              ? '启动房间后，这里会区分「只加入房间」和「已进入服务器」的玩家。'
              : '启动房间后，这里会显示 TanLobby 房间成员；是否已进入目标服务器由目标服务器管理。'}
          </Typography>
        ) : (
          <Box sx={{ mt: 1.5 }}>{content}</Box>
        )}
        <Dialog open={directoryOpen} onClose={() => setDirectoryOpen(false)} fullWidth maxWidth="sm">
          <DialogTitle>玩家档案</DialogTitle>
          <DialogContent>
            <Stack spacing={1.5} sx={{ pt: 0.5 }}>
              {!directoryEnabled && (
                <Alert severity="info" variant="outlined">
                  已在「全局设置」关闭玩家档案历史；关闭期间不会记录新的玩家，已有记录仍可查看或清空。
                </Alert>
              )}
              <Stack direction="row" spacing={1}>
                <TextField
                  size="small"
                  label="搜索 UID / 昵称 / 曾用名 / IP 前缀"
                  value={directoryQuery}
                  onChange={event => setDirectoryQuery(event.target.value)}
                  onKeyDown={event => {
                    if (event.key === 'Enter') loadDirectory(directoryQuery);
                  }}
                  fullWidth
                />
                <Button variant="contained" startIcon={<Search />} onClick={() => loadDirectory(directoryQuery)}>
                  搜索
                </Button>
              </Stack>
              {directoryError && <Alert severity="error">{directoryError}</Alert>}
              {directoryLoading ? (
                <Box sx={{ py: 3, display: 'grid', placeItems: 'center' }}>
                  <CircularProgress size={22} />
                </Box>
              ) : directoryEntries.length === 0 ? (
                <Typography variant="body2" color="text.secondary" sx={{ py: 2, textAlign: 'center' }}>
                  {directoryQuery
                    ? '没有匹配的玩家档案。'
                    : '本机还没有玩家档案。玩家以代理模式进入服务器后会记录在这里。'}
                </Typography>
              ) : (
                <Stack spacing={1}>
                  {directoryEntries.map(entry => (
                    <Card key={entry.uid} variant="outlined">
                      <CardContent sx={{ p: 1.25, '&:last-child': { pb: 1.25 } }}>
                        <Typography fontWeight={700}>{entry.name || `UID ${entry.uid}`}</Typography>
                        <Typography variant="caption" color="text.secondary" display="block">
                          UID {entry.uid}
                          {entry.former_names?.length ? ` · 曾用名 ${entry.former_names.join('、')}` : ''}
                        </Typography>
                        <Typography variant="caption" color="text.secondary" display="block">
                          {[entry.device_os, entry.device_model].filter(Boolean).join(' ')}
                          {entry.client_version ? ` · v${entry.client_version}` : ''}
                          {entry.device_hash ? ` · 设备 ${entry.device_hash}` : ''}
                        </Typography>
                        <Typography variant="caption" color="text.secondary" display="block">
                          {entry.addresses?.length ? `来源 ${entry.addresses.join('、')}` : '来源 未知（中继或未记录）'}
                          {entry.first_seen ? ` · 首次 ${entry.first_seen}` : ''}
                          {entry.last_seen ? ` · 最近 ${entry.last_seen}` : ''}
                        </Typography>
                      </CardContent>
                    </Card>
                  ))}
                </Stack>
              )}
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button color="error" onClick={clearDirectory} disabled={directoryBusy}>
              清空档案
            </Button>
            <Button onClick={() => setDirectoryOpen(false)}>关闭</Button>
          </DialogActions>
        </Dialog>
      </CardContent>
    </Card>
  );
}

export default React.memo(RoomPlayers);
