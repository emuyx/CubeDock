import { shareableId } from './roomView.js';
import React, { useEffect, useRef, useState } from 'react';
import { isAppMode } from './appMode.js';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  IconButton,
  InputAdornment,
  List,
  ListItemButton,
  ListItemText,
  Menu,
  MenuItem,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Tooltip,
  useMediaQuery,
  useTheme,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import {
  Add,
  Check,
  ChevronRight,
  Close,
  ContentCopy,
  Dashboard,
  DeleteOutlined,
  Edit,
  Key,
  MoreVert,
  PeopleAlt,
  Search,
  Sort,
  Tune,
  UploadFile,
} from './ui/index.js';
import { api, assignProfile, removeAccount, setAccountKeepOnline } from './api.js';
import { copyText } from './util.js';
import { useConfirm, useToast } from './App.jsx';
import AccountAvatar from './AccountAvatar.jsx';
import PhaseDot from './StatusDot.jsx';
import AccountLogin from './AccountLogin.jsx';
import BulkImportDialog from './BulkImportDialog.jsx';
import NameAccountDialog from './NameAccountDialog.jsx';
import PlayersDialog from './PlayersDialog.jsx';

const FILTER_OPTIONS = [
  ['all', '全部'],
  ['online', '在线'],
  ['error', '异常'],
  ['stopped', '未运行'],
];
const SORT_OPTIONS = [
  ['room', '按房间'],
  ['name', '按游戏名'],
  ['expiry', '按到期时间'],
];

