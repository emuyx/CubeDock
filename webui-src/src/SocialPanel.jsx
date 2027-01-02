import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Autocomplete,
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
  Divider,
  FormControlLabel,
  IconButton,
  MenuItem,
  Select,
  Switch,
  Tab,
  TabPanel,
  Tabs,
  TextField,
  Tooltip,
} from './ui/index.js';
import { Delete, Edit, GroupAdd, PersonAdd, Refresh, Save, Search } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { useConfirm, useToast } from './App.jsx';
import { jsonEqual, useServerStatus } from './serverStore.js';
import {
  addSocialFriend,
  addSocialGroup,
  deleteSocialFriend,
  deleteSocialGroup,
  editSocialGroup,
  getSocialFriends,
  getSocialGroups,
  getSocialProfile,
  markSocialFriend,
  searchSocialFriends,
  setSocialAvatar,
  setSocialHeadFrame,
  setSocialSignature,
  setSocialVisible,
} from './api.js';

function accountLabel(account, index) {
  return account?.name || account?.label || account?.email || `账号 ${index + 1}`;
}

function friendName(friend) {
  return friend?.mark || friend?.name || `UID ${friend?.uid || '—'}`;
}

const EMPTY_ACCOUNTS = [];

export default function SocialPanel({ active, fixedAccountIndex = null }) {
  const notify = useToast();
  const confirm = useConfirm();
  const accounts = useServerStatus(status => status?.accounts || EMPTY_ACCOUNTS, jsonEqual);
  const [accountIndex, setAccountIndex] = useState(fixedAccountIndex ?? 0);
  const [tab, setTab] = useState(0);
  const [friends, setFriends] = useState([]);
  const [groups, setGroups] = useState([]);
  const [profileInfo, setProfileInfo] = useState(null);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const [searchText, setSearchText] = useState('');
  const [searchRole, setSearchRole] = useState('');
  const [searchResults, setSearchResults] = useState([]);
  const [searching, setSearching] = useState(false);
  const [markTarget, setMarkTarget] = useState(null);
  const [markValue, setMarkValue] = useState('');
  const [groupDialog, setGroupDialog] = useState(null);
  const [signature, setSignature] = useState('');
  const [avatar, setAvatar] = useState('');
  const [frameID, setFrameID] = useState('');
  const [visible, setVisible] = useState(true);

  const account = accounts[accountIndex] || null;

  useEffect(() => {
    if (fixedAccountIndex !== null && fixedAccountIndex !== undefined) {
      setAccountIndex(fixedAccountIndex);
      return;
    }
    if (accountIndex >= accounts.length) {
      setAccountIndex(0);
    }
  }, [accountIndex, accounts.length, fixedAccountIndex]);

  const loadSeqRef = useRef(0);

  const load = useCallback(async () => {
    if (!active || !account) return;
    const seq = ++loadSeqRef.current;
    setLoading(true);
    try {
      const [friendResult, groupResult, profileResult] = await Promise.allSettled([
        getSocialFriends(accountIndex),
        getSocialGroups(accountIndex),
        getSocialProfile(accountIndex),
      ]);
      // Ignore a slow response that belongs to a previous account/load.
      if (loadSeqRef.current !== seq) return;
      const failures = [];
      if (friendResult.status === 'fulfilled') {
        setFriends(friendResult.value.friends || []);
      } else {
        failures.push(friendResult.reason?.message || '读取好友失败');
      }
      if (groupResult.status === 'fulfilled') {
        setGroups(groupResult.value.groups || []);
      } else {
        failures.push(groupResult.reason?.message || '读取分组失败');
      }
      if (profileResult.status === 'fulfilled') {
        const info = profileResult.value.profile || {};
        setProfileInfo(info);
        setSignature(info.signature || '');
        setAvatar(info.head_image || info.avatar_url || '');
        setFrameID(info.frame_id || '');
        setVisible(info.data_visible?.['10'] ?? true);
      } else {
        failures.push(profileResult.reason?.message || '读取资料失败');
      }
      setError(failures.length ? failures[0] : '');
    } catch (failure) {
      if (loadSeqRef.current === seq) setError(failure.message || '读取社交信息失败');
    } finally {
      if (loadSeqRef.current === seq) setLoading(false);
    }
    // Depend on the stable identity, not the account object that the console
    // recreates on every status poll.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [active, accountIndex, account?.email, account?.uid]);

  useEffect(() => {
    load();
  }, [load]);

  const groupNames = useMemo(() => {
    const map = new Map();
    for (const group of groups) map.set(group.id, group.name);
    return map;
  }, [groups]);

  const run = async (key, action, success) => {
    setBusy(key);
    setError('');
    try {
      await action();
      if (success) notify(success, 'success');
      await load();
    } catch (failure) {
      notify(failure.message || '操作失败', 'error');
    } finally {
      setBusy('');
    }
  };

  const search = async () => {
    if (!account) return;
    const text = searchText.trim();
    const role = searchRole.trim();
    if (!text && !role) {
      notify('请输入玩家名称、邮箱或角色 ID', 'warning');
      return;
    }
    setSearching(true);
    setError('');
    try {
      const result = await searchSocialFriends(accountIndex, text, role);
      setSearchResults(result.friends || []);
    } catch (failure) {
      setError(failure.message || '搜索玩家失败');
    } finally {
      setSearching(false);
    }
  };

  const addFriend = async friend => {
    await run(
      `add-${friend.uid}`,
      () => addSocialFriend(accountIndex, friend.uid, 'CubeDock', account),
      `已向 ${friendName(friend)} 发送好友申请`,
    );
  };

  const removeFriend = async friend => {
    const ok = await confirm({
      title: '删除好友',
      message: `确定删除好友 ${friendName(friend)} 吗？删除后聊天记录和亲密关系会一并解除。`,
      confirmLabel: '删除好友',
      severity: 'warning',
    });
    if (!ok) return;
    await run(`del-${friend.uid}`, () => deleteSocialFriend(accountIndex, friend.uid, account), '好友已删除');
  };

  const saveMark = async () => {
    if (!markTarget) return;
    const target = markTarget;
    setMarkTarget(null);
    await run(`mark-${target.uid}`, () => markSocialFriend(accountIndex, target.uid, markValue, account), '备注已更新');
  };

  const saveGroup = async () => {
    if (!groupDialog || !account) return;
    const dialog = groupDialog;
    setGroupDialog(null);
    if (dialog.mode === 'add') {
      await run('group-add', () => addSocialGroup(accountIndex, dialog.name, account), '分组已创建');
      return;
    }
    const addUIDs = dialog.add.map(item => item.uid);
    const removeUIDs = dialog.remove.map(item => item.uid);
    await run(
      `group-${dialog.group.id}`,
      () => editSocialGroup(accountIndex, dialog.group.id, dialog.name, addUIDs, removeUIDs, account),
      '分组已更新',
    );
  };

  const removeGroup = async group => {
    const ok = await confirm({
      title: '删除分组',
      message: `确定删除分组「${group.name || group.id}」吗？好友本身不会被删除。`,
      confirmLabel: '删除分组',
      severity: 'warning',
    });
    if (!ok) return;
    await run(`group-del-${group.id}`, () => deleteSocialGroup(accountIndex, group.id, account), '分组已删除');
  };

  const saveSignature = async () => {
    await run('signature', () => setSocialSignature(accountIndex, signature, account), '签名已更新');
  };
  const saveAvatar = async () => {
    await run('avatar', () => setSocialAvatar(accountIndex, avatar, account), '头像已更新');
  };
  const saveFrame = async () => {
    await run('frame', () => setSocialHeadFrame(accountIndex, frameID, account), '头像框已更新');
  };
  const saveVisible = async next => {
    setVisible(next);
    await run('visible', () => setSocialVisible(accountIndex, 10, next, account), '资料可见性已更新');
  };

  if (accounts.length === 0) {
    return (
      <Card>
        <CardContent>
          <Typography variant="h6">账号社交</Typography>
          <Alert severity="info" sx={{ mt: 1.5 }}>
            还没有网易账号。先在「账号与房间」里添加账号，就能管理好友、分组和资料。
          </Alert>
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardContent>
        <Stack
          direction={{ xs: 'column', sm: 'row' }}
          spacing={1.2}
          alignItems={{ xs: 'stretch', sm: 'center' }}
          justifyContent="space-between"
        >
          <Box>
            {fixedAccountIndex === null || fixedAccountIndex === undefined ? (
              <Typography variant="h6">账号社交</Typography>
            ) : null}
            <Typography variant="caption" color="text.secondary">
              好友、在线状态、分组与资料；写操作会立即提交到网易。
            </Typography>
          </Box>
          <Stack direction="row" spacing={1} alignItems="center">
            {fixedAccountIndex === null || fixedAccountIndex === undefined ? (
              <Select size="small" value={accountIndex} onChange={event => setAccountIndex(Number(event.target.value))}>
                {accounts.map((item, index) => (
                  <MenuItem key={item.email || index} value={index}>
                    {accountLabel(item, index)}
                  </MenuItem>
                ))}
              </Select>
            ) : (
              <Typography variant="body2" color="text.secondary">
                {accountLabel(account, accountIndex)}
              </Typography>
            )}
            {profileInfo?.level ? <Chip size="small" label={`Lv.${profileInfo.level}`} /> : null}
            <Tooltip title="刷新">
              <span>
                <IconButton onClick={load} disabled={loading} aria-label="刷新社交信息">
                  {loading ? <CircularProgress size={18} /> : <Refresh />}
                </IconButton>
              </span>
            </Tooltip>
          </Stack>
        </Stack>

        <Tabs id="social-tabs" value={tab} onChange={(_, value) => setTab(value)} sx={{ mt: 1.2 }}>
          <Tab label={`好友（${friends.length}）`} />
          <Tab label={`分组（${groups.length}）`} />
          <Tab label="资料" />
        </Tabs>

        {error && (
          <Alert severity="error" sx={{ mt: 1.5 }}>
            {error}
          </Alert>
        )}

        {tab === 0 && (
          <TabPanel owner="social-tabs" index={0}>
            <Stack spacing={1.6} sx={{ mt: 1.5 }}>
              <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1}>
                <TextField
                  size="small"
                  label="玩家名称或邮箱"
                  value={searchText}
                  onChange={event => setSearchText(event.target.value)}
                  fullWidth
                />
                <TextField
                  size="small"
                  label="角色 ID（可选）"
                  value={searchRole}
                  onChange={event => setSearchRole(event.target.value)}
                  sx={{ minWidth: { sm: 180 } }}
                />
                <Button variant="outlined" startIcon={<Search />} onClick={search} disabled={searching}>
                  {searching ? '搜索中…' : '搜索'}
                </Button>
              </Stack>
              {searchResults.length > 0 && (
                <Box>
                  <Typography variant="subtitle2" fontWeight={800} sx={{ mb: 0.8 }}>
                    搜索结果
                  </Typography>
                  <Stack spacing={0.8}>
                    {searchResults.map(friend => (
                      <Stack
                        key={friend.uid}
                        direction="row"
                        spacing={1}
                        alignItems="center"
                        justifyContent="space-between"
                        sx={{ p: 1, border: 1, borderColor: 'divider', borderRadius: 2 }}
                      >
                        <Stack direction="row" spacing={1} alignItems="center" sx={{ minWidth: 0 }}>
                          <Avatar src={friend.avatar_url || undefined} sx={{ width: 32, height: 32 }}>
                            {(friend.name || '?').slice(0, 1)}
                          </Avatar>
                          <Box sx={{ minWidth: 0 }}>
                            <Typography fontWeight={700} noWrap>
                              {friend.name || `UID ${friend.uid}`}
                            </Typography>
                            <Typography variant="caption" color="text.secondary">
                              UID {friend.uid}
                            </Typography>
                          </Box>
                        </Stack>
                        <Button
                          size="small"
                          startIcon={<PersonAdd />}
                          disabled={busy === `add-${friend.uid}`}
                          onClick={() => addFriend(friend)}
                        >
                          加好友
                        </Button>
                      </Stack>
                    ))}
                  </Stack>
                </Box>
              )}

              {loading && friends.length === 0 ? (
                <Box sx={{ py: 4, display: 'grid', placeItems: 'center' }}>
                  <CircularProgress />
                </Box>
              ) : friends.length === 0 ? (
                <Typography color="text.secondary" sx={{ py: 3, textAlign: 'center' }}>
                  还没有好友。
                </Typography>
              ) : (
                <Stack spacing={0.8}>
                  {friends.map(friend => (
                    <Stack
                      key={friend.uid}
                      direction={{ xs: 'column', sm: 'row' }}
                      spacing={1}
                      alignItems={{ xs: 'stretch', sm: 'center' }}
                      justifyContent="space-between"
                      sx={{ p: 1.1, border: 1, borderColor: 'divider', borderRadius: 2 }}
                    >
                      <Stack direction="row" spacing={1} alignItems="center" sx={{ minWidth: 0 }}>
                        <Avatar src={friend.avatar_url || undefined} sx={{ width: 36, height: 36 }}>
                          {(friend.name || '?').slice(0, 1)}
                        </Avatar>
                        <Box sx={{ minWidth: 0 }}>
                          <Stack direction="row" spacing={0.7} alignItems="center">
                            <Typography fontWeight={750} noWrap>
                              {friend.name || friend.mark || `UID ${friend.uid}`}
                            </Typography>
                            {friend.mark && friend.name && <Chip size="small" variant="outlined" label={friend.mark} />}
                            <Chip
                              size="small"
                              color={friend.online ? 'success' : 'default'}
                              label={friend.online ? '在线' : '离线'}
                            />
                          </Stack>
                          <Typography variant="caption" color="text.secondary" display="block" noWrap>
                            UID {friend.uid}
                            {friend.group_id
                              ? ` · ${groupNames.get(friend.group_id) || `分组 ${friend.group_id}`}`
                              : ''}
                          </Typography>
                        </Box>
                      </Stack>
                      <Stack direction="row" spacing={0.5} justifyContent="flex-end">
                        <Tooltip title="修改备注">
                          <span>
                            <IconButton
                              size="small"
                              onClick={() => {
                                setMarkTarget(friend);
                                setMarkValue(friend.mark || '');
                              }}
                            >
                              <Edit fontSize="small" />
                            </IconButton>
                          </span>
                        </Tooltip>
                        <Tooltip title="删除好友">
                          <span>
                            <IconButton
                              size="small"
                              color="error"
                              disabled={busy === `del-${friend.uid}`}
                              onClick={() => removeFriend(friend)}
                            >
                              <Delete fontSize="small" />
                            </IconButton>
                          </span>
                        </Tooltip>
                      </Stack>
                    </Stack>
                  ))}
                </Stack>
              )}
            </Stack>
          </TabPanel>
        )}

        {tab === 1 && (
          <TabPanel owner="social-tabs" index={1}>
            <Stack spacing={1.4} sx={{ mt: 1.5 }}>
              <Stack direction="row" justifyContent="flex-end">
                <Button
                  startIcon={<GroupAdd />}
                  variant="outlined"
                  onClick={() => setGroupDialog({ mode: 'add', name: '' })}
                >
                  新建分组
                </Button>
              </Stack>
              {groups.length === 0 ? (
                <Typography color="text.secondary" sx={{ py: 3, textAlign: 'center' }}>
                  还没有好友分组。
                </Typography>
              ) : (
                groups.map(group => {
                  const members = friends.filter(friend => friend.group_id === group.id);
                  return (
                    <Stack
                      key={group.id}
                      direction={{ xs: 'column', sm: 'row' }}
                      spacing={1}
                      alignItems={{ xs: 'stretch', sm: 'center' }}
                      justifyContent="space-between"
                      sx={{ p: 1.1, border: 1, borderColor: 'divider', borderRadius: 2 }}
                    >
                      <Box sx={{ minWidth: 0 }}>
                        <Typography fontWeight={750}>{group.name || `分组 ${group.id}`}</Typography>
                        <Typography variant="caption" color="text.secondary">
                          {members.length} 位好友
                          {members.length ? `：${members.map(friendName).slice(0, 4).join('、')}` : ''}
                        </Typography>
                      </Box>
                      <Stack direction="row" spacing={0.5} justifyContent="flex-end">
                        <Tooltip title="编辑分组">
                          <IconButton
                            size="small"
                            onClick={() =>
                              setGroupDialog({
                                mode: 'edit',
                                group,
                                name: group.name || '',
                                add: [],
                                remove: [],
                              })
                            }
                          >
                            <Edit fontSize="small" />
                          </IconButton>
                        </Tooltip>
                        <Tooltip title="删除分组">
                          <IconButton
                            size="small"
                            color="error"
                            disabled={busy === `group-del-${group.id}`}
                            onClick={() => removeGroup(group)}
                          >
                            <Delete fontSize="small" />
                          </IconButton>
                        </Tooltip>
                      </Stack>
                    </Stack>
                  );
                })
              )}
            </Stack>
          </TabPanel>
        )}

        {tab === 2 && (
          <TabPanel owner="social-tabs" index={2}>
            <Stack spacing={1.8} sx={{ mt: 1.5, maxWidth: 620 }}>
              <Alert severity="info" variant="outlined">
                资料修改会立即提交；写入接口来自客户端解包，尚未做完整真机矩阵验证。 头像可直接填写官方 head_image ID
                或图片地址，上传流程暂未接入。
              </Alert>
              <TextField
                label="个人签名"
                value={signature}
                onChange={event => setSignature(event.target.value)}
                fullWidth
                multiline
                minRows={2}
              />
              <Button
                variant="contained"
                startIcon={<Save />}
                sx={{ alignSelf: 'flex-start' }}
                disabled={busy === 'signature'}
                onClick={saveSignature}
              >
                保存签名
              </Button>
              <Divider />
              <TextField
                label="头像 head_image ID / 图片地址"
                value={avatar}
                onChange={event => setAvatar(event.target.value)}
                fullWidth
              />
              <Button
                variant="outlined"
                startIcon={<Save />}
                sx={{ alignSelf: 'flex-start' }}
                disabled={busy === 'avatar' || !avatar.trim()}
                onClick={saveAvatar}
              >
                保存头像
              </Button>
              <Divider />
              <TextField
                label="头像框 ID"
                value={frameID}
                onChange={event => setFrameID(event.target.value)}
                fullWidth
                helperText="留空不会修改；具体 ID 以后续头像框列表接口为准。"
              />
              <Button
                variant="outlined"
                startIcon={<Save />}
                sx={{ alignSelf: 'flex-start' }}
                disabled={busy === 'frame' || !frameID.trim()}
                onClick={saveFrame}
              >
                保存头像框
              </Button>
              <Divider />
              <FormControlLabel
                control={
                  <Switch
                    checked={visible}
                    onChange={event => saveVisible(event.target.checked)}
                    disabled={busy === 'visible'}
                  />
                }
                label="公开我的模组详情"
              />
            </Stack>
          </TabPanel>
        )}
      </CardContent>

      <Dialog open={!!markTarget} onClose={() => setMarkTarget(null)} fullWidth maxWidth="xs">
        <DialogTitle>修改好友备注</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            margin="dense"
            label="备注"
            value={markValue}
            onChange={event => setMarkValue(event.target.value)}
            fullWidth
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setMarkTarget(null)}>取消</Button>
          <Button variant="contained" onClick={saveMark} disabled={busy.startsWith('mark-')}>
            保存
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={!!groupDialog} onClose={() => setGroupDialog(null)} fullWidth maxWidth="sm">
        <DialogTitle>{groupDialog?.mode === 'add' ? '新建好友分组' : '编辑好友分组'}</DialogTitle>
        <DialogContent>
          <Stack spacing={1.6} sx={{ mt: 1 }}>
            <TextField
              autoFocus
              label="分组名称"
              value={groupDialog?.name || ''}
              onChange={event =>
                setGroupDialog(current => (current ? { ...current, name: event.target.value } : current))
              }
              fullWidth
            />
            {groupDialog?.mode === 'edit' && (
              <>
                <Autocomplete
                  multiple
                  options={friends.filter(friend => friend.group_id !== groupDialog.group.id)}
                  getOptionLabel={friend => friendName(friend)}
                  value={groupDialog.add || []}
                  onChange={(_, value) => setGroupDialog(current => (current ? { ...current, add: value } : current))}
                  renderInput={params => <TextField {...params} label="移入该分组" />}
                />
                <Autocomplete
                  multiple
                  options={friends.filter(friend => friend.group_id === groupDialog.group.id)}
                  getOptionLabel={friend => friendName(friend)}
                  value={groupDialog.remove || []}
                  onChange={(_, value) =>
                    setGroupDialog(current => (current ? { ...current, remove: value } : current))
                  }
                  renderInput={params => <TextField {...params} label="移出该分组" />}
                />
              </>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setGroupDialog(null)}>取消</Button>
          <Button variant="contained" onClick={saveGroup} disabled={busy.startsWith('group-')}>
            保存
          </Button>
        </DialogActions>
      </Dialog>
    </Card>
  );
}
