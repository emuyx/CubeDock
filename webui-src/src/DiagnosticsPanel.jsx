import React, { useCallback, useEffect, useState } from 'react';
import { Alert, Box, Button, Card, CardContent, CircularProgress, Divider, Tab, TabPanel, Tabs } from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import {
  CheckCircleOutlined,
  ContentCopy,
  Download,
  ErrorOutlineOutlined,
  MonitorHeart,
  Refresh,
  RemoveCircleOutlineOutlined,
  SettingsSuggest,
  WarningAmber,
} from './ui/index.js';
import { getDiagnostics, getDiagnosticsBundle } from './api.js';
import { eventsEqual, useServerStatus } from './serverStore.js';
import { copyText, downloadText, getStored, setStored, timestamp } from './util.js';
import { useToast } from './App.jsx';
import { StatusDot } from './StatusDot.jsx';

const STATUS = {
  ok: { label: '通过', color: 'success', Icon: CheckCircleOutlined },
  warn: { label: '注意', color: 'warning', Icon: WarningAmber },
  fail: { label: '失败', color: 'error', Icon: ErrorOutlineOutlined },
  skip: { label: '跳过', color: 'default', Icon: RemoveCircleOutlineOutlined },
};

// The last diagnostics result is kept in localStorage so reopening the page
// (or reloading the console) still shows the previous run and when it ran.
const STORAGE_KEY = 'cubedock-diagnostics-last';

// CHECK_ACTIONS maps a diagnostic check to where its problem is handled. The
// upstream check may carry a per-profile suffix (upstream-<profile id>).
const CHECK_ACTIONS = {
  config: { label: '去配置方案', target: 'profiles' },
  mode: { label: '去配置方案', target: 'profiles' },
  upstream: { label: '去配置方案', target: 'profiles' },
  limbo: { label: '去配置方案', target: 'profiles' },
  packs: { label: '去配置方案', target: 'profiles' },
  accounts: { label: '去房间页', target: 'rooms' },
  locks: { label: '去房间页', target: 'rooms' },
};

function checkAction(check) {
  if (check.status !== 'warn' && check.status !== 'fail') return null;
  const id = String(check.id || '').startsWith('upstream') ? 'upstream' : check.id;
  return CHECK_ACTIONS[id] || null;
}

function readStoredDiagnostics() {
  try {
    const raw = getStored(STORAGE_KEY, '');
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    return parsed?.data && Array.isArray(parsed.data.checks) ? parsed.data : null;
  } catch {
    return null;
  }
}

function formatCheckedAt(value) {
  if (!value) return '';
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return String(value);
  return parsed.toLocaleString('zh-CN', { hour12: false });
}

function statusMeta(status) {
  return STATUS[status] || STATUS.skip;
}

function runtimeRows(runtime) {
  if (!runtime) return [];
  return [
    ['版本', `${runtime.version || 'dev'} (${runtime.commit || 'unknown'})`],
    ['运行环境', `${runtime.os || '—'} / ${runtime.arch || '—'} · ${runtime.go || '—'}`],
    ['数据目录', runtime.data_dir || '—'],
    ['控制台端口', runtime.web_port || '—'],
  ];
}

function InfoRow({ label, value }) {
  return (
    <Stack direction="row" spacing={1} sx={{ minWidth: 0 }}>
      <Typography variant="caption" color="text.secondary" sx={{ flexShrink: 0 }}>
        {label}
      </Typography>
      <Typography variant="caption" fontWeight={700} sx={{ wordBreak: 'break-all' }}>
        {value}
      </Typography>
    </Stack>
  );
}

function CheckRow({ check, action }) {
  const meta = statusMeta(check.status);
  const StatusIcon = meta.Icon;
  return (
    <Box
      sx={{
        display: 'flex',
        gap: 1.2,
        alignItems: 'flex-start',
        p: 1.2,
        borderRadius: 2,
        bgcolor: 'action.hover',
      }}
    >
      <StatusIcon color={meta.color} fontSize="small" sx={{ mt: 0.2 }} />
      <Box sx={{ minWidth: 0, flexGrow: 1 }}>
        <Stack direction="row" spacing={0.8} alignItems="center" flexWrap="wrap" useFlexGap>
          <Typography fontWeight={750}>{check.label}</Typography>
          <Typography variant="caption" color="text.secondary">
            {meta.label}
          </Typography>
        </Stack>
        {check.detail && (
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.4, wordBreak: 'break-all' }}>
            {check.detail}
          </Typography>
        )}
        {check.hint && (
          <Typography variant="caption" color="warning.main" display="block" sx={{ mt: 0.4 }}>
            {check.hint}
          </Typography>
        )}
        {action && <Box sx={{ mt: 0.8 }}>{action}</Box>}
      </Box>
    </Box>
  );
}

