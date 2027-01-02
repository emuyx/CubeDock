export const phaseLabels = {
  stopped: '已停止',
  starting: '正在启动',
  checking_upstream: '检查服务器',
  authenticating: '正在鉴权',
  creating: '正在创建房间',
  online: '房间在线',
  stopping: '正在停止',
  retrying: '等待重连',
  upstream_offline: '后端离线',
  refreshing: '正在刷新房间',
};

export function phaseLabel(phase) {
  return phaseLabels[phase] || phase || '未知';
}

export const errorStageLabels = {
  login: '登录凭据',
  pe: '网易 PE 认证',
  discovery: '网易服务发现',
  node: '转发节点',
  raknet: 'RakNet',
  crypto: '加密握手',
  room: '开房',
  signaling: '信令',
  webrtc: 'WebRTC',
  upstream: '上游服务器',
  packs: '资源包',
};

export function errorStageLabel(stage) {
  return errorStageLabels[stage] || stage || '';
}

// isProxyRoom resolves the connection mode for one account's room instead of
// assuming a single global mode.
export function isProxyRoom(status, index) {
  const room = status?.rooms?.[index];
  const account = status?.accounts?.[index];
  return (room?.connection_mode || account?.connection_mode || 'proxy') === 'proxy';
}

export function phaseColor(phase) {
  switch (phase) {
    case 'online':
      return 'success';
    case 'retrying':
    case 'upstream_offline':
      return 'warning';
    case 'starting':
    case 'stopping':
    case 'checking_upstream':
    case 'authenticating':
    case 'creating':
    case 'refreshing':
      return 'info';
    default:
      return 'default';
  }
}

export function formatDuration(iso) {
  if (!iso) return '—';
  const started = Date.parse(iso);
  if (!Number.isFinite(started)) return '—';
  const seconds = Math.max(0, Math.floor((Date.now() - started) / 1000));
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (hours > 0) return `${hours} 时 ${minutes} 分`;
  if (minutes > 0) return `${minutes} 分 ${seconds % 60} 秒`;
  return `${seconds} 秒`;
}

// eventLevel resolves the visual level of a console event. The server's
// structured event.level ("debug" | "info" | "warn" | "error") wins; the legacy
// message-keyword heuristic stays as a fallback for older events and the demo.
export function eventLevel(event) {
  const message = (typeof event === 'string' ? event : event?.message) || '';
  if (message.startsWith('[DEBUG]') || event?.level === 'debug') return 'debug';
  if (event?.level === 'error') return 'error';
  if (event?.level === 'warn' || event?.level === 'warning') return 'warning';
  if (/失败|错误|断开|离线|超时|异常/.test(message)) return 'warning';
  return 'info';
}

export async function copyText(text) {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return;
    } catch {
      // LAN HTTP often blocks Clipboard API; fall back below.
    }
  }
  const field = document.createElement('textarea');
  field.value = text;
  field.readOnly = true;
  field.style.position = 'fixed';
  field.style.opacity = '0';
  document.body.appendChild(field);
  field.focus();
  field.select();
  try {
    if (!document.execCommand('copy')) throw new Error('浏览器不允许复制');
  } finally {
    field.remove();
  }
}

export function downloadText(filename, text) {
  const blob = new Blob([text], { type: 'text/plain;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 2000);
}

export function getStored(key, fallback = null) {
  try {
    const value = window.localStorage.getItem(key);
    return value === null ? fallback : value;
  } catch {
    return fallback;
  }
}

export function setStored(key, value) {
  try {
    window.localStorage.setItem(key, value);
  } catch {
    // Storage may be unavailable in private/incognito contexts.
  }
}

export function removeStored(key) {
  try {
    window.localStorage.removeItem(key);
  } catch {
    // Storage may be unavailable in private/incognito contexts.
  }
}

// Room tags are normally a JSON array of 0–7 values. Older configs stored the
// Go []uint8 field as a base64 string; accept both so an old server/config
// cannot crash the dashboard.
export function roomTagValues(value) {
  const valid = tag => Number.isInteger(tag) && tag >= 0 && tag <= 7;
  if (Array.isArray(value)) {
    return [...new Set(value.map(Number).filter(valid))];
  }
  if (typeof value === 'string' && value.trim()) {
    try {
      return [...new Set([...window.atob(value.trim())].map(char => char.charCodeAt(0)).filter(valid))];
    } catch {
      return [];
    }
  }
  return [];
}

export function timestamp() {
  const now = new Date();
  const pad = value => String(value).padStart(2, '0');
  return `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
}

// PE/TanLobby UID: friend-list UIDs may carry the PC high bit (bit 31).
export function peUID(value) {
  const number = Number(value);
  if (!Number.isFinite(number) || number <= 0) return 0;
  return number <= 0xffffffff ? number & 0x7fffffff : number;
}
