// Shared account helpers used by the rooms page (master list/cards) and the
// room workbench, so list and detail agree on the session and naming rules.

export function authMethodOf(account) {
  return account?.auth_method || account?.platform || 'interop';
}

export function authMethodLabel(account) {
  const method = authMethodOf(account);
  if (method === 'mobile_netease') return '网易手游';
  if (method === 'mobile_4399') return '4399 手游';
  return '互通版会话';
}

export function needsName(account) {
  return account?.need_name === true || (!account?.name && (account?.profile_error || '').includes('缺少游戏名'));
}

// The server marks expired sessions with session_state; the legacy timestamp
// rule stays as a fallback for older consoles/demo data: expired when a live
// check failed, or the recorded expiry passed without a later successful check.
export function isSessionExpired(account) {
  if (!account) return false;
  if (account.session_state) return account.session_state === 'expired';
  if (account.session_error) return true;
  if (!account.expires_at) return false;
  const expires = new Date(account.expires_at);
  if (!(expires < new Date())) return false;
  if (account.session_checked_at && new Date(account.session_checked_at) >= expires) return false;
  return true;
}

// Identity key for "already prompted" tracking: stable across reordering and
// removal (indexes are reused when the account list changes).
export function accountKey(account) {
  return account?.uid ? `uid:${account.uid}` : account?.email ? `email:${account.email}` : `index:${account?.index}`;
}

// The naming dialog opens automatically once per account when a new login has
// no game name yet. The account login dialogs mark the account when they
// already handled (or skipped) the naming step so the prompt does not reopen.
const promptedNames = new Set();

export function markNamePrompted(account) {
  promptedNames.add(accountKey(account));
}

export function takeNamePrompt(account) {
  if (!needsName(account)) return false;
  const key = accountKey(account);
  if (promptedNames.has(key)) return false;
  promptedNames.add(key);
  return true;
}
