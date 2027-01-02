import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import {
  AppBar,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  CircularProgress,
  Container,
  Drawer,
  IconButton,
  Menu,
  MenuItem,
  Toolbar,
  Tooltip,
  cx,
  useMediaQuery,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { useTheme } from './ui/index.js';
import { AccountCircle, ArrowBack, Key, Logout, MenuIcon, MoreVert, Refresh, Tune, WarningAmber } from './ui/index.js';
import { logout } from './api.js';
import { useServerConnection, useServerStatus, jsonEqual, refreshServer } from './serverStore.js';
import { getStored, setStored } from './util.js';
import { parseLocation, routeToHash } from './hashRoute.js';
import { dismissTopOverlay } from './ui/hooks.js';
import PhaseDot from './StatusDot.jsx';
import AccountDashboard from './AccountDashboard.jsx';
import ChangePasswordDialog from './ChangePasswordDialog.jsx';
import DiagnosticsPanel from './DiagnosticsPanel.jsx';
import LogsPanel from './LogsPanel.jsx';
import RoomsPage from './RoomsPage.jsx';
import ProfilesPanel from './ProfilesPanel.jsx';
import ComponentCenterPage from './ComponentCenterPage.jsx';
import SettingsForm from './SettingsForm.jsx';
import SetupWizard from './SetupWizard.jsx';
import SidebarNav from './SidebarNav.jsx';
import MobileAppShell from './MobileAppShell.jsx';
import MorePanel from './MorePanel.jsx';
import { isAppMode } from './appMode.js';
import { PAGE_LABELS } from './pages.js';
import { useToast } from './App.jsx';
import { ConfigFormProvider } from './configForm.jsx';
import { useAppearance } from './appearance.js';
import AppearanceDialog from './AppearanceSettings.jsx';

const DESKTOP_PAGE_ORDER = ['rooms', 'profiles', 'components', 'console', 'diagnostics', 'settings'];
const MOBILE_MAIN_ORDER = ['rooms', 'console', 'more'];
const SUB_PAGES = ['profiles', 'components', 'diagnostics', 'settings'];

function directionForPage(from, to, appMode) {
  if (from === to) return 'down';
  if (appMode) {
    if (from === 'more' && SUB_PAGES.includes(to)) return 'down';
    if (to === 'more' && SUB_PAGES.includes(from)) return 'up';
    const fromMain = MOBILE_MAIN_ORDER.indexOf(from);
    const toMain = MOBILE_MAIN_ORDER.indexOf(to);
    if (fromMain !== -1 && toMain !== -1) return toMain >= fromMain ? 'down' : 'up';
    if (SUB_PAGES.includes(from) && SUB_PAGES.includes(to)) {
      return SUB_PAGES.indexOf(to) >= SUB_PAGES.indexOf(from) ? 'down' : 'up';
    }
    if (SUB_PAGES.includes(from)) return 'up';
    return 'down';
  }
  const fromIndex = DESKTOP_PAGE_ORDER.indexOf(from);
  const toIndex = DESKTOP_PAGE_ORDER.indexOf(to);
  if (fromIndex === -1 || toIndex === -1) return 'down';
  return toIndex >= fromIndex ? 'down' : 'up';
}

function slidePlaneTransform(current, role, progress) {
  const forward = current.dir === 'down';
  const offset =
    role === 'from'
      ? (forward ? -1 : 1) * progress * current.distance
      : (forward ? 1 : -1) * (1 - progress) * current.distance;
  return current.axis === 'x' ? `translate3d(${offset}px, 0, 0)` : `translate3d(0, ${offset}px, 0)`;
}

const accountPlaneKey = index => `account:${index}`;

function accountIndexFromPlaneKey(key) {
  if (typeof key !== 'string' || !key.startsWith('account:')) return null;
  const parsed = Number(key.slice('account:'.length));
  return Number.isInteger(parsed) ? parsed : null;
}

// Shell slice: the few top-level fields ConsoleView itself renders (status
// dot, app-bar account title, debug switch, setup check). Everything else is
// selected by the pages from the shared server store.
function selectShell(status) {
  if (!status) return null;
  return {
    phase: status.phase || 'stopped',
    accounts: status.accounts || [],
    debug: !!status.config?.debug,
  };
}

function Brand() {
  const theme = useTheme();
  return (
    <Stack direction="row" spacing={1.2} alignItems="center">
      <Box
        component="img"
        src="icon.svg"
        alt=""
        draggable={false}
        sx={{
          width: 36,
          height: 36,
          borderRadius: 2.5,
          flexShrink: 0,
          boxShadow: 'var(--cd-shadow-brand)',
        }}
      />
      <Box sx={{ display: { xs: 'none', sm: 'block' } }}>
        <Typography fontWeight={850} lineHeight={1.1}>
          Cube<span style={{ color: theme.palette.primary.main }}>Dock</span>
        </Typography>
        <Typography variant="caption" color="text.secondary" letterSpacing=".08em">
          方块码头 · DOCK CONSOLE
        </Typography>
      </Box>
    </Stack>
  );
}

export default function ConsoleView() {
  const notify = useToast();
  const ready = useServerStatus(value => value !== null);
  const shell = useServerStatus(selectShell, jsonEqual);
  const connection = useServerConnection();
  // Initial page/selected room come from the URL hash so deep links and
  // reloads land on the same view.
  const [initialRoute] = useState(() => parseLocation(typeof window !== 'undefined' ? window.location.hash : ''));
  const [page, setPage] = useState(initialRoute.page);
  const [accountIndex, setAccountIndex] = useState(initialRoute.accountIndex);
  const [navOpen, setNavOpen] = useState(false);
  const [menuAnchor, setMenuAnchor] = useState(null);
  const [passwordOpen, setPasswordOpen] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [setupActive, setSetupActive] = useState(false);
  const [appMenuAnchor, setAppMenuAnchor] = useState(null);
  const [appearanceOpen, setAppearanceOpen] = useState(false);
  const [slide, setSlide] = useState(null);
  const contentRef = useRef(null);
  const stageRef = useRef(null);
  const planeRefs = useRef(new Map());
  const slideRef = useRef(null);
  const slideTimerRef = useRef(null);
  const slideIdRef = useRef(0);
  const contentReady = ready;
  const appMode = isAppMode();
  const appearance = useAppearance();
  const animations = appearance.animations !== false;
  const wideApp = useMediaQuery(theme => theme.breakpoints.up('sm'));
  const desktopWide = useMediaQuery(theme => theme.breakpoints.up('md'));
  const isSetup = setupActive;
  // Desktop (md+) in the browser uses a master-detail rooms page: the room
  // list and the selected room's workbench sit side by side instead of
  // sliding to a separate dashboard plane.
  const masterDetail = !appMode && desktopWide;
  const activeKey = masterDetail ? page : accountIndex !== null ? accountPlaneKey(accountIndex) : page;
  // Latest navigation state for callbacks and native touch listeners.
  const navStateRef = useRef({});
  useEffect(() => {
    navStateRef.current = { page, accountIndex, appMode, animations, masterDetail };
  }, [page, accountIndex, appMode, animations, masterDetail]);
  const bindPlaneRef = useCallback((key, node) => {
    if (node) planeRefs.current.set(key, node);
    else planeRefs.current.delete(key);
  }, []);

  const clearSlideTimer = useCallback(() => {
    if (slideTimerRef.current) {
      clearTimeout(slideTimerRef.current);
      slideTimerRef.current = null;
    }
  }, []);

  // In-app history mirror: the stack of hashes the app pushed. Used to tell
  // whether history.back() lands on an in-app route (Android back button).
  const historyStackRef = useRef([]);
  const historyIndexRef = useRef(0);
  const pushRoute = useCallback(route => {
    if (typeof window === 'undefined') return;
    const hash = routeToHash(route);
    if (window.location.hash === hash) return;
    window.history.pushState(null, '', hash);
    const stack = historyStackRef.current;
    const idx = historyIndexRef.current;
    stack.length = idx + 1;
    stack.push(hash);
    historyIndexRef.current = idx + 1;
  }, []);

  const commitPlane = useCallback(key => {
    const idx = accountIndexFromPlaneKey(key);
    if (idx !== null) {
      setAccountIndex(idx);
    } else {
      setPage(key);
      // On desktop master-detail the rooms page keeps the selected room;
      // page changes clear the selection explicitly (goPage / applyLocation).
      if (!navStateRef.current.masterDetail) setAccountIndex(null);
    }
  }, []);

  const finishSlide = useCallback(
    (id, commit) => {
      const current = slideRef.current;
      if (!current || current.id !== id) return;
      clearSlideTimer();
      slideRef.current = null;
      if (commit) {
        const idx = accountIndexFromPlaneKey(current.toKey);
        pushRoute(idx !== null ? { page: 'rooms', accountIndex: idx } : { page: current.toKey, accountIndex: null });
        commitPlane(current.toKey);
      }
      setSlide(null);
    },
    [clearSlideTimer, commitPlane, pushRoute],
  );

  const buildSlide = useCallback((fromKey, fromIndex, toKey, toIndex, dir, interactive) => {
    const state = navStateRef.current;
    const id = ++slideIdRef.current;
    const next = {
      id,
      fromKey,
      toKey,
      fromIndex,
      toIndex,
      dir: dir || 'down',
      axis: state.appMode ? 'x' : 'y',
      interactive: !!interactive,
      progress: 0,
      animate: false,
      measured: false,
      duration: 460,
      distance: 0,
      stageHeight: 0,
      fromHeight: 0,
      toHeight: 0,
    };
    slideRef.current = next;
    setSlide(next);
    return id;
  }, []);

  const startSlide = useCallback(
    opts => {
      if (slideRef.current) return null;
      const state = navStateRef.current;
      const fromKey = state.accountIndex !== null ? accountPlaneKey(state.accountIndex) : state.page;
      if (!fromKey || fromKey === opts.toKey) return null;
      return buildSlide(
        fromKey,
        state.accountIndex,
        opts.toKey,
        opts.toIndex ?? null,
        opts.dir || 'down',
        !!opts.interactive,
      );
    },
    [buildSlide],
  );

  const animateToPlane = useCallback(
    (toKey, toIndex, opts = {}) => {
      const state = navStateRef.current;
      const reduced = typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches;
      const noAnim = !state.animations || reduced;
      const existing = slideRef.current;
      let fromKey = state.masterDetail
        ? state.page
        : state.accountIndex !== null
          ? accountPlaneKey(state.accountIndex)
          : state.page;
      let fromIndex = state.masterDetail ? null : state.accountIndex;
      if (existing) {
        if (existing.interactive) return;
        clearSlideTimer();
        if (toKey === existing.toKey) {
          slideRef.current = null;
          commitPlane(existing.toKey);
          setSlide(null);
          return;
        }
        commitPlane(existing.toKey);
        fromKey = existing.toKey;
        fromIndex = accountIndexFromPlaneKey(existing.toKey);
        slideRef.current = null;
        setSlide(null);
      }
      if (fromKey === toKey) return;
      const toIdx = accountIndexFromPlaneKey(toKey);
      let dir = opts.dir;
      if (!dir) {
        if (accountIndexFromPlaneKey(fromKey) !== null && accountIndexFromPlaneKey(toKey) !== null) {
          dir = (toIdx ?? 0) >= (fromIndex ?? 0) ? 'down' : 'up';
        } else if (accountIndexFromPlaneKey(toKey) !== null) {
          dir = 'down';
        } else if (accountIndexFromPlaneKey(fromKey) !== null) {
          dir = 'up';
        } else {
          dir = directionForPage(fromKey, toKey, state.appMode);
        }
      }
      if (noAnim) {
        commitPlane(toKey);
        return;
      }
      buildSlide(fromKey, fromIndex, toKey, toIdx, dir, false);
    },
    [buildSlide, clearSlideTimer, commitPlane],
  );

  const goPage = useCallback(
    (key, dirOverride) => {
      pushRoute({ page: key, accountIndex: null });
      if (navStateRef.current.masterDetail && navStateRef.current.accountIndex !== null) setAccountIndex(null);
      animateToPlane(key, null, { dir: dirOverride });
    },
    [animateToPlane, pushRoute],
  );

  // Identity (uid/email) of the account whose dashboard is open. When another
  // window/CLI removes or reorders accounts, the dashboard index may point to a
  // different account or to nothing; close it instead of showing a blank plane.
  const openedAccountRef = useRef(null);
  const shellRef = useRef(null);
  useEffect(() => {
    shellRef.current = shell;
  }, [shell]);

  const openAccount = useCallback(
    index => {
      const account = shellRef.current?.accounts?.[index];
      // Remember which account was clicked so a list change during the opening
      // slide is still detected.
      openedAccountRef.current = account ? { index, uid: account.uid || '', email: account.email || '' } : null;
      pushRoute({ page: 'rooms', accountIndex: index });
      if (navStateRef.current.masterDetail) {
        // Master-detail: select the room in place (no page slide).
        setAccountIndex(index);
        if (navStateRef.current.page !== 'rooms') animateToPlane('rooms', null, {});
        return;
      }
      animateToPlane(accountPlaneKey(index), index, {});
    },
    [animateToPlane, pushRoute],
  );

  const closeAccount = useCallback(() => {
    openedAccountRef.current = null;
    if (navStateRef.current.masterDetail) {
      pushRoute({ page: 'rooms', accountIndex: null });
      setAccountIndex(null);
      return;
    }
    // Prefer the browser/Android back gesture so history stays consistent
    // (the popstate handler slides back to the previous route).
    if (historyIndexRef.current > 0 && typeof window !== 'undefined') {
      window.history.back();
      return;
    }
    pushRoute({ page: navStateRef.current.page, accountIndex: null });
    animateToPlane(navStateRef.current.page, null, { dir: 'up' });
  }, [animateToPlane, pushRoute]);

  // Stable callbacks so memoized pages skip re-renders during slide animation.
  const openSetup = useCallback(() => setSetupActive(true), []);
  const finishSetup = useCallback(() => {
    setStored('cubedock-setup-done', '1');
    setSetupActive(false);
  }, []);
  const openLogs = useCallback(() => goPage('console'), [goPage]);
  const openRooms = useCallback(() => goPage('rooms'), [goPage]);
  const openDiagnostics = useCallback(() => goPage('diagnostics'), [goPage]);
  const openProfiles = useCallback(() => goPage('profiles'), [goPage]);
  const openComponents = useCallback(() => goPage('components'), [goPage]);
  const selectFromDrawer = useCallback(
    key => {
      goPage(key);
      setNavOpen(false);
    },
    [goPage],
  );
  const openFromDrawer = useCallback(
    index => {
      openAccount(index);
      setNavOpen(false);
    },
    [openAccount],
  );

  useEffect(() => {
    // Wait for the first status snapshot before deciding the account is gone
    // (a deep-linked dashboard starts before the status has loaded).
    if (accountIndex === null || !shell) return;
    const account = shell.accounts?.[accountIndex];
    if (!account) {
      openedAccountRef.current = null;
      closeAccount();
      notify('账号列表已变化，已返回', 'warning');
      return;
    }
    const opened = openedAccountRef.current;
    if (!opened || opened.index !== accountIndex) {
      openedAccountRef.current = { index: accountIndex, uid: account.uid || '', email: account.email || '' };
      return;
    }
    const identityChanged =
      (opened.uid && account.uid && opened.uid !== account.uid) ||
      (!opened.uid && opened.email && account.email && opened.email !== account.email);
    if (identityChanged) {
      openedAccountRef.current = null;
      closeAccount();
      notify('账号列表已变化，已返回', 'warning');
    }
  }, [shell, accountIndex, closeAccount, notify]);

  // Hash routing: normalise the initial URL, mirror the in-app history and
  // follow browser/Android back/forward (popstate) or manual hash edits.
  useEffect(() => {
    if (typeof window === 'undefined') return undefined;
    const initialHash = routeToHash(initialRoute);
    if (window.location.hash !== initialHash) window.history.replaceState(null, '', initialHash);
    historyStackRef.current = [initialHash];
    historyIndexRef.current = 0;

    const syncMirror = hash => {
      const stack = historyStackRef.current;
      const idx = historyIndexRef.current;
      if (stack[idx] === hash) return;
      if (idx > 0 && stack[idx - 1] === hash) historyIndexRef.current = idx - 1;
      else if (idx < stack.length - 1 && stack[idx + 1] === hash) historyIndexRef.current = idx + 1;
      else {
        historyStackRef.current = [hash];
        historyIndexRef.current = 0;
      }
    };
    const applyLocation = () => {
      const hash = window.location.hash || '#/rooms';
      syncMirror(hash);
      const next = parseLocation(hash);
      const state = navStateRef.current;
      if (next.accountIndex !== null) {
        const account = shellRef.current?.accounts?.[next.accountIndex];
        if (state.masterDetail) {
          if (state.accountIndex === next.accountIndex && state.page === 'rooms') return;
          openedAccountRef.current = account
            ? { index: next.accountIndex, uid: account.uid || '', email: account.email || '' }
            : null;
          setAccountIndex(next.accountIndex);
          if (state.page !== 'rooms') animateToPlane('rooms', null, {});
          return;
        }
        if (state.accountIndex === next.accountIndex) return;
        openedAccountRef.current = account
          ? { index: next.accountIndex, uid: account.uid || '', email: account.email || '' }
          : null;
        animateToPlane(accountPlaneKey(next.accountIndex), next.accountIndex, {});
        return;
      }
      if (state.accountIndex === null && state.page === next.page) return;
      if (state.masterDetail) {
        if (state.accountIndex !== null) setAccountIndex(null);
        animateToPlane(next.page, null, {});
        return;
      }
      animateToPlane(next.page, null, state.accountIndex !== null ? { dir: 'up' } : {});
    };
    window.addEventListener('popstate', applyLocation);
    window.addEventListener('hashchange', applyLocation);
    return () => {
      window.removeEventListener('popstate', applyLocation);
      window.removeEventListener('hashchange', applyLocation);
    };
  }, [animateToPlane, initialRoute]);

  const planeTransform = slidePlaneTransform;

  // Measure both planes once per slide, before paint.
  useLayoutEffect(() => {
    const current = slideRef.current;
    if (!current || current.measured) return;
    const fromEl = planeRefs.current.get(current.fromKey);
    const toEl = planeRefs.current.get(current.toKey);
    if (!fromEl || !toEl) return;
    const fromHeight = fromEl.offsetHeight;
    const toHeight = toEl.offsetHeight;
    const width = fromEl.offsetWidth || fromEl.parentElement?.clientWidth || window.innerWidth;
    const maxHeight = Math.max(fromHeight, toHeight);
    const distance = current.axis === 'x' ? width : maxHeight;
    const updated = {
      ...current,
      measured: true,
      fromHeight,
      toHeight,
      distance,
      stageHeight: maxHeight,
    };
    slideRef.current = updated;
    setSlide(updated);
  }, [slide]);

  // Run tap/click driven slides automatically to completion.
  useEffect(() => {
    const current = slideRef.current;
    if (!current || !current.measured || current.interactive || current.animate) return undefined;
    const id = current.id;
    let timer = null;
    const raf = requestAnimationFrame(() => {
      const live = slideRef.current;
      if (!live || live.id !== id) return;
      const next = { ...live, animate: true, progress: 1, stageHeight: live.toHeight };
      slideRef.current = next;
      setSlide(next);
      clearSlideTimer();
      timer = setTimeout(() => finishSlide(id, true), live.duration + 50);
      slideTimerRef.current = timer;
    });
    return () => cancelAnimationFrame(raf);
  }, [slide, clearSlideTimer, finishSlide]);

  useEffect(() => () => clearSlideTimer(), [clearSlideTimer]);

  // Mobile app horizontal swipe navigation. The page planes follow the
  // finger in real time and stay where they are while the finger is held;
  // releasing either completes or springs back.
  useEffect(() => {
    if (!appMode) return undefined;
    const node = contentRef.current;
    if (!node) return undefined;
    const IGNORE =
      'input, textarea, select, [role="dialog"], .cd-modal-root, .cd-drawer-root, .cd-menu-paper, .cd-tabs, .cd-table-wrap, .cd-slider, .cd-autocomplete';
    let drag = null;

    const swipeTarget = forward => {
      const state = navStateRef.current;
      if (state.accountIndex !== null) {
        return forward ? null : { toKey: state.page, toIndex: null, dir: 'up' };
      }
      if (SUB_PAGES.includes(state.page)) {
        return forward ? null : { toKey: 'more', toIndex: null, dir: 'up' };
      }
      if (MOBILE_MAIN_ORDER.includes(state.page)) {
        const index = MOBILE_MAIN_ORDER.indexOf(state.page);
        const next = index + (forward ? 1 : -1);
        if (next >= 0 && next < MOBILE_MAIN_ORDER.length) {
          return { toKey: MOBILE_MAIN_ORDER[next], toIndex: null, dir: forward ? 'down' : 'up' };
        }
      }
      return null;
    };

    const applyDrag = (id, progress) => {
      const current = slideRef.current;
      if (!current || current.id !== id) return;
      const clamped = Math.max(0, Math.min(1, progress));
      const updated = { ...current, progress: clamped };
      slideRef.current = updated;
      if (!updated.measured) return;
      const fromEl = planeRefs.current.get(updated.fromKey);
      const toEl = planeRefs.current.get(updated.toKey);
      if (fromEl) fromEl.style.transform = slidePlaneTransform(updated, 'from', clamped);
      if (toEl) toEl.style.transform = slidePlaneTransform(updated, 'to', clamped);
    };

    const settle = (id, commit) => {
      const current = slideRef.current;
      if (!current || current.id !== id) return;
      const duration = commit ? 420 : 320;
      const next = {
        ...current,
        animate: true,
        interactive: false,
        duration,
        progress: commit ? 1 : 0,
        stageHeight: commit ? current.toHeight : current.fromHeight,
      };
      slideRef.current = next;
      setSlide(next);
      clearSlideTimer();
      slideTimerRef.current = setTimeout(() => finishSlide(id, commit), duration + 50);
    };

    const onStart = event => {
      drag = null;
      if (isSetup || event.touches.length !== 1) return;
      const target = event.target;
      if (target?.closest?.(IGNORE)) return;
      const touch = event.touches[0];
      drag = {
        x: touch.clientX,
        y: touch.clientY,
        lastX: touch.clientX,
        lastTime: Date.now(),
        velocity: 0,
        horizontal: false,
        slideId: null,
      };
    };
    const onMove = event => {
      if (!drag) return;
      const touch = event.touches?.[0];
      if (!touch) return;
      const dx = touch.clientX - drag.x;
      const dy = touch.clientY - drag.y;
      if (!drag.horizontal) {
        if (Math.abs(dx) > 9 && Math.abs(dx) > Math.abs(dy) * 1.1) {
          drag.horizontal = true;
          if (!slideRef.current) {
            const target = swipeTarget(dx < 0);
            if (target) {
              const id = startSlide({ ...target, interactive: true });
              if (id) drag.slideId = id;
            }
          }
        } else if (Math.abs(dy) > 26 && Math.abs(dy) > Math.abs(dx) * 1.2) {
          // Clearly a vertical scroll: let the page scroll normally.
          drag = null;
          return;
        }
      }
      if (!drag.horizontal) return;
      if (event.cancelable) event.preventDefault();
      const now = Date.now();
      const dt = now - drag.lastTime;
      if (dt > 0) {
        drag.velocity = (touch.clientX - drag.lastX) / dt;
        drag.lastX = touch.clientX;
        drag.lastTime = now;
      }
      if (drag.slideId) {
        const width = node.clientWidth || window.innerWidth || 1;
        applyDrag(drag.slideId, Math.abs(dx) / width);
      }
    };
    const onEnd = event => {
      const session = drag;
      drag = null;
      if (!session) return;
      if (session.horizontal && event.cancelable) event.preventDefault();
      if (!session.slideId) return;
      const touch = event.changedTouches?.[0];
      const width = node.clientWidth || window.innerWidth || 1;
      const dx = touch ? touch.clientX - session.x : 0;
      const progress = Math.min(1, Math.max(0, Math.abs(dx) / width));
      const forward = dx < 0;
      const commit = progress > 0.28 || (forward && session.velocity < -0.35) || (!forward && session.velocity > 0.35);
      if (commit) window.CubeDockNative?.haptic?.();
      settle(session.slideId, commit);
    };
    const onCancel = () => {
      const session = drag;
      drag = null;
      if (session?.slideId) settle(session.slideId, false);
    };
    node.addEventListener('touchstart', onStart, { passive: true });
    node.addEventListener('touchmove', onMove, { passive: false });
    node.addEventListener('touchend', onEnd, { passive: false });
    node.addEventListener('touchcancel', onCancel, { passive: true });
    return () => {
      node.removeEventListener('touchstart', onStart);
      node.removeEventListener('touchmove', onMove);
      node.removeEventListener('touchend', onEnd);
      node.removeEventListener('touchcancel', onCancel);
    };
  }, [appMode, isSetup, contentReady, startSlide, clearSlideTimer, finishSlide]);

  useEffect(() => {
    if (typeof document === 'undefined') return undefined;
    window.cubedockHandleBack = () => {
      // Close the topmost overlay first: dialogs, drawers, menus, popovers,
      // selects and autocomplete lists all live on the escape stack. Tooltips
      // are skipped inside dismissTopOverlay so they do not swallow the back
      // press.
      if (dismissTopOverlay()) return true;
      if (accountIndex !== null) {
        closeAccount();
        return true;
      }
      if (page !== 'rooms') {
        if (historyIndexRef.current > 0 && typeof window !== 'undefined') {
          window.history.back();
          return true;
        }
        goPage(SUB_PAGES.includes(page) ? 'more' : 'rooms', 'up');
        return true;
      }
      return false;
    };
    return () => {
      delete window.cubedockHandleBack;
    };
  }, [appMode, accountIndex, page, closeAccount, goPage]);

  // Polling (2s, hidden-tab pause, failure backoff, persisted auto refresh)
  // lives in serverStore; this component only asks for a manual refresh.
  useEffect(() => {
    if (!shell) return;
    const count = shell.accounts?.length ?? 0;
    if (count === 0 && getStored('cubedock-setup-done') !== '1') {
      setSetupActive(true);
    }
  }, [shell]);

  const refresh = useCallback(async () => {
    setRefreshing(true);
    try {
      await refreshServer();
    } finally {
      setRefreshing(false);
    }
  }, []);

  const logoutAction = async () => {
    setMenuAnchor(null);
    await logout();
    if (window.__CUBEDOCK_DEMO__) {
      window.location.reload();
      return;
    }
    window.location.replace('/login');
  };

  if (!ready) {
    return (
      <Box sx={{ minHeight: '100vh' }}>
        <AppBar position="sticky" color="transparent" elevation={0}>
          <Toolbar>
            <Brand />
            <Box sx={{ flexGrow: 1 }} />
            {connection.error && <Chip color="error" label="状态读取失败" />}
          </Toolbar>
        </AppBar>
        <Container maxWidth="sm" sx={{ py: 10 }}>
          {connection.error ? (
            <Card>
              <CardContent>
                <Stack spacing={2} alignItems="center">
                  <WarningAmber color="error" sx={{ fontSize: 44 }} />
                  <Typography variant="h6">无法连接控制台</Typography>
                  <Typography color="text.secondary" textAlign="center">
                    {connection.error}
                  </Typography>
                  <Button variant="contained" onClick={refresh} disabled={refreshing}>
                    重试
                  </Button>
                </Stack>
              </CardContent>
            </Card>
          ) : (
            <Stack spacing={2} alignItems="center">
              <CircularProgress />
              <Typography color="text.secondary">正在读取控制台状态…</Typography>
            </Stack>
          )}
        </Container>
      </Box>
    );
  }

  const stageStyle = slide
    ? {
        height: `${slide.measured ? slide.stageHeight : 0}px`,
        transition: slide.animate ? `height ${slide.duration}ms var(--cd-slide-ease)` : 'none',
        overflow: 'clip',
      }
    : undefined;
  const planeVisible = key => (slide ? slide.fromKey === key || slide.toKey === key : activeKey === key);
  const planeStyleFor = key => {
    if (!slide) return undefined;
    if (!slide.measured) {
      return { position: 'absolute', top: 0, left: 0, width: '100%', visibility: 'hidden' };
    }
    const role = key === slide.fromKey ? 'from' : 'to';
    return {
      position: 'absolute',
      top: 0,
      left: 0,
      width: '100%',
      transform: planeTransform(slide, role, slide.progress),
      transition: slide.animate ? `transform ${slide.duration}ms var(--cd-slide-ease)` : 'none',
      willChange: 'transform',
      pointerEvents: 'none',
    };
  };
  const renderPlane = (key, content) => {
    const visible = planeVisible(key);
    const role = slide && visible ? (key === slide.fromKey ? 'from' : 'to') : undefined;
    return (
      <Box
        key={key}
        ref={node => bindPlaneRef(key, node)}
        hidden={!visible}
        data-slide-role={role}
        className={cx('cd-slide-plane', role && 'cd-slide-plane-animating')}
        style={visible ? planeStyleFor(key) : undefined}
      >
        {content}
      </Box>
    );
  };
  const targetPage = slide ? (accountIndexFromPlaneKey(slide.toKey) !== null ? page : slide.toKey) : page;
  const shellPage = slide
    ? accountIndexFromPlaneKey(slide.toKey) !== null
      ? 'account'
      : slide.toKey
    : accountIndex !== null && !masterDetail
      ? 'account'
      : page;
  const accountPlaneIndices = [];
  if (!masterDetail && accountIndex !== null) accountPlaneIndices.push(accountIndex);
  if (slide) {
    for (const key of [slide.fromKey, slide.toKey]) {
      const idx = accountIndexFromPlaneKey(key);
      if (idx !== null && !accountPlaneIndices.includes(idx)) accountPlaneIndices.push(idx);
    }
  }

  const account = accountIndex !== null ? shell.accounts?.[accountIndex] : null;
  const appTitle = isSetup
    ? '初始设置'
    : accountIndex !== null
      ? account?.name || account?.label || `房间 ${accountIndex + 1}`
      : PAGE_LABELS[page] || 'CubeDock';

  return (
    <Box
      sx={{
        minHeight: '100dvh',
        height: appMode ? '100dvh' : undefined,
        display: appMode ? 'flex' : 'block',
        flexDirection: appMode ? 'column' : undefined,
        overflow: appMode ? 'hidden' : undefined,
      }}
    >
      {/* Keyboard shortcut past the top bar and navigation to the page content. */}
      <a
        href="#cd-main-content"
        className="cd-skip-link"
        onClick={event => {
          event.preventDefault();
          const target = document.getElementById('cd-main-content');
          if (!target) return;
          target.focus({ preventScroll: true });
          target.scrollIntoView({ block: 'start' });
        }}
      >
        跳到主要内容
      </a>
      {!connection.ok && (
        <Box className="cd-connection-banner" role="status">
          <span className="cd-connection-banner-text">
            连接中断，重试中…{connection.error ? `（${connection.error}）` : ''}
          </span>
          <Button size="small" color="inherit" onClick={refresh} disabled={refreshing}>
            {refreshing ? '重试中…' : '立即重试'}
          </Button>
        </Box>
      )}
      <AppBar
        position="sticky"
        color="transparent"
        elevation={0}
        sx={appMode ? { pt: 'calc(var(--cd-inset-top) + 8px)' } : undefined}
      >
        <Toolbar
          sx={{
            minHeight: appMode ? 64 : undefined,
            pt: appMode ? 0.5 : 0,
            gap: { xs: 0.5, sm: 1 },
            px: { xs: 1, sm: 2 },
          }}
        >
          {appMode ? (
            <>
              {(accountIndex !== null || (!isSetup && SUB_PAGES.includes(page))) && (
                <IconButton
                  edge="start"
                  aria-label="返回"
                  onClick={() => (accountIndex !== null ? closeAccount() : goPage('more', 'up'))}
                  sx={{ ml: -0.5 }}
                >
                  <ArrowBack />
                </IconButton>
              )}
              <Typography
                variant="h6"
                component="h1"
                noWrap
                sx={{ flexGrow: 1, fontWeight: 750, fontSize: 22, letterSpacing: 0 }}
              >
                {appTitle}
              </Typography>
              <PhaseDot phase={shell.phase} />
              <IconButton aria-label="更多操作" onClick={event => setAppMenuAnchor(event.currentTarget)}>
                <MoreVert />
              </IconButton>
              <Menu
                anchorEl={appMenuAnchor}
                open={!!appMenuAnchor}
                onClose={() => setAppMenuAnchor(null)}
                anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
                transformOrigin={{ vertical: 'top', horizontal: 'right' }}
              >
                <MenuItem
                  onClick={() => {
                    setAppMenuAnchor(null);
                    refresh();
                  }}
                >
                  刷新状态
                </MenuItem>
                <MenuItem
                  onClick={() => {
                    setAppMenuAnchor(null);
                    setAppearanceOpen(true);
                  }}
                >
                  外观设置
                </MenuItem>
              </Menu>
            </>
          ) : (
            <>
              {!isSetup && (
                <IconButton
                  onClick={() => setNavOpen(true)}
                  aria-label="打开导航"
                  sx={{ display: { xs: 'inline-flex', md: 'none' }, ml: -0.5 }}
                >
                  <MenuIcon />
                </IconButton>
              )}
              <Brand />
              <Box sx={{ flexGrow: 1 }} />
              <PhaseDot phase={shell.phase} sx={{ mr: { xs: 0, sm: 1 } }} />
              {window.__CUBEDOCK_DEMO__ && (
                <Tooltip title="演示模式：数据只保存在当前页面，不会连接真实服务">
                  <Chip
                    size="small"
                    color="warning"
                    variant="outlined"
                    label="演示模式"
                    sx={{ display: { xs: 'none', sm: 'inline-flex' } }}
                  />
                </Tooltip>
              )}
              <Tooltip title="刷新">
                <IconButton onClick={refresh} disabled={refreshing} aria-label="刷新">
                  <Refresh />
                </IconButton>
              </Tooltip>
              <Tooltip title="外观设置">
                <IconButton aria-label="外观设置" onClick={() => setAppearanceOpen(true)}>
                  <Tune />
                </IconButton>
              </Tooltip>
              <Tooltip title="管理员">
                <IconButton aria-label="管理员菜单" onClick={event => setMenuAnchor(event.currentTarget)}>
                  <AccountCircle />
                </IconButton>
              </Tooltip>
              <Menu anchorEl={menuAnchor} open={!!menuAnchor} onClose={() => setMenuAnchor(null)}>
                <MenuItem
                  onClick={() => {
                    setMenuAnchor(null);
                    setPasswordOpen(true);
                  }}
                >
                  <Key fontSize="small" sx={{ mr: 1.2 }} />
                  修改管理密码
                </MenuItem>
                <MenuItem onClick={logoutAction}>
                  <Logout fontSize="small" sx={{ mr: 1.2 }} />
                  退出登录
                </MenuItem>
              </Menu>
            </>
          )}
        </Toolbar>
      </AppBar>

      <Box
        className={appMode ? 'cd-swipe-area' : undefined}
        sx={{
          display: 'flex',
          alignItems: 'flex-start',
          pl: appMode && wideApp ? '88px' : 0,
          flexGrow: appMode ? 1 : undefined,
          minHeight: 0,
          overflowY: appMode ? 'auto' : 'visible',
          overscrollBehavior: appMode ? 'contain' : undefined,
          WebkitOverflowScrolling: 'touch',
          pb: appMode ? (isSetup ? 'var(--cd-inset-bottom)' : 'calc(96px + var(--cd-inset-bottom))') : 0,
        }}
      >
        {!isSetup && !appMode && (
          <Box
            component="aside"
            className="cd-glass cd-sidebar"
            sx={{
              display: { xs: 'none', md: 'block' },
              width: 236,
              flexShrink: 0,
              position: 'sticky',
              top: 72,
              maxHeight: 'calc(100vh - 88px)',
              minHeight: 'calc(100vh - 88px)',
              overflowY: 'auto',
              ml: 1.5,
              my: 1,
              borderRadius: '20px',
            }}
          >
            <SidebarNav page={shellPage} onSelect={goPage} onOpenAccount={openAccount} />
          </Box>
        )}

        <Box
          ref={contentRef}
          component="main"
          id="cd-main-content"
          tabIndex={-1}
          className={cx('cd-main-content', appMode && 'cd-swipe-area')}
          sx={{ flexGrow: 1, minWidth: 0 }}
        >
          <Container maxWidth={isSetup ? 'md' : 'xl'} sx={{ py: { xs: 2.5, sm: 3.5, md: 3 } }}>
            {isSetup ? (
              <ConfigFormProvider>
                <SetupWizard onDone={finishSetup} />
              </ConfigFormProvider>
            ) : (
              <ConfigFormProvider>
                <Box
                  ref={stageRef}
                  data-testid="page-content"
                  data-slide-active={slide ? 'true' : undefined}
                  className={cx('cd-slide-stage', slide && 'cd-slide-stage-active')}
                  style={stageStyle}
                >
                  {renderPlane(
                    'rooms',
                    <RoomsPage
                      active={targetPage === 'rooms'}
                      masterDetail={masterDetail}
                      accountIndex={masterDetail ? accountIndex : null}
                      onOpenAccount={openAccount}
                      onOpenSetup={openSetup}
                      onOpenLogs={openLogs}
                      onOpenProfiles={openProfiles}
                      onOpenDiagnostics={openDiagnostics}
                    />,
                  )}
                  {renderPlane(
                    'profiles',
                    <ProfilesPanel active={targetPage === 'profiles'} onOpenComponentCenter={openComponents} />,
                  )}
                  {renderPlane(
                    'components',
                    <ComponentCenterPage active={targetPage === 'components'} onOpenProfiles={openProfiles} />,
                  )}
                  {renderPlane('console', <LogsPanel active={targetPage === 'console'} />)}
                  {renderPlane(
                    'diagnostics',
                    <DiagnosticsPanel
                      active={targetPage === 'diagnostics'}
                      onOpenProfiles={openProfiles}
                      onOpenRooms={openRooms}
                    />,
                  )}
                  {renderPlane('settings', <SettingsForm />)}
                  {renderPlane('more', <MorePanel onSelect={goPage} />)}
                  {accountPlaneIndices.map(idx =>
                    shell.accounts?.[idx]
                      ? renderPlane(
                          accountPlaneKey(idx),
                          <AccountDashboard
                            key={idx}
                            accountIndex={idx}
                            onBack={closeAccount}
                            onOpenProfiles={openProfiles}
                          />,
                        )
                      : null,
                  )}
                </Box>
              </ConfigFormProvider>
            )}
          </Container>

          {!appMode && (
            <Box component="footer" sx={{ py: 2, textAlign: 'center' }}>
              <Typography variant="caption" color="text.secondary">
                CubeDock 方块码头 · 网易本地联机 → 你的服务器
              </Typography>
            </Box>
          )}
        </Box>
      </Box>

      {!isSetup && !appMode && (
        <Drawer
          open={navOpen}
          onClose={() => setNavOpen(false)}
          aria-label="导航菜单"
          slotProps={{
            paper: {
              sx: {
                width: { xs: '86vw', sm: 300 },
                maxWidth: 320,
                pb: 'var(--cd-inset-bottom)',
              },
            },
          }}
        >
          <Toolbar>
            <Brand />
          </Toolbar>
          <SidebarNav page={shellPage} onSelect={selectFromDrawer} onOpenAccount={openFromDrawer} />
        </Drawer>
      )}

      {appMode && !isSetup && <MobileAppShell page={shellPage} onSelect={goPage} />}

      <ChangePasswordDialog open={passwordOpen} onClose={() => setPasswordOpen(false)} />
      <AppearanceDialog open={appearanceOpen} onClose={() => setAppearanceOpen(false)} />
    </Box>
  );
}
