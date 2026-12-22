import React, { useCallback, useEffect, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import {
  Alert,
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
import {
  AccountCircle,
  ArrowBack,
  DarkMode,
  HideImage,
  Key,
  LightMode,
  Logout,
  MenuIcon,
  MoreVert,
  Refresh,
  Tune,
  Wallpaper,
  WarningAmber,
} from './ui/index.js';
import { getStatus, logout } from './api.js';
import { getStored, setStored } from './util.js';
import PhaseDot from './StatusDot.jsx';
import AccountDashboard from './AccountDashboard.jsx';
import AccountsPanel from './AccountsPanel.jsx';
import ChangePasswordDialog from './ChangePasswordDialog.jsx';
import DiagnosticsPanel from './DiagnosticsPanel.jsx';
import FaqPanel from './FaqPanel.jsx';
import LogsPanel from './LogsPanel.jsx';
import Overview from './Overview.jsx';
import MobileHome from './MobileHome.jsx';
import ProfilesPanel from './ProfilesPanel.jsx';
import ComponentCenterPage from './ComponentCenterPage.jsx';
import SettingsForm from './SettingsForm.jsx';
import SetupWizard from './SetupWizard.jsx';
import SidebarNav from './SidebarNav.jsx';
import MobileAppShell from './MobileAppShell.jsx';
import MorePanel from './MorePanel.jsx';
import { isAppMode } from './appMode.js';
import { ConfigFormProvider } from './configForm.jsx';
import { useAppearance } from './appearance.js';
import AppearanceDialog from './AppearanceSettings.jsx';

function viewTransitionsEnabled(appMode, animations = true) {
  return (
    animations &&
    !appMode &&
    typeof document !== 'undefined' &&
    typeof document.startViewTransition === 'function' &&
    !(typeof window !== 'undefined' && window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
  );
}

const DESKTOP_PAGE_ORDER = ['home', 'accounts', 'profiles', 'components', 'console', 'diagnostics', 'settings', 'faq'];
const MOBILE_MAIN_ORDER = ['home', 'accounts', 'console', 'more'];
const SUB_PAGES = ['profiles', 'components', 'diagnostics', 'settings', 'faq'];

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

const APP_TITLES = {
  home: '主页',
  accounts: '账号',
  profiles: '配置方案',
  components: '组件中心',
  console: '日志',
  diagnostics: '诊断',
  settings: '全局设置',
  faq: '常见问题',
  more: '更多',
};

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
          boxShadow: '0 8px 24px rgba(198,180,255,.35)',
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

export default function ConsoleView({ mode, toggleMode, background, toggleBackground }) {
  const [status, setStatus] = useState(null);
  const [error, setError] = useState('');
  const [page, setPage] = useState('home');
  const [accountIndex, setAccountIndex] = useState(null);
  const [navOpen, setNavOpen] = useState(false);
  const [menuAnchor, setMenuAnchor] = useState(null);
  const [passwordOpen, setPasswordOpen] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [setupActive, setSetupActive] = useState(false);
  const [autoRefresh, setAutoRefresh] = useState(true);
  const [appMenuAnchor, setAppMenuAnchor] = useState(null);
  const [pageMotion, setPageMotion] = useState(false);
  const [motionDir, setMotionDir] = useState('down');
  const [appearanceOpen, setAppearanceOpen] = useState(false);
  const contentRef = useRef(null);
  const contentReady = Boolean(status);
  const appMode = isAppMode();
  const appearance = useAppearance();
  const animations = appearance.animations !== false;
  const wideApp = useMediaQuery(theme => theme.breakpoints.up('sm'));
  const isSetup = setupActive;
  const canViewTransition = viewTransitionsEnabled(appMode, animations);

  const runTransition = useCallback(
    (apply, dir = 'down') => {
      if (!canViewTransition) {
        apply();
        return;
      }
      document.documentElement.dataset.navDir = dir;
      document.startViewTransition(() => {
        flushSync(apply);
      });
    },
    [canViewTransition],
  );

  const goPage = useCallback(
    (key, dirOverride) => {
      const dir = dirOverride || (accountIndex !== null && key === page ? 'up' : directionForPage(page, key, appMode));
      runTransition(() => {
        setAccountIndex(null);
        setPage(key);
        setMotionDir(dir);
      }, dir);
    },
    [accountIndex, appMode, page, runTransition],
  );

  const openAccount = useCallback(
    index => {
      runTransition(() => {
        setAccountIndex(index);
        setMotionDir('down');
      }, 'down');
    },
    [runTransition],
  );

  const closeAccount = useCallback(() => {
    runTransition(() => {
      setAccountIndex(null);
      setMotionDir('up');
    }, 'up');
  }, [runTransition]);

  useEffect(() => {
    if (!animations || canViewTransition) return undefined;
    setPageMotion(false);
    const raf = requestAnimationFrame(() => setPageMotion(true));
    const timer = setTimeout(() => setPageMotion(false), 700);
    return () => {
      cancelAnimationFrame(raf);
      clearTimeout(timer);
    };
  }, [page, accountIndex, appMode, canViewTransition, animations, motionDir]);

  const motionClass = pageMotion
    ? cx(
        'cubedock-page-motion',
        appMode ? motionDir === 'up' && 'cubedock-page-motion-back' : `cdp-vertical-${motionDir}`,
      )
    : undefined;
  const subviewMotionClass = canViewTransition
    ? undefined
    : cx('cubedock-page-motion', appMode ? null : 'cdp-vertical-down');

  // Mobile app horizontal swipe navigation. Native non-passive listeners are
  // required so horizontal moves can call preventDefault() and stop the
  // browser/WebView history-back gesture.
  useEffect(() => {
    if (!appMode) return undefined;
    const node = contentRef.current;
    if (!node) return undefined;
    const IGNORE =
      'input, textarea, select, [role="dialog"], .cd-modal-root, .cd-drawer-root, .cd-menu-paper, .cd-tabs, .cd-table-wrap, .cd-slider, .cd-autocomplete';
    let start = null;
    const onStart = event => {
      start = null;
      if (isSetup || event.touches.length !== 1) return;
      const target = event.target;
      if (target?.closest?.(IGNORE)) return;
      const touch = event.touches[0];
      start = { x: touch.clientX, y: touch.clientY, time: Date.now(), horizontal: false };
    };
    const onMove = event => {
      if (!start) return;
      const touch = event.touches?.[0];
      if (!touch) return;
      const dx = touch.clientX - start.x;
      const dy = touch.clientY - start.y;
      if (!start.horizontal) {
        if (Math.abs(dx) > 9 && Math.abs(dx) > Math.abs(dy) * 1.1) {
          start.horizontal = true;
        } else if (Math.abs(dy) > 26 && Math.abs(dy) > Math.abs(dx) * 1.2) {
          // Clearly a vertical scroll: let the page scroll normally.
          start = null;
          return;
        }
      }
      if (start.horizontal && event.cancelable) event.preventDefault();
    };
    const onEnd = event => {
      const session = start;
      start = null;
      if (!session) return;
      const touch = event.changedTouches?.[0];
      if (!touch) return;
      const dx = touch.clientX - session.x;
      const dy = touch.clientY - session.y;
      const elapsed = Date.now() - session.time;
      if (elapsed > 900 || Math.abs(dx) < 56 || Math.abs(dx) < Math.abs(dy) * 1.35) return;
      if (event.cancelable) event.preventDefault();
      const forward = dx < 0;
      if (accountIndex !== null) {
        if (!forward) {
          window.CubeDockNative?.haptic?.();
          closeAccount();
        }
        return;
      }
      const sequence = MOBILE_MAIN_ORDER;
      if (sequence.includes(page)) {
        const index = sequence.indexOf(page);
        const next = index + (forward ? 1 : -1);
        if (next >= 0 && next < sequence.length) {
          window.CubeDockNative?.haptic?.();
          goPage(sequence[next], forward ? 'down' : 'up');
        }
        return;
      }
      if (SUB_PAGES.includes(page) && !forward) {
        window.CubeDockNative?.haptic?.();
        goPage('more', 'up');
      }
    };
    const onCancel = () => {
      start = null;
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
  }, [appMode, isSetup, accountIndex, page, closeAccount, goPage, contentReady]);

  useEffect(() => {
    if (typeof document === 'undefined') return undefined;
    window.cubedockHandleBack = () => {
      // Let the topmost overlay close. Dispatch on the modal element itself:
      // the overlay listens for Escape at document level.
      const overlay = document.querySelector('.cd-modal-root, .cd-drawer-root');
      if (overlay) {
        overlay.dispatchEvent(
          new KeyboardEvent('keydown', {
            key: 'Escape',
            code: 'Escape',
            keyCode: 27,
            which: 27,
            bubbles: true,
            cancelable: true,
          }),
        );
        return true;
      }
      if (accountIndex !== null) {
        closeAccount();
        return true;
      }
      if (page !== 'home') {
        goPage(SUB_PAGES.includes(page) ? 'more' : 'home', 'up');
        return true;
      }
      return false;
    };
    return () => {
      delete window.cubedockHandleBack;
    };
  }, [appMode, accountIndex, page, closeAccount, goPage]);

  const load = useCallback(async () => {
    try {
      const next = await getStatus();
      setStatus(next);
      setError('');
    } catch (failure) {
      if (failure.message !== '登录已过期，请重新登录') setError(failure.message || '读取状态失败');
    }
  }, []);

  useEffect(() => {
    if (!autoRefresh) return undefined;
    let active = true;
    let timer;
    const tick = async () => {
      await load();
      if (active) timer = setTimeout(tick, 2000);
    };
    tick();
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [load, autoRefresh]);

  useEffect(() => {
    if (accountIndex === null) setAutoRefresh(true);
  }, [accountIndex]);

  useEffect(() => {
    if (!status) return;
    const count = status.accounts?.length ?? 0;
    if (count === 0 && getStored('cubedock-setup-done') !== '1') {
      setSetupActive(true);
    }
  }, [status]);

  const refresh = async () => {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  };

  const logoutAction = async () => {
    setMenuAnchor(null);
    await logout();
    if (window.__CUBEDOCK_DEMO__) {
      window.location.reload();
      return;
    }
    window.location.replace('/login');
  };

  if (!status) {
    return (
      <Box sx={{ minHeight: '100vh' }}>
        <AppBar position="sticky" color="transparent" elevation={0}>
          <Toolbar>
            <Brand />
            <Box sx={{ flexGrow: 1 }} />
            {error && <Chip color="error" label="状态读取失败" />}
          </Toolbar>
        </AppBar>
        <Container maxWidth="sm" sx={{ py: 10 }}>
          {error ? (
            <Card>
              <CardContent>
                <Stack spacing={2} alignItems="center">
                  <WarningAmber color="error" sx={{ fontSize: 44 }} />
                  <Typography variant="h6">无法连接控制台</Typography>
                  <Typography color="text.secondary" textAlign="center">
                    {error}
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

  const openSetup = () => setSetupActive(true);
  const finishSetup = () => {
    setStored('cubedock-setup-done', '1');
    setSetupActive(false);
  };

  const account = accountIndex !== null ? status.accounts?.[accountIndex] : null;
  const appTitle = isSetup
    ? '初始设置'
    : accountIndex !== null
      ? account?.name || account?.label || `房间 ${accountIndex + 1}`
      : APP_TITLES[page] || 'CubeDock';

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
              <PhaseDot phase={status.phase} />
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
                <MenuItem
                  onClick={() => {
                    setAppMenuAnchor(null);
                    toggleMode();
                  }}
                >
                  {mode === 'dark' ? '切换浅色主题' : '切换深色主题'}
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
              <PhaseDot phase={status.phase} sx={{ mr: { xs: 0, sm: 1 } }} />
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
                <IconButton
                  onClick={refresh}
                  disabled={refreshing}
                  aria-label="刷新"
                  sx={{ display: { xs: 'none', sm: 'inline-flex' } }}
                >
                  <Refresh />
                </IconButton>
              </Tooltip>
              <Tooltip title="外观设置">
                <IconButton aria-label="外观设置" onClick={() => setAppearanceOpen(true)}>
                  <Tune />
                </IconButton>
              </Tooltip>
              <Tooltip title={background ? '隐藏星空背景' : '显示星空背景'}>
                <IconButton
                  onClick={toggleBackground}
                  color={background ? 'primary' : 'default'}
                  aria-label={background ? '隐藏星空背景' : '显示星空背景'}
                >
                  {background ? <Wallpaper /> : <HideImage />}
                </IconButton>
              </Tooltip>
              <Tooltip title={mode === 'dark' ? '切换浅色主题' : '切换深色主题'}>
                <IconButton onClick={toggleMode} aria-label={mode === 'dark' ? '切换浅色主题' : '切换深色主题'}>
                  {mode === 'dark' ? <LightMode /> : <DarkMode />}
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
            <SidebarNav
              page={accountIndex !== null ? 'account' : page}
              onSelect={goPage}
              onOpenAccount={openAccount}
              status={status}
            />
          </Box>
        )}

        <Box ref={contentRef} className={appMode ? 'cd-swipe-area' : undefined} sx={{ flexGrow: 1, minWidth: 0 }}>
          <Container
            maxWidth={isSetup ? 'md' : 'xl'}
            sx={{
              py: { xs: 2.5, sm: 4 },
              viewTransitionName: canViewTransition ? 'cd-content' : undefined,
            }}
          >
            {error && (
              <Alert severity="warning" sx={{ mb: 2 }} onClose={() => setError('')}>
                {error}
              </Alert>
            )}

            {isSetup ? (
              <ConfigFormProvider status={status} onChanged={refresh}>
                <Box className={subviewMotionClass}>
                  <SetupWizard status={status} onChanged={refresh} onDone={finishSetup} />
                </Box>
              </ConfigFormProvider>
            ) : (
              <ConfigFormProvider status={status} onChanged={refresh}>
                {accountIndex !== null && status.accounts?.[accountIndex] ? (
                  <Box key={accountIndex} className={subviewMotionClass}>
                    <AccountDashboard
                      status={status}
                      accountIndex={accountIndex}
                      onChanged={refresh}
                      autoRefresh={autoRefresh}
                      onAutoRefreshChange={setAutoRefresh}
                      onBack={closeAccount}
                      onOpenProfiles={() => goPage('profiles')}
                    />
                  </Box>
                ) : (
                  <Stack spacing={2.6} data-testid="page-content" className={motionClass}>
                    <Box hidden={page !== 'home'}>
                      {appMode ? (
                        <MobileHome
                          status={status}
                          onChanged={refresh}
                          onOpenSetup={openSetup}
                          onOpenAccount={openAccount}
                        />
                      ) : (
                        <Overview
                          status={status}
                          onChanged={refresh}
                          onOpenSetup={openSetup}
                          onOpenAccount={openAccount}
                        />
                      )}
                    </Box>
                    <Box hidden={page !== 'accounts'}>
                      <AccountsPanel
                        status={status}
                        active={page === 'accounts'}
                        onChanged={refresh}
                        onOpenDashboard={openAccount}
                      />
                    </Box>
                    <Box hidden={page !== 'profiles'}>
                      <ProfilesPanel
                        status={status}
                        active={page === 'profiles'}
                        onOpenComponentCenter={() => goPage('components')}
                      />
                    </Box>
                    <Box hidden={page !== 'components'}>
                      <ComponentCenterPage
                        status={status}
                        active={page === 'components'}
                        onOpenProfiles={() => goPage('profiles')}
                      />
                    </Box>
                    <Box hidden={page !== 'console'}>
                      <LogsPanel
                        events={status.events || []}
                        debugEnabled={!!status.config?.debug}
                        onDebugChanged={refresh}
                        active={page === 'console'}
                      />
                    </Box>
                    <Box hidden={page !== 'diagnostics'}>
                      <DiagnosticsPanel status={status} active={page === 'diagnostics'} onOpenSetup={openSetup} />
                    </Box>
                    <Box hidden={page !== 'faq'}>
                      <FaqPanel />
                    </Box>
                    <Box hidden={page !== 'settings'}>
                      <SettingsForm status={status} onChanged={refresh} />
                    </Box>
                    <Box hidden={page !== 'more'}>
                      <MorePanel onSelect={goPage} />
                    </Box>
                  </Stack>
                )}
              </ConfigFormProvider>
            )}
          </Container>

          {!appMode && (
            <Box component="footer" sx={{ py: 3, textAlign: 'center' }}>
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
          <SidebarNav
            page={accountIndex !== null ? 'account' : page}
            onSelect={key => {
              goPage(key);
              setNavOpen(false);
            }}
            onOpenAccount={index => {
              openAccount(index);
              setNavOpen(false);
            }}
            status={status}
          />
        </Drawer>
      )}

      {appMode && !isSetup && <MobileAppShell page={accountIndex !== null ? 'accounts' : page} onSelect={goPage} />}

      <ChangePasswordDialog open={passwordOpen} onClose={() => setPasswordOpen(false)} />
      <AppearanceDialog open={appearanceOpen} onClose={() => setAppearanceOpen(false)} />
    </Box>
  );
}
