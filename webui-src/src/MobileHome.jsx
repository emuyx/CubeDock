import React, { useState } from 'react';
import { Alert, Box, Button, Card, CardContent, IconButton, Tooltip } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { ContentCopy, PlayArrow, QrCode2, Stop } from './ui/index.js';
import { api } from './api.js';
import { copyText, errorStageLabel, phaseLabel } from './util.js';
import { useToast } from './App.jsx';
import AccountAvatar from './AccountAvatar.jsx';
import LiveDuration from './LiveDuration.jsx';
import ShareRoomDialog from './ShareRoomDialog.jsx';
import PhaseDot from './StatusDot.jsx';

function StatTile({ label, value, hint }) {
  return (
    <Card variant="outlined" sx={{ borderRadius: '16px' }}>
      <CardContent sx={{ p: 1.4, '&:last-child': { pb: 1.4 } }}>
        <Typography variant="caption" color="text.secondary" noWrap display="block">
          {label}
        </Typography>
        <Typography variant="h6" fontWeight={800} noWrap sx={{ mt: 0.2, lineHeight: 1.2 }}>
          {value}
        </Typography>
        {hint ? (
          <Typography variant="caption" color="text.secondary" noWrap display="block">
            {hint}
          </Typography>
        ) : null}
      </CardContent>
    </Card>
  );
}

