import { homeView } from './roomView.js';
import React, { useState } from 'react';
import { Alert, Box, Button, Card, CardContent, IconButton, Tooltip } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { ContentCopy, PlayArrow, QrCode2, RestartAlt, Stop } from './ui/index.js';
import { api, restartRoom, startRoom, stopRoom } from './api.js';
import { copyText, errorStageLabel, phaseLabel } from './util.js';
import { useConfirm, useToast } from './App.jsx';
import { jsonEqual, refreshServer, useServerStatus } from './serverStore.js';
import AccountAvatar from './AccountAvatar.jsx';
import ShareRoomDialog from './ShareRoomDialog.jsx';
import PhaseDot from './StatusDot.jsx';

const EMPTY_HOME = {
  accounts: [],
  activeRooms: [],
  stopped: [],
  online: 0,
  offline: 0,
  allStarted: false,
  allOnline: false,
  phase: 'stopped',
  running: false,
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

function isAbnormal(room) {
  return Boolean(room?.last_error || room?.phase === 'retrying' || room?.phase === 'upstream_offline');
}

function accountLabel(account, index) {
  return account?.name || account?.label || account?.email || `房间 ${index + 1}`;
}

// HomePage is the unified home for desktop and the Android app: a compact
// summary bar with the batch actions and one card per account/room. Rooms with
// errors sort to the front and show their error hint; stopped accounts show a
// direct 启动 button. It replaces the old Overview + MobileHome pair.
function HomePage({ onOpenSetup, onOpenAccount, onOpenLogs }) {
  const notify = useToast();
  const confirm = useConfirm();
  const [busyAction, setBusyAction] = useState('');
  const [roomBusy, setRoomBusy] = useState('');
  const [actionError, setActionError] = useState('');
  const [share, setShare] = useState(null);
  const view = useServerStatus(homeView, jsonEqual) || EMPTY_HOME;
  const { accounts, activeRooms, stopped, online, offline, allStarted, allOnline } = view;
  const retrying = activeRooms.filter(row => row.room.phase === 'retrying').length;
  const abnormal = activeRooms.filter(row => isAbnormal(row.room)).length;
  const activeOrdered = [...activeRooms].sort(
    (left, right) => Number(isAbnormal(right.room)) - Number(isAbnormal(left.room)),
  );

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
    setBusyAction(path);
    setActionError('');
    try {
      await api(path, {});
      await refreshServer();
    } catch (failure) {
      const message = failure.message || '操作失败';
      const detail = path === 'start' ? `${message}（已回滚本次启动的房间，详情见控制台日志）` : message;
      setActionError(detail);
      notify(detail, 'error');
    } finally {
      setBusyAction('');
    }
  };

  const roomCall = async (kind, index, account) => {
    if (!account) return;
    setRoomBusy(`${kind}:${index}`);
    try {
      if (kind === 'start') await startRoom(index, account);
      else if (kind === 'stop') await stopRoom(index, account);
      else await restartRoom(index, account);
      await refreshServer();
    } catch (failure) {
      notify(failure.message || '操作失败', 'error');
    } finally {
      setRoomBusy('');
    }
  };

  const copyRoom = async roomId => {
    try {
      await copyText(String(roomId));
      notify('房间号已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const caption = activeRooms.some(row => row.roomId)
    ? '按方案选择下方房间号，在「本地联机」中搜索。'
    : activeRooms.length
      ? '暂无可分享的房间号，请查看下方房间状态。'
      : '启动房间后，可在下方复制房间号。';

  return (
    <Stack spacing={{ xs: 2, sm: 2.4 }}>
      {actionError && (
        <Alert
          severity="error"
          onClose={() => setActionError('')}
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

      {accounts.length === 0 && onOpenSetup && (
        <Alert
          severity="info"
          action={
            <Button color="inherit" size="small" onClick={onOpenSetup}>
              打开首次设置
            </Button>
          }
        >
          还没有账号。按向导添加一个网易账号并运行预检。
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
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.2}>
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
          </Stack>
        </Stack>
      </Box>

      {accounts.length > 0 && (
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
                      <Typography variant="caption" color="text.secondary" noWrap display="block">
                        {profileName} · {proxy ? `${room.players ?? 0} 人` : '转服模式'}
                      </Typography>
                    </Box>
                    <PhaseDot phase={room.phase} />
                  </Stack>

                  {roomId ? (
                    <Stack direction="row" spacing={0.4} alignItems="center" sx={{ mt: 1.2 }}>
                      <Typography
                        fontFamily="var(--cd-mono)"
                        fontWeight={800}
                        sx={{
                          fontSize: { xs: 22, sm: 24 },
                          letterSpacing: '0.02em',
                          flexGrow: 1,
                          minWidth: 0,
                          wordBreak: 'break-all',
                        }}
                      >
                        {roomId}
                      </Typography>
                      <Tooltip title="复制房间号">
                        <IconButton size="small" aria-label="复制房间号" onClick={() => copyRoom(roomId)}>
                          <ContentCopy sx={{ fontSize: 18 }} />
                        </IconButton>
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
                      <Typography variant="caption" color="text.secondary" noWrap display="block">
                        {profileName} · 未开房
                      </Typography>
                    </Box>
                    <PhaseDot phase="stopped" />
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
      )}

      <ShareRoomDialog
        open={!!share}
        onClose={() => setShare(null)}
        roomId={share?.roomId}
        ownerUid={share?.ownerUid}
        roomName={share?.roomName}
        password={share?.password}
      />
    </Stack>
  );
}

export default React.memo(HomePage);
