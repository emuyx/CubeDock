const jsonHeaders = { 'Content-Type': 'application/json' };

function redirectToLogin() {
  if (window.location.pathname === '/login') return;
  // Preserve the explicit app-mode hint across the redirect.
  const suffix = new URLSearchParams(window.location.search).get('app') === '1' ? '?app=1' : '';
  window.location.replace(`/login${suffix}`);
}

export async function api(path, data, method = 'POST', options = {}) {
  const init = { method, credentials: 'same-origin', headers: {}, signal: options.signal };
  if (data !== undefined) {
    init.headers = jsonHeaders;
    init.body = JSON.stringify(data);
  }
  const response = await fetch(`/api/${path}`, init);
  if (response.status === 401) {
    redirectToLogin();
    throw new Error('登录已过期，请重新登录');
  }
  const text = await response.text();
  if (!response.ok) {
    throw new Error(text || `HTTP ${response.status}`);
  }
  if (!text) return {};
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

export const getStatus = () => api('status', undefined, 'GET');
export const getDiagnostics = profileId =>
  api(`diagnostics${profileId ? `?profile_id=${encodeURIComponent(profileId)}` : ''}`, undefined, 'GET');

export async function getDiagnosticsBundle() {
  const response = await fetch('/api/diagnostics/bundle', { credentials: 'same-origin' });
  if (response.status === 401) {
    redirectToLogin();
    throw new Error('登录已过期，请重新登录');
  }
  if (!response.ok) {
    throw new Error((await response.text()) || `HTTP ${response.status}`);
  }
  return response.blob();
}
export const getBackup = includePassword =>
  api(`backup?include_password=${includePassword ? 'true' : 'false'}`, undefined, 'GET');
export const restoreConfig = (config, revision) =>
  api('restore', revision === undefined ? { config } : { config, revision });

// Account actions carry the UID/email the card was rendered with, so the
// server can reject an action if the other UI removed or reordered accounts
// after this snapshot was taken.
const accountIdentity = account => ({
  uid: account?.uid || '',
  email: account?.email || '',
});

export const startRoom = (index, account) => api('room/start', { index, ...accountIdentity(account) });
export const stopRoom = (index, account) => api('room/stop', { index, ...accountIdentity(account) });
export const restartRoom = (index, account) => api('room/restart', { index, ...accountIdentity(account) });
export const updateRoomSettings = (index, settings, account) =>
  api('room/settings', { index, settings, ...accountIdentity(account) });
export const assignProfile = (index, profileId, account) =>
  api('account/assign-profile', { index, profile_id: profileId, ...accountIdentity(account) });
export const setAccountKeepOnline = (index, enabled, account) =>
  api('account/keep-online', { index, enabled, ...accountIdentity(account) });
export const getAccountComponents = index =>
  api(`account/components/owned?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const getComponentDetails = (index, ids) =>
  api(
    `components/detail?index=${encodeURIComponent(index)}&ids=${encodeURIComponent(ids.join(','))}`,
    undefined,
    'GET',
  );
export const searchComponents = (
  index,
  { keyword = '', firstType = 0, secondType = 0, offset = 0, length = 20 } = {},
) => {
  const query = new URLSearchParams({
    index: String(index),
    offset: String(offset),
    length: String(length),
  });
  if (keyword) query.set('keyword', keyword);
  if (firstType) query.set('first_type', String(firstType));
  if (secondType) query.set('second_type', String(secondType));
  return api(`components/search?${query.toString()}`, undefined, 'GET');
};
export const searchDevelopers = (index, { keyword = '', offset = 0, length = 30 } = {}) => {
  const query = new URLSearchParams({ index: String(index), offset: String(offset), length: String(length) });
  if (keyword) query.set('keyword', keyword);
  return api(`components/developers?${query.toString()}`, undefined, 'GET');
};
export const getDeveloperComponents = (
  index,
  { developerId, firstType = 0, secondType = 0, offset = 0, length = 20 } = {},
) => {
  const query = new URLSearchParams({
    index: String(index),
    developer_id: String(developerId),
    offset: String(offset),
    length: String(length),
  });
  if (firstType) query.set('first_type', String(firstType));
  if (secondType) query.set('second_type', String(secondType));
  return api(`components/developer-items?${query.toString()}`, undefined, 'GET');
};
export const claimComponent = (index, itemId, account) =>
  api('account/components/claim', { index, item_id: itemId, ...accountIdentity(account) });
export const setAutoFriendMembers = (index, enabled, account) =>
  api('room/auto-friend', { index, enabled, ...accountIdentity(account) });
export const refreshProfile = (index, account) => api('account/profile', { index, ...accountIdentity(account) });
export const removeAccount = (index, account) => api('account/remove', { index, ...accountIdentity(account) });
export const getSavedPassword = index => api(`account/password?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const saveAccountPassword = (index, password) => api('account/password', { index, password });

export const getPacks = profileId =>
  api(`packs${profileId ? `?profile_id=${encodeURIComponent(profileId)}` : ''}`, undefined, 'GET');
export const checkPacks = profileId =>
  api(`packs/check${profileId ? `?profile_id=${encodeURIComponent(profileId)}` : ''}`, undefined, 'GET');
export const refreshPacks = profileId => api('packs/refresh', { profile_id: profileId });

export const roomKickPlayer = target => api('player/room-kick', { target });
export const addFriendFromRoom = (index, target, account) =>
  api('player/add-friend', { index, target, ...accountIdentity(account) });
export const addFriendToRoomMember = (index, roomPlayerID, account) =>
  api('room/member/add-friend', { index, room_player_id: roomPlayerID, ...accountIdentity(account) });
export const getRoomMembers = index => api(`room/members?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const kickRoomMember = (index, playerId) => api('room/kick-member', { index, player_id: playerId });
export const getFriendRequests = index => api(`friends?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const acceptFriendRequest = (index, uid) => api('friend/accept', { index, uid });
export const getFriendList = index => api(`friends/list?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const inviteRoomFriends = (index, uids, account) =>
  api('room/invite', { index, uids, ...accountIdentity(account) });

export const getSocialProfile = index => api(`social/profile?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const getSocialFriends = index => api(`social/friends?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const searchSocialFriends = (index, q, roleID = '') =>
  api(
    `social/friend/search?index=${encodeURIComponent(index)}&q=${encodeURIComponent(q)}&role_id=${encodeURIComponent(roleID)}`,
    undefined,
    'GET',
  );
export const addSocialFriend = (index, friendUID, comment, account) =>
  api('social/friend/add', { index, friend_uid: String(friendUID), comment, ...accountIdentity(account) });
export const deleteSocialFriend = (index, friendUID, account) =>
  api('social/friend/delete', { index, friend_uid: String(friendUID), ...accountIdentity(account) });
export const markSocialFriend = (index, friendUID, mark, account) =>
  api('social/friend/mark', { index, friend_uid: String(friendUID), mark, ...accountIdentity(account) });
export const getSocialGroups = index => api(`social/groups?index=${encodeURIComponent(index)}`, undefined, 'GET');
export const addSocialGroup = (index, name, account) =>
  api('social/group/add', { index, name, ...accountIdentity(account) });
export const editSocialGroup = (index, groupID, name, addUIDs, removeUIDs, account) =>
  api('social/group/edit', {
    index,
    group_id: groupID,
    name,
    add_uids: addUIDs.map(String),
    remove_uids: removeUIDs.map(String),
    ...accountIdentity(account),
  });
export const deleteSocialGroup = (index, groupID, account) =>
  api('social/group/delete', { index, group_id: groupID, ...accountIdentity(account) });
export const setSocialSignature = (index, signature, account) =>
  api('social/profile/signature', { index, signature, ...accountIdentity(account) });
export const setSocialAvatar = (index, headImage, account) =>
  api('social/profile/avatar', { index, head_image: headImage, ...accountIdentity(account) });
export const setSocialHeadFrame = (index, frameID, account) =>
  api('social/profile/head-frame', { index, frame_id: frameID, ...accountIdentity(account) });
export const setSocialVisible = (index, dataType, visible, account) =>
  api('social/profile/visible', { index, data_type: dataType, visible, ...accountIdentity(account) });

export const runConsole = command => api('console', { command });

export async function login(username, password) {
  const response = await fetch('/api/login', {
    method: 'POST',
    credentials: 'same-origin',
    headers: jsonHeaders,
    body: JSON.stringify({ username, password }),
  });
  if (!response.ok) {
    throw new Error((await response.text()) || '登录失败');
  }
  return response.json();
}

export async function logout() {
  try {
    await api('logout', {});
  } catch {
    // The session is gone either way.
  }
}

export async function getSetupStatus() {
  const response = await fetch('/api/setup/status', { credentials: 'same-origin', cache: 'no-store' });
  if (!response.ok) throw new Error((await response.text()) || '读取初始化状态失败');
  return response.json();
}

export async function completeSetup(username, password, confirm) {
  const response = await fetch('/api/setup', {
    method: 'POST',
    credentials: 'same-origin',
    headers: jsonHeaders,
    body: JSON.stringify({ username, password, confirm }),
  });
  if (!response.ok) throw new Error((await response.text()) || '创建管理员账户失败');
  return response.json();
}
