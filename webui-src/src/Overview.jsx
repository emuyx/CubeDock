import { homeView } from './roomView.js';
import React, { useState } from 'react';
import { Alert, Box, Button, Divider, IconButton, List, ListItemButton, ListItemText, Tooltip } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { ChevronRight, ContentCopy, PlayArrow, QrCode2, Stop } from './ui/index.js';
import { api } from './api.js';
import { copyText, errorStageLabel } from './util.js';
import { useConfirm, useToast } from './App.jsx';
import { jsonEqual, refreshServer, useServerStatus } from './serverStore.js';
import AccountAvatar from './AccountAvatar.jsx';
import LiveDuration from './LiveDuration.jsx';
import ShareRoomDialog from './ShareRoomDialog.jsx';
import PhaseDot from './StatusDot.jsx';

function Metric({ label, value, hint }) {
  return (
    <Box sx={{ minWidth: 0 }}>
      <Typography variant="caption" color="text.secondary" display="block">
        {label}
      </Typography>
      <Typography variant="h6" fontWeight={800} sx={{ lineHeight: 1.25 }}>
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

function Overview({ onOpenSetup, onOpenAccount, onOpenLogs }) {
  const notify = useToast();
  const confirm = useConfirm();
  const [busyAction, setBusyAction] = useState('');
  const [actionError, setActionError] = useState('');
  const [share, setShare] = useState(null);
  const view = useServerStatus(homeView, jsonEqual) || EMPTY_HOME;
  const { accounts, activeRooms, stopped, online, offline, allStarted, allOnline } = view;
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

  const copyRoom = async roomId => {
    try {
      await copyText(String(roomId));
      notify('房间号已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  return (
    <Stack spacing={{ xs: 2.2, sm: 3 }}>
      {view.lastError && (
        <Alert severity="warning">
          <Stack spacing={0.5}>
            <Typography variant="body2">{view.lastError}</Typography>
            {view.errorHint && (
              <Typography variant="caption" color="text.secondary" display="block">
                {view.errorStage ? `${errorStageLabel(view.errorStage)} · ` : ''}建议：{view.errorHint}
              </Typography>
            )}
          </Stack>
        </Alert>
      )}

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
        <Stack
          direction={{ xs: 'column', md: 'row' }}
          spacing={{ xs: 2, md: 3 }}
          justifyContent="space-between"
          alignItems={{ xs: 'stretch', md: 'flex-start' }}
        >
          <Box sx={{ minWidth: 0 }}>
            <Stack direction="row" spacing={1} alignItems="center">
              <PhaseDot phase={view.phase} />
              <Typography variant="overline" color="text.secondary" fontWeight={800}>
                本地联机房间
              </Typography>
            </Stack>
            <Typography variant="h4" sx={{ mt: 1, fontWeight: 800 }}>
              {activeRooms.length ? (
                <>
                  {online} / {accounts.length} 在线
                </>
              ) : (
                '未启动'
              )}
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
              {activeRooms.some(row => row.roomId)
                ? '按方案选择下方房间号，在「本地联机」中搜索。'
                : activeRooms.length
                  ? '暂无可分享的房间号，请查看下方房间状态。'
                  : '启动房间后，可在下方复制房间号。'}
            </Typography>
            {offline > 0 && (
              <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.6 }}>
                {offline} 个房间检测到后端服务器离线，正在等待恢复，暂不可加入。
              </Typography>
            )}
          </Box>

          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            spacing={1.2}
            sx={{ flexShrink: 0, alignSelf: { xs: 'stretch', md: 'flex-start' } }}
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
          </Stack>
        </Stack>

        <Divider sx={{ my: { xs: 2, sm: 2.5 } }} />

        <Stack sx={{ display: 'grid', gridTemplateColumns: 'repeat(3, minmax(0, 1fr))', gap: 1 }}>
          <Metric label="在线玩家" value={view.players ?? 0} hint="仅代理模式" />
          <Metric label="账号" value={accounts.length} hint={`${activeRooms.length} 个运行中`} />
          <Metric
            label="在线时间"
            value={<LiveDuration since={view.running ? view.connectedAt : ''} />}
            hint={view.retryAt ? '等待自动重连' : undefined}
          />
        </Stack>
      </Box>

      {activeRooms.length > 0 && (
        <Box className="cd-reading-surface">
          <Stack direction="row" justifyContent="space-between" alignItems="baseline">
            <Typography variant="h6">运行中的房间</Typography>
            <Typography variant="caption" color="text.secondary">
              {activeRooms.length} 个
            </Typography>
          </Stack>
          <Box>
            {activeRooms.map(({ room, index, roomId, profileName, roomName, roomPassword }) => (
              <Box key={index} sx={{ py: 1.4, borderTop: 1, borderColor: 'divider' }}>
                <Stack
                  direction={{ xs: 'column', sm: 'row' }}
                  spacing={{ xs: 1, sm: 2 }}
                  justifyContent="space-between"
                  alignItems={{ xs: 'stretch', sm: 'center' }}
                >
                  <Box sx={{ minWidth: 0 }}>
                    <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                      <AccountAvatar account={accounts[index]} size={28} />
                      <PhaseDot phase={room.phase} />
                      <Typography fontWeight={750} noWrap>
                        房间 {index + 1}
                        <Box component="span" sx={{ color: 'text.secondary', fontWeight: 400 }}>
                          {' · '}
                          {room.account || accounts[index]?.name || accounts[index]?.label || '—'}
                        </Box>
                      </Typography>
                    </Stack>
                    <Stack
                      direction="row"
                      spacing={0.8}
                      alignItems="center"
                      sx={{ mt: 0.3 }}
                      flexWrap="wrap"
                      useFlexGap
                    >
                      <Typography variant="h6" fontWeight={750} fontFamily="var(--cd-mono)">
                        {roomId || '未开房'}
                      </Typography>
                      {roomId ? (
                        <Tooltip title="复制房间号">
                          <IconButton
                            size="small"
                            aria-label="复制房间号"
                            onClick={() => copyRoom(roomId)}
                            sx={{ p: 0.3 }}
                          >
                            <ContentCopy sx={{ fontSize: 14 }} />
                          </IconButton>
                        </Tooltip>
                      ) : null}
                      <Typography variant="caption" color="text.secondary">
                        {room.connection_mode === 'proxy' ? `${room.players ?? 0} 人` : '人数不可见'}
                      </Typography>
                      <Typography variant="caption" color="text.secondary" noWrap>
                        · {profileName}
                      </Typography>
                    </Stack>
                  </Box>
                  <Stack direction="row" spacing={0.5} alignItems="center" justifyContent="flex-end">
                    <Tooltip title="分享房间二维码">
                      <span>
                        <IconButton
                          size="small"
                          aria-label="分享房间二维码"
                          title="分享房间二维码"
                          disabled={!roomId || !accounts[index]?.uid}
                          onClick={() =>
                            setShare({
                              roomId,
                              ownerUid: accounts[index]?.uid,
                              roomName,
                              password: roomPassword,
                            })
                          }
                        >
                          <QrCode2 fontSize="small" />
                        </IconButton>
                      </span>
                    </Tooltip>
                    <Button size="small" onClick={() => onOpenAccount?.(index)}>
                      仪表盘
                    </Button>
                  </Stack>
                </Stack>
              </Box>
            ))}
          </Box>
        </Box>
      )}

      {stopped.length > 0 && (
        <Box>
          <Stack direction="row" justifyContent="space-between" alignItems="baseline">
            <Typography variant="h6">{activeRooms.length ? '未启动的账号' : '账号仪表盘'}</Typography>
            <Typography variant="caption" color="text.secondary">
              {stopped.length} 个
            </Typography>
          </Stack>
          <List
            disablePadding
            sx={{
              mt: 1,
              border: 1,
              borderColor: 'divider',
              borderRadius: 1,
              overflow: 'hidden',
              bgcolor: 'background.paper',
            }}
          >
            {stopped.map(({ account, index }, position) => {
              const name = account.name || account.label || account.email || `房间 ${index + 1}`;
              const phase = '未开房';
              return (
                <ListItemButton
                  key={index}
                  aria-label={`打开 ${name} 的仪表盘`}
                  onClick={() => onOpenAccount?.(index)}
                  sx={{ minHeight: 56, px: 1.5, borderTop: position ? 1 : 0, borderColor: 'divider' }}
                >
                  <AccountAvatar account={account} size={32} />
                  <ListItemText
                    sx={{ ml: 1.2 }}
                    primary={name}
                    secondary={`房间 ${index + 1} · ${phase}`}
                    slotProps={{ primary: { fontWeight: 700 } }}
                  />
                  <ChevronRight fontSize="small" />
                </ListItemButton>
              );
            })}
          </List>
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

export default React.memo(Overview);