export default function AccountsPanel({ status, onChanged, onOpenDashboard, active = false }) {
  const appMode = isAppMode();
  const notify = useToast();
  const confirm = useConfirm();
  const theme = useTheme();
  const belowMd = useMediaQuery(theme.breakpoints.down('md'));
  const belowLg = useMediaQuery(theme.breakpoints.down('lg'));
  const mobile = appMode ? belowLg : belowMd;
  const phone = useMediaQuery(theme.breakpoints.down('sm'));
  const [addOpen, setAddOpen] = useState(false);
  const [bulkOpen, setBulkOpen] = useState(false);
  const [playersRoom, setPlayersRoom] = useState(null);
  const [menu, setMenu] = useState(null);
  const [nameIndex, setNameIndex] = useState(null);
  const [reloginIndex, setReloginIndex] = useState(null);
  const [reloginEmail, setReloginEmail] = useState('');
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState('all');
  const [sort, setSort] = useState('room');
  const [sortAnchor, setSortAnchor] = useState(null);
  const [profilePicker, setProfilePicker] = useState(null);
  const accounts = status.accounts || [];
  const rooms = status.rooms || [];
  const profiles = status.config?.profiles || [];
  const defaultProfileID = profiles[0]?.id || 'default';
  const running = !!status.running;
  const canAdd = !running;
  const profileIDOf = account => account.profile_id || defaultProfileID;
  const profileOf = account => profiles.find(profile => profile.id === profileIDOf(account)) || profiles[0];
  const isProxy = account => (rooms[account.index]?.connection_mode || account.connection_mode || 'proxy') === 'proxy';

  const authMethodOf = account => account.auth_method || account.platform || 'interop';
  const authLabelOf = account =>
    authMethodOf(account) === 'mobile_netease'
      ? '网易手游'
      : authMethodOf(account) === 'mobile_4399'
        ? '4399 手游'
        : '互通版会话';

  const phaseOf = account => rooms[account.index]?.phase || 'stopped';
  // A session counts as expired when a live health check proved it invalid, or
  // when the recorded expiry time has passed without a later successful check.
  const isSessionExpired = account => {
    if (account.session_error) return true;
    if (!account.expires_at) return false;
    const expires = new Date(account.expires_at);
    if (!(expires < new Date())) return false;
    if (account.session_checked_at && new Date(account.session_checked_at) >= expires) return false;
    return true;
  };
  const needsName = account => !account.name && (account.profile_error || '').includes('缺少游戏名');
  // Open the naming dialog automatically for a new account, but only once per
  // account and only when the accounts page is visible and no other dialog is
  // in the way. Manual editing and the "起名" button remain available.
  const promptedNames = useRef(new Set());
  useEffect(() => {
    if (!active || running || nameIndex !== null || addOpen || reloginIndex !== null || bulkOpen) {
      return;
    }
    const pending = accounts.find(account => needsName(account) && !promptedNames.current.has(account.index));
    if (pending) {
      promptedNames.current.add(pending.index);
      setNameIndex(pending.index);
    }
  }, [active, running, nameIndex, addOpen, reloginIndex, bulkOpen, accounts]);
  const hasError = account =>
    Boolean(account.profile_error || rooms[account.index]?.last_error || isSessionExpired(account));
  const needle = query.trim().toLowerCase();
  const visible = accounts
    .filter(account => {
      if (needle) {
        const haystack = [account.name, account.email, account.label, account.uid, rooms[account.index]?.room_id]
          .filter(Boolean)
          .join(' ')
          .toLowerCase();
        if (!haystack.includes(needle)) return false;
      }
      const phase = phaseOf(account);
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
    .sort((left, right) => {
      if (sort === 'name') {
        return (left.name || left.label || left.email || '').localeCompare(
          right.name || right.label || right.email || '',
          'zh-CN',
        );
      }
      if (sort === 'expiry') {
        const expiry = account =>
          account.expires_at ? new Date(account.expires_at).getTime() : Number.MAX_SAFE_INTEGER;
        return expiry(left) - expiry(right);
      }
      return left.index - right.index;
    });

  const assign = async (account, profileId) => {
    setBusy(true);
    try {
      await assignProfile(account.index, profileId, account);
      notify('配置方案已切换', 'success');
      onChanged?.();
    } catch (failure) {
      notify(failure.message || '切换配置方案失败', 'error');
    } finally {
      setBusy(false);
    }
  };

  const remove = async account => {
    if (running) {
      notify('请先停止房间，再移除账号', 'warning');
      return;
    }
    const confirmed = await confirm({
      title: '移除网易账号',
      message: `移除房间 ${account.index + 1} 的网易账号？该房间保存的登录凭证也会删除。`,
      confirmLabel: '移除账号',
      severity: 'error',
    });
    if (!confirmed) return;
    setBusy(true);
    try {
      await removeAccount(account.index, account);
      notify('账号已移除', 'success');
      onChanged?.();
    } catch (failure) {
      notify(failure.message || '移除账号失败', 'error');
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
    <Stack className="cd-reading-surface" spacing={2}>
      <Stack spacing={1.5}>
        <Stack
          direction={{ xs: 'column', md: 'row' }}
          justifyContent="space-between"
          alignItems={{ xs: 'stretch', md: 'center' }}
          spacing={1.5}
        >
          {!appMode && (
            <Box>
              <Typography variant="h6">网易账号与房间</Typography>
              <Typography variant="body2" color="text.secondary">
                一个账号对应一个房间；同一账号同时开两个房间会互相挤下线。
              </Typography>
            </Box>
          )}
          <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
            <Button variant="outlined" startIcon={<UploadFile />} disabled={!canAdd} onClick={() => setBulkOpen(true)}>
              批量导入
            </Button>
            <Tooltip title={running ? '请先停止房间' : ''}>
              <span>
                <Button variant="contained" startIcon={<Add />} disabled={!canAdd} onClick={() => setAddOpen(true)}>
                  添加网易账号
                </Button>
              </span>
            </Tooltip>
          </Stack>
        </Stack>
        <TextField
          size="small"
          placeholder="搜索游戏名 / 邮箱 / UID / 房间号"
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
        {mobile ? (
          <Box>
            <Stack
              direction="row"
              spacing={0.8}
              sx={{
                overflowX: 'auto',
                pb: 0.4,
                scrollbarWidth: 'none',
                '&::-webkit-scrollbar': { display: 'none' },
              }}
            >
              {FILTER_OPTIONS.map(([value, label]) => (
                <Chip
                  key={value}
                  size="small"
                  label={label}
                  clickable
                  color={filter === value ? 'primary' : 'default'}
                  variant={filter === value ? 'filled' : 'outlined'}
                  onClick={() => setFilter(value)}
                  sx={{ flexShrink: 0 }}
                />
              ))}
            </Stack>
            <Stack direction="row" alignItems="center" justifyContent="space-between" sx={{ mt: 0.4 }}>
              <Button size="small" startIcon={<Sort />} onClick={event => setSortAnchor(event.currentTarget)}>
                {SORT_OPTIONS.find(([value]) => value === sort)?.[1] || '排序'}
              </Button>
              <Typography variant="caption" color="text.secondary" sx={{ whiteSpace: 'nowrap' }}>
                显示 {visible.length} / {accounts.length}
              </Typography>
            </Stack>
          </Box>
        ) : (
          <Stack direction="row" spacing={0.8} alignItems="center" flexWrap="wrap" useFlexGap>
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
            <Button size="small" startIcon={<Sort />} onClick={event => setSortAnchor(event.currentTarget)}>
              {SORT_OPTIONS.find(([value]) => value === sort)?.[1] || '排序'}
            </Button>
            <Typography variant="caption" color="text.secondary" sx={{ whiteSpace: 'nowrap' }}>
              显示 {visible.length} / {accounts.length}
            </Typography>
          </Stack>
        )}
        <Menu anchorEl={sortAnchor} open={!!sortAnchor} onClose={() => setSortAnchor(null)}>
          {SORT_OPTIONS.map(([value, label]) => (
            <MenuItem
              key={value}
              selected={sort === value}
              onClick={() => {
                setSort(value);
                setSortAnchor(null);
              }}
            >
              {label}
            </MenuItem>
          ))}
        </Menu>
      </Stack>

      {running && <Alert severity="info">房间运行中，停止后才能添加或移除账号。</Alert>}

      {mobile ? (
        <Box
          sx={{
            display: 'grid',
            gap: 1.5,
            gridTemplateColumns: { xs: '1fr', sm: 'repeat(2, minmax(0, 1fr))' },
            alignItems: 'start',
          }}
        >
          {visible.length === 0 && (
            <Card variant="outlined" sx={{ borderRadius: '18px', gridColumn: '1 / -1' }}>
              <CardContent sx={{ py: 5, textAlign: 'center' }}>
                <Typography color="text.secondary">
                  {accounts.length ? '没有匹配的账号，请调整搜索或筛选条件。' : '还没有网易账号，请先登录一个账号。'}
                </Typography>
              </CardContent>
            </Card>
          )}
          {visible.map(account => {
            const room = rooms[account.index];
            const phase = room?.phase || 'stopped';
            const sessionExpired = isSessionExpired(account);
            const profile = profileOf(account);
            return (
              <Card key={account.index} variant="outlined" sx={{ borderRadius: '18px' }}>
                <CardContent sx={{ p: 1.7, '&:last-child': { pb: 1.7 } }}>
                  <Stack
                    direction="row"
                    spacing={1.2}
                    alignItems="center"
                    onClick={() => onOpenDashboard?.(account.index)}
                    sx={{ cursor: 'pointer' }}
                  >
                    <AccountAvatar account={account} size={42} />
                    <Box sx={{ flexGrow: 1, minWidth: 0 }}>
                      <Typography fontWeight={750} noWrap>
                        {account.name || account.email || account.label || '未命名'}
                      </Typography>
                      <Stack direction="row" spacing={0.7} alignItems="center" sx={{ mt: 0.2 }}>
                        <PhaseDot phase={phase} />
                        <Typography variant="caption" color="text.secondary" noWrap>
                          房间 {account.index + 1}
                        </Typography>
                      </Stack>
                    </Box>
                    <ChevronRight sx={{ color: 'text.disabled' }} />
                  </Stack>

                  <Stack direction="row" spacing={0.8} alignItems="center" flexWrap="wrap" useFlexGap sx={{ mt: 1.2 }}>
                    {shareableId(room) ? (
                      <Stack direction="row" spacing={0.2} alignItems="center">
                        <Typography variant="caption" fontFamily="ui-monospace, monospace">
                          {room.room_id}
                        </Typography>
                        <IconButton
                          size="small"
                          aria-label="复制房间号"
                          onClick={() => copyRoom(room.room_id)}
                          sx={{ p: 0.25 }}
                        >
                          <ContentCopy sx={{ fontSize: 14 }} />
                        </IconButton>
                      </Stack>
                    ) : (
                      <Typography variant="caption" color="text.secondary">
                        未开房
                      </Typography>
                    )}
                    <Typography variant="caption" color="text.secondary">
                      {isProxy(account) ? `${room?.players ?? 0} 人` : '人数不可见'}
                    </Typography>
                    <Chip size="small" variant="outlined" label={profile?.name || '默认配置'} />
                    {needsName(account) && <Chip size="small" color="warning" label="需要起名" />}
                    {sessionExpired && <Chip size="small" color="error" label="登录已过期" />}
                  </Stack>

                  <Typography variant="caption" color="text.secondary" display="block" noWrap sx={{ mt: 0.7 }}>
                    {profile?.connection_mode === 'transfer' ? '转服' : '代理'} · {authLabelOf(account)}
                  </Typography>

                  <Stack direction="row" spacing={0.8} alignItems="center" sx={{ mt: 1.4 }}>
                    <Button
                      size="small"
                      variant="contained"
                      startIcon={<Dashboard />}
                      onClick={() => onOpenDashboard?.(account.index)}
                      sx={{ flexGrow: 1 }}
                    >
                      打开仪表盘
                    </Button>
                    <Tooltip title="切换配置方案">
                      <span>
                        <IconButton
                          size="small"
                          aria-label="切换配置方案"
                          disabled={running || busy}
                          onClick={() => setProfilePicker(account.index)}
                        >
                          <Tune fontSize="small" />
                        </IconButton>
                      </span>
                    </Tooltip>
                    <Tooltip title="更多操作">
                      <span>
                        <IconButton
                          size="small"
                          aria-label="更多操作"
                          onClick={event => setMenu({ anchor: event.currentTarget, index: account.index })}
                        >
                          <MoreVert fontSize="small" />
                        </IconButton>
                      </span>
                    </Tooltip>
                  </Stack>
                </CardContent>
              </Card>
            );
          })}
        </Box>
      ) : (
        <TableContainer sx={{ border: 1, borderColor: 'divider', borderRadius: 2 }}>
          <Table size="small">
            <TableHead>
              <TableRow>
                <TableCell>房间</TableCell>
                <TableCell>配置方案</TableCell>
                <TableCell>网易账号</TableCell>
                <TableCell>游戏名</TableCell>
                <TableCell>状态</TableCell>
                <TableCell>房间号</TableCell>
                <TableCell align="right">玩家</TableCell>
                <TableCell align="right">操作</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {visible.length === 0 && (
                <TableRow>
                  <TableCell colSpan={8}>
                    <Box sx={{ py: 5, textAlign: 'center' }}>
                      <Typography color="text.secondary">
                        {accounts.length
                          ? '没有匹配的账号，请调整搜索或筛选条件。'
                          : '还没有网易账号，请先登录一个账号。'}
                      </Typography>
                    </Box>
                  </TableCell>
                </TableRow>
              )}
              {visible.map(account => {
                const room = rooms[account.index];
                const phase = room?.phase || 'stopped';
                const sessionExpired = isSessionExpired(account);
                return (
                  <TableRow key={account.index} hover>
                    <TableCell>
                      <Typography fontWeight={750}>房间 {account.index + 1}</Typography>
                    </TableCell>
                    <TableCell>
                      <TextField
                        select
                        size="small"
                        value={profileIDOf(account)}
                        onChange={event => assign(account, event.target.value)}
                        disabled={running || busy}
                        sx={{ minWidth: 130 }}
                      >
                        {profiles.map(profile => (
                          <MenuItem key={profile.id} value={profile.id}>
                            {profile.name}
                          </MenuItem>
                        ))}
                      </TextField>
                      <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.3 }}>
                        {profileOf(account)?.connection_mode === 'transfer' ? '转服' : '代理'}
                      </Typography>
                    </TableCell>
                    <TableCell>
                      {account.email ? (
                        <Typography variant="body2">{account.email}</Typography>
                      ) : (
                        <Typography variant="body2" color="text.secondary">
                          {account.label || '未命名'}
                        </Typography>
                      )}
                      <Stack direction="row" spacing={0.8} alignItems="center" sx={{ mt: 0.4 }}>
                        <Typography variant="caption" color="text.secondary">
                          {authLabelOf(account)}
                        </Typography>
                        {needsName(account) && (
                          <Typography variant="caption" color="warning.main">
                            需要起名
                          </Typography>
                        )}
                        {(account.expires_at || account.session_error) && (
                          <Typography variant="caption" color={sessionExpired ? 'error' : 'text.secondary'}>
                            {sessionExpired
                              ? account.session_error || '登录已过期，请更新登录'
                              : `${new Date(account.expires_at).toLocaleDateString('zh-CN')} 到期`}
                          </Typography>
                        )}
                      </Stack>
                    </TableCell>
                    <TableCell>
                      <Stack direction="row" spacing={0.9} alignItems="center">
                        <AccountAvatar account={account} size={26} />
                        <Box sx={{ minWidth: 0 }}>
                          {account.name ? (
                            <Tooltip
                              title={
                                account.profile_error
                                  ? `上次错误：${account.profile_error}`
                                  : account.uid
                                    ? `UID ${account.uid}`
                                    : ''
                              }
                            >
                              <Typography variant="body2" fontWeight={650} noWrap sx={{ maxWidth: 180 }}>
                                {account.name}
                              </Typography>
                            </Tooltip>
                          ) : (
                            <Tooltip title={account.profile_error || '尚未读取游戏名，可以用右侧「更新登录」重新登录'}>
                              <Typography
                                variant="body2"
                                color={account.profile_error ? 'error' : 'text.secondary'}
                                noWrap
                                sx={{ maxWidth: 180 }}
                              >
                                {account.profile_error ? '解析失败' : '未解析'}
                              </Typography>
                            </Tooltip>
                          )}
                        </Box>
                      </Stack>
                    </TableCell>
                    <TableCell>
                      <PhaseDot phase={phase} />
                    </TableCell>
                    <TableCell>
                      {shareableId(room) ? (
                        <Stack direction="row" spacing={0.5} alignItems="center">
                          <Typography variant="body2" fontFamily="ui-monospace, monospace">
                            {room.room_id}
                          </Typography>
                          <Tooltip title="复制房间号">
                            <IconButton size="small" onClick={() => copyRoom(room.room_id)}>
                              <ContentCopy fontSize="inherit" />
                            </IconButton>
                          </Tooltip>
                        </Stack>
                      ) : (
                        <Typography variant="body2" color="text.secondary">
                          —
                        </Typography>
                      )}
                    </TableCell>
                    <TableCell align="right">
                      {isProxy(account) ? (
                        <Typography variant="body2">{room?.players ?? 0}</Typography>
                      ) : (
                        <Tooltip title="转服模式下无法查看人数；玩家由目标服务器管理">
                          <Typography variant="body2" color="text.secondary">
                            —
                          </Typography>
                        </Tooltip>
                      )}
                    </TableCell>
                    <TableCell align="right">
                      <Tooltip title={running ? '请先停止房间' : account.name ? '修改游戏名' : '设置游戏名'}>
                        <span>
                          <IconButton
                            size="small"
                            color={needsName(account) ? 'warning' : 'default'}
                            aria-label={account.name ? '修改游戏名' : '设置游戏名'}
                            disabled={running || busy}
                            onClick={() => setNameIndex(account.index)}
                          >
                            <Edit fontSize="small" />
                          </IconButton>
                        </span>
                      </Tooltip>
                      <Tooltip title="打开该账号仪表盘">
                        <span>
                          <IconButton
                            size="small"
                            color="secondary"
                            aria-label="打开仪表盘"
                            onClick={() => onOpenDashboard?.(account.index)}
                          >
                            <Dashboard fontSize="small" />
                          </IconButton>
                        </span>
                      </Tooltip>
                      <Tooltip title={isProxy(account) ? '管理这个房间的玩家' : '转服模式下无法查看人数'}>
                        <span>
                          <IconButton
                            size="small"
                            color="info"
                            aria-label="管理玩家"
                            disabled={!isProxy(account)}
                            onClick={() => setPlayersRoom(account.index)}
                          >
                            <PeopleAlt fontSize="small" />
                          </IconButton>
                        </span>
                      </Tooltip>
                      <Tooltip
                        title={running ? '请先停止房间' : '更新登录凭据：旧凭据过期后，用邮箱密码或新的 sauth 重新登录'}
                      >
                        <span>
                          <IconButton
                            size="small"
                            color="primary"
                            aria-label="更新登录"
                            disabled={running || busy}
                            onClick={() => {
                              setReloginEmail(account.email || '');
                              setReloginIndex(account.index);
                            }}
                          >
                            <Key fontSize="small" />
                          </IconButton>
                        </span>
                      </Tooltip>
                      <Tooltip title={running ? '请先停止房间' : '移除账号'}>
                        <span>
                          <IconButton
                            size="small"
                            color="error"
                            aria-label="移除账号"
                            disabled={running || busy}
                            onClick={() => remove(account)}
                          >
                            <DeleteOutlined fontSize="small" />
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

      <Dialog open={profilePicker !== null} onClose={() => setProfilePicker(null)} fullWidth maxWidth="xs">
        <DialogTitle>切换配置方案</DialogTitle>
        <DialogContent>
          <List disablePadding>
            {profiles.map(profile => {
              const account = profilePicker !== null ? accounts[profilePicker] : null;
              const active = !!account && profileIDOf(account) === profile.id;
              return (
                <ListItemButton
                  key={profile.id}
                  selected={active}
                  disabled={busy || running}
                  onClick={() => {
                    if (!account) return;
                    setProfilePicker(null);
                    if (!active) assign(account, profile.id);
                  }}
                  sx={{ borderRadius: '14px', mb: 0.5, px: 1.2 }}
                >
                  <ListItemText
                    primary={profile.name}
                    secondary={`${profile.connection_mode === 'transfer' ? '转服' : '代理'} · ${profile.upstream || '未填写服务器'}`}
                    slotProps={{ primary: { fontWeight: 700 } }}
                  />
                  {active && <Check fontSize="small" color="primary" />}
                </ListItemButton>
              );
            })}
          </List>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setProfilePicker(null)}>取消</Button>
        </DialogActions>
      </Dialog>

      <Menu
        anchorEl={menu?.anchor || null}
        open={!!menu}
        onClose={() => setMenu(null)}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
      >
        <MenuItem
          disabled={!menu || !isProxy(accounts[menu.index])}
          onClick={() => {
            setPlayersRoom(menu.index);
            setMenu(null);
          }}
        >
          管理玩家
        </MenuItem>
        <MenuItem
          disabled={busy}
          onClick={async () => {
            const index = menu.index;
            const target = accounts[index];
            const enabled = !target?.keep_online;
            setMenu(null);
            setBusy(true);
            try {
              await setAccountKeepOnline(index, enabled, target);
              notify(enabled ? '已开启账号在线保活' : '已关闭账号在线保活', 'success');
              onChanged?.();
            } catch (failure) {
              notify(failure.message || '切换在线保活失败', 'error');
            } finally {
              setBusy(false);
            }
          }}
        >
          {menu && accounts[menu.index]?.keep_online ? '关闭在线保活' : '开启在线保活'}
        </MenuItem>
        <MenuItem
          disabled={running || busy}
          onClick={() => {
            setNameIndex(menu.index);
            setMenu(null);
          }}
        >
          {menu && accounts[menu.index]?.name ? '修改游戏名' : '设置游戏名'}
        </MenuItem>
        <MenuItem
          disabled={running || busy}
          onClick={() => {
            setReloginEmail(accounts[menu.index]?.email || '');
            setReloginIndex(menu.index);
            setMenu(null);
          }}
        >
          更新登录
        </MenuItem>
        <MenuItem
          divider
          disabled={running || busy}
          sx={{ color: 'error.main' }}
          onClick={() => {
            const index = menu.index;
            const target = accounts[index];
            setMenu(null);
            if (target) remove(target);
          }}
        >
          移除账号
        </MenuItem>
      </Menu>

      <BulkImportDialog
        open={bulkOpen}
        onClose={() => setBulkOpen(false)}
        onChanged={onChanged}
        running={running}
        profiles={profiles}
        defaultProfileId={defaultProfileID}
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
          onChanged?.();
        }}
      />

      <PlayersDialog
        open={playersRoom !== null}
        roomIndex={playersRoom}
        status={status}
        onClose={() => setPlayersRoom(null)}
      />

      <Dialog
        open={reloginIndex !== null}
        onClose={() => setReloginIndex(null)}
        fullWidth
        maxWidth="sm"
        scroll="paper"
        slotProps={{
          paper: {
            sx: phone
              ? {
                  position: 'fixed',
                  left: 0,
                  right: 0,
                  bottom: 0,
                  m: 0,
                  width: '100%',
                  maxHeight: '92dvh',
                  borderRadius: '28px 28px 0 0',
                  pb: 'var(--cd-inset-bottom)',
                }
              : { maxWidth: 560 },
          },
        }}
      >
        <DialogTitle
          sx={{
            display: 'flex',
            flexDirection: 'column',
            gap: 1,
            borderBottom: 1,
            borderColor: 'divider',
          }}
        >
          {phone && <Box sx={{ width: 32, height: 4, borderRadius: 2, bgcolor: 'divider', mx: 'auto' }} />}
          <Stack direction="row" alignItems="center" justifyContent="space-between" gap={1} sx={{ width: '100%' }}>
            <span>更新房间 {reloginIndex !== null ? reloginIndex + 1 : ''} 的登录</span>
            <IconButton aria-label="关闭" onClick={() => setReloginIndex(null)} size="small">
              <Close />
            </IconButton>
          </Stack>
        </DialogTitle>
        <DialogContent>
          {reloginIndex !== null && (
            <AccountLogin
              compact
              replaceIndex={reloginIndex}
              initialEmail={reloginEmail}
              profiles={profiles}
              defaultProfileId={defaultProfileID}
              initialProfileId={accounts[reloginIndex]?.profile_id || defaultProfileID}
              initialAuthMethod={accounts[reloginIndex]?.auth_method || accounts[reloginIndex]?.platform || 'interop'}
              onAdded={result => {
                if (result?.status === 'need_name' && Number.isInteger(result.index)) {
                  promptedNames.current.add(result.index);
                }
                setReloginIndex(null);
                onChanged?.();
              }}
            />
          )}
        </DialogContent>
      </Dialog>

      <Dialog
        open={addOpen}
        onClose={() => setAddOpen(false)}
        fullWidth
        maxWidth="sm"
        scroll="paper"
        slotProps={{
          paper: {
            sx: phone
              ? {
                  position: 'fixed',
                  left: 0,
                  right: 0,
                  bottom: 0,
                  m: 0,
                  width: '100%',
                  maxHeight: '92dvh',
                  borderRadius: '28px 28px 0 0',
                  pb: 'var(--cd-inset-bottom)',
                }
              : { maxWidth: 560 },
          },
        }}
      >
        <DialogTitle
          sx={{
            display: 'flex',
            flexDirection: 'column',
            gap: 1,
            borderBottom: 1,
            borderColor: 'divider',
          }}
        >
          {phone && <Box sx={{ width: 32, height: 4, borderRadius: 2, bgcolor: 'divider', mx: 'auto' }} />}
          <Stack direction="row" alignItems="center" justifyContent="space-between" gap={1} sx={{ width: '100%' }}>
            <span>登录网易账号</span>
            <IconButton aria-label="关闭" onClick={() => setAddOpen(false)} size="small">
              <Close />
            </IconButton>
          </Stack>
        </DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1 }}>
            <AccountLogin
              compact
              profiles={profiles}
              defaultProfileId={defaultProfileID}
              initialProfileId={defaultProfileID}
              onAdded={result => {
                if (result?.status === 'need_name' && Number.isInteger(result.index)) {
                  promptedNames.current.add(result.index);
                }
                setAddOpen(false);
                onChanged?.();
              }}
            />
          </Box>
        </DialogContent>
      </Dialog>
    </Stack>
  );
}
