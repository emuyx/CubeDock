const jsonHeaders = { 'Content-Type': 'application/json' };

// Client-side request budgets (ms). Slow server endpoints get a budget aligned
// with their handler deadlines; everything else uses DEFAULT_TIMEOUT.
const DEFAULT_TIMEOUT = 60000;
const LOGIN_TIMEOUT = 30000;
const PATH_TIMEOUTS = {
  status: 10000,
  'session/import': 200000,
  'session/interop-login': 200000,
  'session/mobile-login': 200000,
  'session/4399-login': 200000,
  'account/profile': 150000,
  'account/set-name': 150000,
  'packs/refresh': 150000,
  diagnostics: 20000,
  'diagnostics/bundle': 30000,
  start: 300000,
  stop: 300000,
  'room/start': 300000,
  'room/stop': 300000,
  'room/restart': 300000,
};

function timeoutError() {
  const error = new Error('请求超时，请稍后重试');
  error.name = 'TimeoutError';
  return error;
}

function abortError() {
  const error = new Error('请求已取消');
  error.name = 'AbortError';
  return error;
}

// fetchWithTimeout rejects with TimeoutError / AbortError itself instead of
// relying on fetch honouring the signal: the demo API replaces window.fetch
// and ignores AbortSignal, and callers rely on the error name to tell a user
// cancellation ("AbortError") apart from a timeout.
function fetchWithTimeout(url, init, timeout, externalSignal) {
  const controller = new AbortController();
  const race = [fetch(url, { ...init, signal: controller.signal })];
  let timer = null;
  let abortListener = null;
  if (timeout > 0) {
    race.push(
      new Promise((_, reject) => {
        timer = setTimeout(() => {
          reject(timeoutError());
          controller.abort();
        }, timeout);
      }),
    );
  }
  if (externalSignal) {
    race.push(
      new Promise((_, reject) => {
        abortListener = () => {
          reject(abortError());
          controller.abort();
        };
        if (externalSignal.aborted) abortListener();
        else externalSignal.addEventListener('abort', abortListener, { once: true });
      }),
    );
  }
  return Promise.race(race).finally(() => {
    if (timer) clearTimeout(timer);
    if (abortListener) externalSignal.removeEventListener('abort', abortListener);
  });
}

function redirectToLogin() {
  if (window.location.pathname === '/login') return;
  // Preserve the explicit app-mode hint across the redirect.
  const suffix = new URLSearchParams(window.location.search).get('app') === '1' ? '?app=1' : '';
  window.location.replace(`/login${suffix}`);
}

// responseError builds an Error carrying the HTTP status and the structured
// error code (X-Error-Code header, e.g. "unauthorized" or "captcha") so callers
// never have to match localized message text.
function responseError(response, message) {
  const error = new Error(message || `HTTP ${response.status}`);
  error.status = response.status;
  error.code = response.headers?.get?.('X-Error-Code') || (response.status === 401 ? 'unauthorized' : '');
  return error;
}

export async function api(path, data, method = 'POST', options = {}) {
  const init = { method, credentials: 'same-origin', headers: {} };
  if (data !== undefined) {
    init.headers = jsonHeaders;
    init.body = JSON.stringify(data);
  }
  const pathKey = String(path).split('?')[0];
  const timeout = options.timeout ?? PATH_TIMEOUTS[pathKey] ?? DEFAULT_TIMEOUT;
  const response = await fetchWithTimeout(`/api/${path}`, init, timeout, options.signal);
  if (response.status === 401) {
    redirectToLogin();
    throw responseError(response, '登录已过期，请重新登录');
  }
  const text = await response.text();
  if (!response.ok) {
    throw responseError(response, text);
  }
  if (!text) return {};
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

// getStatus polls the status snapshot. With eventsSince (the last event seq
// the store received) the server returns only newer events plus events_since.
export const getStatus = eventsSince =>
  api(eventsSince === undefined ? 'status' : `status?events_since=${eventsSince}`, undefined, 'GET');
export const getConfigSchema = () => api('config/schema', undefined, 'GET');
export const getDiagnostics = profileId =>
  api(`diagnostics${profileId ? `?profile_id=${encodeURIComponent(profileId)}` : ''}`, undefined, 'GET');

export async function getDiagnosticsBundle() {
  const response = await fetchWithTimeout(
    '/api/diagnostics/bundle',
    { credentials: 'same-origin' },
    PATH_TIMEOUTS['diagnostics/bundle'],
  );
  if (response.status === 401) {
    redirectToLogin();
    throw responseError(response, '登录已过期，请重新登录');
  }
  if (!response.ok) {
    throw responseError(response, await response.text());
  }
  return response.blob();
}
export const getBackup = (includePassword, includePii = false) =>
  api(
    `backup?include_password=${includePassword ? 'true' : 'false'}&include_pii=${includePii ? 'true' : 'false'}`,
    undefined,
    'GET',
  );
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
export const getPlayerDirectory = query =>
  api(`player-directory${query ? `?query=${encodeURIComponent(query)}` : ''}`, undefined, 'GET');
export const clearPlayerDirectory = () => api('player-directory/clear', {});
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
  const response = await fetchWithTimeout(
    '/api/login',
    {
      method: 'POST',
      credentials: 'same-origin',
      headers: jsonHeaders,
      body: JSON.stringify({ username, password }),
    },
    LOGIN_TIMEOUT,
  );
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
  const response = await fetchWithTimeout(
    '/api/setup/status',
    { credentials: 'same-origin', cache: 'no-store' },
    10000,
  );
  if (!response.ok) throw new Error((await response.text()) || '读取初始化状态失败');
  return response.json();
}

export async function completeSetup(username, password, confirm) {
  const response = await fetchWithTimeout(
    '/api/setup',
    {
      method: 'POST',
      credentials: 'same-origin',
      headers: jsonHeaders,
      body: JSON.stringify({ username, password, confirm }),
    },
    LOGIN_TIMEOUT,
  );
  if (!response.ok) throw new Error((await response.text()) || '创建管理员账户失败');
  return response.json();
}