function groupChecks(checks = []) {
  const groups = [];
  const index = new Map();
  for (const check of checks) {
    const category = check.category || '其他';
    if (!index.has(category)) {
      index.set(category, { category, checks: [] });
      groups.push(index.get(category));
    }
    index.get(category).checks.push(check);
  }
  return groups;
}

const EMPTY_EVENTS = [];

function DiagnosticsPanel({ active, autoRun = false, onOpenSetup, onOpenProfiles, onOpenRooms }) {
  const notify = useToast();
  const recentEvents = useServerStatus(status => status?.events || EMPTY_EVENTS, eventsEqual);
  // The last run is restored from localStorage so the page still shows it
  // after a reload, together with when it ran.
  const [data, setData] = useState(() => readStoredDiagnostics());
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [tab, setTab] = useState('全部');
  const [bundleBusy, setBundleBusy] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const result = await getDiagnostics();
      setData(result);
      try {
        setStored(STORAGE_KEY, JSON.stringify({ saved_at: new Date().toISOString(), data: result }));
      } catch {
        // Storage may be unavailable or full; the result is still shown.
      }
    } catch (failure) {
      setError(failure.message || '运行诊断失败');
    } finally {
      setLoading(false);
    }
  }, []);

  // Opening the diagnostics page must not start a run by itself. The setup
  // wizard opts into autoRun because its preflight step is meant to execute
  // as soon as it is shown.
  useEffect(() => {
    if (active && autoRun) load();
  }, [active, autoRun, load]);

  const buildReport = () => {
    if (!data) return '';
    const lines = [
      'CubeDock 诊断报告',
      `生成时间: ${data.generated_at}`,
      ...runtimeRows(data.runtime).map(([label, value]) => `${label}: ${value}`),
      '',
    ];
    for (const group of groupChecks(data.checks)) {
      lines.push(`[${group.category}]`);
      for (const check of group.checks) {
        const meta = statusMeta(check.status);
        let line = `- [${meta.label}] ${check.label}`;
        if (check.detail) line += `：${check.detail}`;
        if (check.hint) line += `（${check.hint}）`;
        lines.push(line);
      }
      lines.push('');
    }
    const events = recentEvents.slice(-50);
    if (events.length) {
      lines.push('最近事件:');
      for (const event of events) {
        lines.push(`${event.time} [${event.source || '系统'}] ${event.message}`);
      }
    }
    return lines.join('\n');
  };

  const copyReport = async () => {
    try {
      await copyText(buildReport());
      notify('诊断报告已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const downloadReport = () => {
    downloadText(`cubedock-diagnostics-${timestamp()}.txt`, buildReport());
    notify('诊断报告已下载', 'success');
  };

  const downloadBundle = async () => {
    setBundleBusy(true);
    try {
      const blob = await getDiagnosticsBundle();
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `cubedock-diagnostics-${timestamp()}.zip`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 2000);
      notify('诊断包已下载（已脱敏）', 'success');
    } catch (failure) {
      notify(failure.message || '导出诊断包失败', 'error');
    } finally {
      setBundleBusy(false);
    }
  };

  const summary = data?.summary || {};
  const overall = summary.fail ? STATUS.fail : summary.warn ? STATUS.warn : STATUS.ok;
  const groups = data ? groupChecks(data.checks) : [];
  const categories = groups.map(group => group.category);
  const visibleGroups = tab === '全部' ? groups : groups.filter(group => group.category === tab);
  const activeTabIndex = tab === '全部' ? 0 : Math.max(0, categories.indexOf(tab) + 1);

  return (
    <Stack spacing={2.4}>
      <Card>
        <CardContent sx={{ p: { xs: 2.4, sm: 3.2 } }}>
          <Stack
            direction={{ xs: 'column', sm: 'row' }}
            spacing={2}
            justifyContent="space-between"
            alignItems={{ xs: 'stretch', sm: 'center' }}
          >
            <Box>
              <Stack direction="row" spacing={1} alignItems="center">
                <MonitorHeart color="primary" />
                <Typography variant="h6">运行诊断</Typography>
                {data && (
                  <Stack direction="row" spacing={0.6} alignItems="center">
                    <StatusDot color={overall.color} />
                    <Typography variant="caption" color="text.secondary">
                      {overall === STATUS.ok ? '全部通过' : overall.label}
                    </Typography>
                  </Stack>
                )}
              </Stack>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.6 }}>
                只读检查服务器、中转房间、资源包、账号与本地环境；不会登录网易账号，也不会返回登录凭证。
              </Typography>
            </Box>
            <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
              <Button
                variant="contained"
                startIcon={loading ? <CircularProgress size={16} color="inherit" /> : <Refresh />}
                onClick={load}
                disabled={loading}
              >
                {loading ? '检测中…' : data ? '重新检测' : '开始检测'}
              </Button>
              <Button variant="outlined" startIcon={<ContentCopy />} onClick={copyReport} disabled={!data}>
                复制报告
              </Button>
              <Button variant="outlined" startIcon={<Download />} onClick={downloadReport} disabled={!data}>
                下载报告
              </Button>
              <Button variant="outlined" startIcon={<Download />} onClick={downloadBundle} disabled={bundleBusy}>
                {bundleBusy ? '打包中…' : '导出诊断包'}
              </Button>
            </Stack>
          </Stack>

          {data && (
            <>
              <Divider sx={{ my: 2 }} />
              <Typography variant="caption" color="text.secondary">
                通过 {summary.ok || 0} · 注意 {summary.warn || 0} · 失败 {summary.fail || 0} · 跳过 {summary.skip || 0}
                {data.generated_at ? ` · 检测时间 ${formatCheckedAt(data.generated_at)}` : ''}
              </Typography>
              <Stack spacing={0.4} sx={{ mt: 1.6 }}>
                {runtimeRows(data.runtime).map(([label, value]) => (
                  <InfoRow key={label} label={label} value={value} />
                ))}
              </Stack>
              {categories.length > 0 && (
                <Tabs
                  id="diagnostics-tabs"
                  value={tab}
                  onChange={(_, value) => setTab(value)}
                  variant="scrollable"
                  allowScrollButtonsMobile
                  sx={{ mt: 2 }}
                >
                  <Tab label="全部" value="全部" />
                  {categories.map(category => (
                    <Tab key={category} label={category} value={category} />
                  ))}
                </Tabs>
              )}
            </>
          )}
        </CardContent>
      </Card>

      {error && (
        <Alert
          severity="error"
          action={
            <Button color="inherit" size="small" onClick={load}>
              重试
            </Button>
          }
        >
          {error}
        </Alert>
      )}

      {!data && loading && (
        <Box sx={{ py: 8, display: 'grid', placeItems: 'center' }}>
          <CircularProgress />
        </Box>
      )}

      {!data && !loading && !error && (
        <Card variant="outlined">
          <CardContent sx={{ py: 5, textAlign: 'center' }}>
            <Typography color="text.secondary">
              还没有运行检测。点击「开始检测」查看服务器、中转房间、资源包、账号与本地环境。
            </Typography>
          </CardContent>
        </Card>
      )}

      {data && (
        <TabPanel owner="diagnostics-tabs" index={activeTabIndex}>
          {visibleGroups.map(group => (
            <Card key={group.category}>
              <CardContent sx={{ p: { xs: 2, sm: 2.6 } }}>
                <Typography variant="subtitle1" fontWeight={800}>
                  {group.category}
                </Typography>
                <Divider sx={{ my: 1.2 }} />
                <Stack spacing={1}>
                  {group.checks.map(check => {
                    const mapped = checkAction(check);
                    const handler =
                      mapped?.target === 'profiles' ? onOpenProfiles : mapped?.target === 'rooms' ? onOpenRooms : null;
                    return (
                      <CheckRow
                        key={check.id}
                        check={check}
                        action={
                          mapped && handler ? (
                            <Button size="small" variant="outlined" onClick={handler}>
                              {mapped.label}
                            </Button>
                          ) : null
                        }
                      />
                    );
                  })}
                </Stack>
              </CardContent>
            </Card>
          ))}
        </TabPanel>
      )}

      {onOpenSetup && (
        <Card variant="outlined">
          <CardContent
            sx={{
              display: 'flex',
              flexDirection: { xs: 'column', sm: 'row' },
              justifyContent: 'space-between',
              alignItems: { xs: 'stretch', sm: 'center' },
              gap: 1.4,
            }}
          >
            <Typography variant="body2" color="text.secondary">
              新用户？可以重新打开首次设置向导，按步骤配置服务器、添加账号并预检。
            </Typography>
            <Button
              startIcon={<SettingsSuggest />}
              onClick={onOpenSetup}
              sx={{ flexShrink: 0, alignSelf: { xs: 'flex-start', sm: 'center' } }}
            >
              重新打开首次设置
            </Button>
          </CardContent>
        </Card>
      )}
    </Stack>
  );
}

export default React.memo(DiagnosticsPanel);