// MobileHome is the phone/tablet-native overview used in Android app mode.
export default function MobileHome({ status, onChanged, onOpenSetup, onOpenAccount }) {
  const notify = useToast();
  const [busy, setBusy] = useState(false);
  const [share, setShare] = useState(null);
  const accounts = status.accounts || [];
  const rooms = status.rooms || [];
  const profiles = status.config?.profiles || [];
  const profileOf = index =>
    profiles.find(profile => profile.id === (accounts[index]?.profile_id || profiles[0]?.id)) || profiles[0];
  const activeRooms = rooms
    .map((room, index) => ({ room, index }))
    .filter(({ room }) => room.phase && room.phase !== 'stopped');
  const roomIds = activeRooms.map(({ room }) => room.room_id).filter(Boolean);
  const multiplier = activeRooms.length > 1;
  const allStarted = accounts.length > 0 && activeRooms.length === accounts.length;
  const allOnline = accounts.length > 0 && activeRooms.every(({ room }) => room.phase === 'online');

  const call = async (path, message) => {
    setBusy(true);
    try {
      await api(path, {});
      notify(message, 'success');
      onChanged?.();
    } catch (failure) {
      notify(failure.message || '操作失败', 'error');
    } finally {
      setBusy(false);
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
    <Stack spacing={2}>
      {status.last_error && (
        <Alert severity="warning">
          <Stack spacing={0.5}>
            <Typography variant="body2">{status.last_error}</Typography>
            {status.error_hint && (
              <Typography variant="caption" color="text.secondary" display="block">
                {status.error_stage ? `${errorStageLabel(status.error_stage)} · ` : ''}建议：{status.error_hint}
              </Typography>
            )}
          </Stack>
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

      <Card className="cd-mobile-hero">
        <CardContent sx={{ p: 2 }}>
          <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
            <Stack direction="row" spacing={1} alignItems="center" sx={{ minWidth: 0 }}>
              <PhaseDot phase={status.phase} />
              <Typography variant="overline" color="text.secondary" fontWeight={800} noWrap>
                本地联机房间
              </Typography>
            </Stack>
            <Typography variant="caption" color="text.secondary" noWrap>
              {activeRooms.length}/{accounts.length} 运行中
            </Typography>
          </Stack>

          {roomIds.length === 0 ? (
            <Typography variant="h4" sx={{ mt: 1.4, color: 'text.disabled' }}>
              未启动
            </Typography>
          ) : (
            <Stack spacing={1} sx={{ mt: 1.4 }}>
              {roomIds.map((roomId, index) => (
                <Stack key={`${roomId}-${index}`} direction="row" spacing={0.8} alignItems="center">
                  <Typography
                    variant={multiplier ? 'h4' : 'h3'}
                    fontFamily="ui-monospace, monospace"
                    fontWeight={800}
                    sx={{ letterSpacing: '0.02em', lineHeight: 1.1, wordBreak: 'break-all' }}
                  >
                    {roomId}
                  </Typography>
                  <IconButton size="small" aria-label="复制房间号" onClick={() => copyRoom(roomId)}>
                    <ContentCopy fontSize="small" />
                  </IconButton>
                  {multiplier && (
                    <Typography variant="caption" color="text.secondary" noWrap>
                      房间 {index + 1}
                    </Typography>
                  )}
                </Stack>
              ))}
            </Stack>
          )}

          <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
            {multiplier
              ? '玩家搜索任一房间号都可以进入同一个世界。'
              : roomIds.length
                ? '在网易我的世界「本地联机」中搜索这个房间号。'
                : '启动房间后，房间号会显示在这里。'}
          </Typography>

          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.2} sx={{ mt: 2 }}>
            <Button
              variant="contained"
              size="large"
              fullWidth
              startIcon={<PlayArrow />}
              disabled={busy || allStarted || accounts.length === 0}
              onClick={() => call('start', '剩余房间正在启动')}
            >
              {allStarted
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
              fullWidth
              startIcon={<Stop />}
              disabled={busy || activeRooms.length === 0}
              onClick={() => call('stop', '正在停止全部房间')}
            >
              停止全部房间
            </Button>
          </Stack>
        </CardContent>
      </Card>

      <Box
        sx={{
          display: 'grid',
          gap: 1.2,
          gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
        }}
      >
        <StatTile label="在线玩家" value={status.players ?? 0} hint="仅代理模式" />
        <StatTile label="账号" value={accounts.length} hint={`${activeRooms.length} 个运行中`} />
        <StatTile
          label="在线时间"
          value={<LiveDuration since={status.running ? status.connected_at : ''} />}
          hint={status.retry_at ? '等待重连' : undefined}
        />
      </Box>

      {activeRooms.length > 0 && (
        <Stack spacing={1}>
          <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ px: 0.5 }}>
            <Typography variant="subtitle1" fontWeight={800}>
              运行中的房间
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {activeRooms.length} 个
            </Typography>
          </Stack>
          <Box
            sx={{
              display: 'grid',
              gap: 1.2,
              gridTemplateColumns: { xs: '1fr', md: 'repeat(2, minmax(0, 1fr))' },
            }}
          >
            {activeRooms.map(({ room, index }) => (
              <Card key={index} variant="outlined" sx={{ borderRadius: '18px' }}>
                <CardContent sx={{ p: 1.6, '&:last-child': { pb: 1.6 } }}>
                  <Stack direction="row" spacing={1.2} alignItems="center">
                    <AccountAvatar account={accounts[index]} size={40} />
                    <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                      <Typography fontWeight={750} noWrap>
                        {accounts[index]?.name || accounts[index]?.label || `房间 ${index + 1}`}
                      </Typography>
                      <Typography variant="caption" color="text.secondary" noWrap display="block">
                        {room.profile_name || '默认配置'} ·{' '}
                        {room.connection_mode === 'proxy' ? `${room.players ?? 0} 人` : '人数不可见'}
                      </Typography>
                    </Box>
                    <PhaseDot phase={room.phase} />
                  </Stack>
                  <Stack direction="row" spacing={0.6} alignItems="center" sx={{ mt: 1.2 }}>
                    <Typography
                      variant="body2"
                      fontFamily="ui-monospace, monospace"
                      fontWeight={700}
                      noWrap
                      sx={{ flexGrow: 1 }}
                    >
                      {room.room_id || '未开房'}
                    </Typography>
                    {room.room_id ? (
                      <Tooltip title="复制房间号">
                        <IconButton size="small" aria-label="复制房间号" onClick={() => copyRoom(room.room_id)}>
                          <ContentCopy sx={{ fontSize: 18 }} />
                        </IconButton>
                      </Tooltip>
                    ) : null}
                    <Tooltip title="分享房间二维码">
                      <span>
                        <IconButton
                          size="small"
                          aria-label="分享房间二维码"
                          disabled={!room.room_id || !accounts[index]?.uid}
                          onClick={() =>
                            setShare({
                              roomId: room.room_id,
                              ownerUid: accounts[index]?.uid,
                              roomName: profileOf(index)?.room_name,
                            })
                          }
                        >
                          <QrCode2 fontSize="small" />
                        </IconButton>
                      </span>
                    </Tooltip>
                    <Button size="small" variant="contained" onClick={() => onOpenAccount?.(index)}>
                      仪表盘
                    </Button>
                  </Stack>
                </CardContent>
              </Card>
            ))}
          </Box>
        </Stack>
      )}

      {accounts.length > 0 && (
        <Stack spacing={1}>
          <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ px: 0.5 }}>
            <Typography variant="subtitle1" fontWeight={800}>
              账号仪表盘
            </Typography>
            <Typography variant="caption" color="text.secondary">
              {accounts.length} 个
            </Typography>
          </Stack>
          <Card>
            <CardContent sx={{ p: 0, '&:last-child': { pb: 0 } }}>
              {accounts.map((account, index) => {
                const room = rooms[index];
                const phase = room?.phase && room.phase !== 'stopped' ? phaseLabel(room.phase) : '未开房';
                const name = account.name || account.label || account.email || `房间 ${index + 1}`;
                return (
                  <button
                    key={index}
                    type="button"
                    aria-label={`打开 ${name} 的仪表盘`}
                    onClick={() => onOpenAccount?.(index)}
                    className="cd-mobile-account-row"
                    style={{
                      borderTop: index ? '1px solid var(--cd-divider)' : 0,
                    }}
                  >
                    <AccountAvatar account={account} size={36} />
                    <span className="cd-mobile-account-text">
                      <span className="cd-mobile-account-name">{name}</span>
                      <span className="cd-mobile-account-sub">
                        房间 {index + 1} · {phase}
                      </span>
                    </span>
                    <span className="cd-mobile-account-chevron" aria-hidden="true">
                      ›
                    </span>
                  </button>
                );
              })}
            </CardContent>
          </Card>
        </Stack>
      )}

      <ShareRoomDialog
        open={!!share}
        onClose={() => setShare(null)}
        roomId={share?.roomId}
        ownerUid={share?.ownerUid}
        roomName={share?.roomName}
      />
    </Stack>
  );
}
