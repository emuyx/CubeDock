import { useRef, useSyncExternalStore } from 'react';
import { getStatus } from './api.js';
import { getStored, setStored } from './util.js';

// Server status store: one status snapshot shared by every page. Polling lives
// here (not in individual pages) so it can pause while the tab/WebView is
// hidden, back off after failures and expose the connection state for the
// global banner. Pages subscribe to the slices they render through
// useServerStatus(selector, equals), so an unchanged slice does not re-render.

const POLL_INTERVAL = 2000;
const MAX_BACKOFF = 30000;
const MAX_EVENTS = 300;
const STORAGE_KEY = 'cubedock-auto-refresh';

let snapshot = null;
let eventsCache = [];
let connection = { ok: true, error: '', failures: 0 };
let autoRefresh = getStored(STORAGE_KEY, '1') !== '0';
let sequence = 0;
let timer = null;
let started = false;
const listeners = new Set();

export function jsonEqual(left, right) {
  if (Object.is(left, right)) return true;
  if (left === null || right === null || typeof left !== 'object' || typeof right !== 'object') return false;
  try {
    return JSON.stringify(left) === JSON.stringify(right);
  } catch {
    return false;
  }
}

// Events are append-only in a bounded ring; matching length and boundary
// entries means the list did not change. Real events carry a seq; demo events
// fall back to their time/message/source.
export function eventsEqual(left, right) {
  if (Object.is(left, right)) return true;
  if (!Array.isArray(left) || !Array.isArray(right) || left.length !== right.length) return false;
  if (left.length === 0) return true;
  const lFirst = left[0];
  const rFirst = right[0];
  const lLast = left[left.length - 1];
  const rLast = right[right.length - 1];
  if (lLast?.seq !== undefined || rLast?.seq !== undefined) {
    return lFirst?.seq === rFirst?.seq && lLast?.seq === rLast?.seq;
  }
  const same = (a, b) => a?.time === b?.time && a?.source === b?.source && a?.message === b?.message;
  return same(lFirst, rFirst) && same(lLast, rLast);
}

function emit() {
  for (const listener of [...listeners]) listener();
}

function setConnection(next) {
  if (connection.ok === next.ok && connection.error === next.error && connection.failures === next.failures) {
    return;
  }
  connection = next;
  emit();
}

function isHidden() {
  return typeof document !== 'undefined' && document.hidden;
}

function clearTimer() {
  if (timer !== null) {
    clearTimeout(timer);
    timer = null;
  }
}

// Initial interval after success; exponential backoff after consecutive
// failures (2s → 4s → 8s → 16s → 30s cap).
function nextDelay() {
  if (connection.failures === 0) return POLL_INTERVAL;
  return Math.min(POLL_INTERVAL * 2 ** Math.min(connection.failures, 4), MAX_BACKOFF);
}

function schedule(delay = nextDelay()) {
  clearTimer();
  if (!started || listeners.size === 0 || !autoRefresh || isHidden()) return;
  timer = setTimeout(tick, delay);
}

// mergeEvents appends the events the server sent since the last cursor. The
// server only returns events newer than the requested seq; when the incoming
// list starts at or before the cached tail (first load, or a restarted server
// whose sequence started over) it replaces the cache instead.
function mergeEvents(current, incoming) {
  if (!Array.isArray(incoming) || incoming.length === 0) return current;
  if (incoming[0]?.seq === undefined) return incoming.slice(-MAX_EVENTS);
  const last = current.length ? current[current.length - 1] : null;
  if (!last || last.seq === undefined || incoming[0].seq <= last.seq) {
    return incoming.slice(-MAX_EVENTS);
  }
  const merged = current.concat(incoming);
  return merged.length > MAX_EVENTS ? merged.slice(merged.length - MAX_EVENTS) : merged;
}

async function load() {
  const request = ++sequence;
  try {
    const lastEvent = eventsCache.length ? eventsCache[eventsCache.length - 1] : null;
    const since = lastEvent && lastEvent.seq !== undefined ? lastEvent.seq : 0;
    const next = await getStatus(since);
    // A newer request (manual refresh) started after this one; drop the stale
    // response so it cannot undo fresher data.
    if (request !== sequence) return snapshot;
    eventsCache = mergeEvents(eventsCache, next.events);
    snapshot = { ...next, events: eventsCache };
    emit();
    setConnection({ ok: true, error: '', failures: 0 });
    return next;
  } catch (failure) {
    if (request !== sequence) return snapshot;
    // 401 means the console session expired and api() already redirects.
    if (failure?.code === 'unauthorized') return snapshot;
    setConnection({ ok: false, error: failure?.message || '读取状态失败', failures: connection.failures + 1 });
    return null;
  }
}

async function tick() {
  if (!started || listeners.size === 0 || isHidden()) return;
  await load();
  schedule();
}

function onVisibilityChange() {
  if (!started || listeners.size === 0) return;
  if (isHidden()) {
    clearTimer();
    return;
  }
  if (autoRefresh) {
    clearTimer();
    tick();
  }
}

function start() {
  if (started) return;
  started = true;
  if (typeof document !== 'undefined') document.addEventListener('visibilitychange', onVisibilityChange);
  if (snapshot === null || !connection.ok) {
    // The first load always runs, even when auto refresh is persisted off.
    tick();
  } else if (autoRefresh) {
    schedule();
  }
}

function stop() {
  if (!started) return;
  started = false;
  clearTimer();
  if (typeof document !== 'undefined') document.removeEventListener('visibilitychange', onVisibilityChange);
}

function subscribe(listener) {
  listeners.add(listener);
  if (listeners.size === 1) start();
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) stop();
  };
}

// refreshServer fetches the status now (manual refresh / after a mutation).
// A newer request always wins over an in-flight poll. It never rejects: the
// failure is surfaced through the connection state instead.
export async function refreshServer() {
  const result = await load();
  if (autoRefresh) schedule();
  return result;
}

export function setAutoRefreshEnabled(value) {
  const next = !!value;
  setStored(STORAGE_KEY, next ? '1' : '0');
  if (autoRefresh === next) return;
  autoRefresh = next;
  emit();
  if (!started || listeners.size === 0) return;
  if (autoRefresh) {
    clearTimer();
    tick();
  } else {
    clearTimer();
  }
}

const identity = value => value;

// useServerStatus returns selector(snapshot). The selected value keeps its
// identity across polls while equals(previous, next) holds, so consumers only
// re-render when their slice actually changed.
export function useServerStatus(selector = identity, equals = Object.is) {
  const cache = useRef({ snapshot: undefined, value: undefined });
  const getSnapshot = () => {
    if (cache.current.snapshot === snapshot) return cache.current.value;
    const value = selector(snapshot);
    if (cache.current.snapshot !== undefined && equals(cache.current.value, value)) {
      cache.current = { snapshot, value: cache.current.value };
      return cache.current.value;
    }
    cache.current = { snapshot, value };
    return value;
  };
  return useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}

// useServerConnection reports the polling connection state: ok=false while the
// console cannot reach the server, with the failure count used for backoff.
export function useServerConnection() {
  return useSyncExternalStore(
    subscribe,
    () => connection,
    () => connection,
  );
}

export function useAutoRefresh() {
  const enabled = useSyncExternalStore(
    subscribe,
    () => autoRefresh,
    () => autoRefresh,
  );
  return [enabled, setAutoRefreshEnabled];
}
