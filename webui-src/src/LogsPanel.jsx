import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Box,
  Button,
  Chip,
  CircularProgress,
  FormControlLabel,
  IconButton,
  InputAdornment,
  MenuItem,
  Switch,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
  Tooltip,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { isAppMode } from './appMode.js';
import { ContentCopy, Delete, Download, Search, Send } from './ui/index.js';
import { copyText, downloadText, eventLevel, timestamp } from './util.js';
import { api, runConsole } from './api.js';
import { useToast } from './App.jsx';
import { eventsEqual, jsonEqual, refreshServer, useServerStatus } from './serverStore.js';

const maxTranscriptLines = 200;
const maxHistoryLines = 100;
const controlLabelSx = {
  mr: 0,
  '& .cd-fcl-label': { fontSize: { xs: 13, sm: 14 } },
};
const LEVEL_FILTERS = [
  ['all', '全部'],
  ['info', '信息'],
  ['warning', '警告'],
  ['error', '错误'],
];

function clockNow() {
  return new Date().toLocaleTimeString('zh-CN', { hour12: false });
}

const EMPTY_EVENTS = [];
const EMPTY_ACCOUNTS = [];

// highlightText wraps every case-insensitive occurrence of needle in a
// highlighted mark so the search term stands out in the log lines.
function highlightText(text, needle) {
  const value = String(text ?? '');
  if (!needle) return value;
  const lower = value.toLowerCase();
  const target = needle.toLowerCase();
  const parts = [];
  let start = 0;
  let index = lower.indexOf(target);
  while (index !== -1) {
    if (index > start) parts.push(value.slice(start, index));
    parts.push(
      <mark key={`${index}-${parts.length}`} className="cd-log-highlight">
        {value.slice(index, index + target.length)}
      </mark>,
    );
    start = index + target.length;
    index = lower.indexOf(target, start);
  }
  if (!parts.length) return value;
  if (start < value.length) parts.push(value.slice(start));
  return parts;
}

function LogsPanel({ roomFilter = null, embedded = false }) {
  const events = useServerStatus(status => status?.events || EMPTY_EVENTS, eventsEqual);
  // Room dashboards reuse this panel with roomFilter (1-based room number):
  // system events and that room's events only.
  const scopedEvents = useMemo(
    () => (roomFilter ? events.filter(event => !event.room || event.room === roomFilter) : events),
    [events, roomFilter],
  );
  const accounts = useServerStatus(status => status?.accounts || EMPTY_ACCOUNTS, jsonEqual);
  const debugEnabled = useServerStatus(status => !!status?.config?.debug);
  const appMode = isAppMode();
  const notify = useToast();
  const [query, setQuery] = useState('');
  const [showDebug, setShowDebug] = useState(debugEnabled);
  const [debugBusy, setDebugBusy] = useState(false);
  const [autoScroll, setAutoScroll] = useState(true);
  const [levelFilter, setLevelFilter] = useState('all');
  const [sourceFilter, setSourceFilter] = useState('all');
  const [roomPick, setRoomPick] = useState('all');
  const [clearedSeq, setClearedSeq] = useState(null);
  const [transcript, setTranscript] = useState([]);
  const [command, setCommand] = useState('');
  const [history, setHistory] = useState([]);
  const [busy, setBusy] = useState(false);
  const terminal = useRef(null);
  const input = useRef(null);
  const historyPos = useRef(-1);
  const draft = useRef('');
  const lineSeq = useRef(0);

  const sources = useMemo(
    () => [...new Set(scopedEvents.map(event => event.source || '系统'))].sort((a, b) => a.localeCompare(b, 'zh-CN')),
    [scopedEvents],
  );
  const roomOptions = useMemo(() => {
    let highest = accounts.length;
    scopedEvents.forEach(event => {
      if (event.room > highest) highest = event.room;
    });
    return Array.from({ length: highest }, (_, index) => {
      const number = index + 1;
      const account = accounts[index];
      const name = account?.name || account?.label || '';
      return { value: String(number), label: `房间 ${number}${name ? ` · ${name}` : ''}` };
    });
  }, [scopedEvents, accounts]);

  const merged = useMemo(() => {
    const server = scopedEvents.map((event, index) => ({
      ...event,
      key: `server-${event.time}-${index}`,
      time: event.time || '',
    }));
    const local = transcript.map(line => ({ ...line, key: line.id }));
    return [...server, ...local].sort((left, right) => left.time.localeCompare(right.time));
  }, [scopedEvents, transcript]);

  const filtered = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return merged.filter(event => {
      const isDebug = event.level === 'debug' || (event.message || '').startsWith('[DEBUG]');
      if (!showDebug && isDebug) return false;
      if (clearedSeq !== null && typeof event.seq === 'number' && event.seq <= clearedSeq) return false;
      if (levelFilter !== 'all' && eventLevel(event) !== levelFilter) return false;
      if (sourceFilter !== 'all' && (event.source || '系统') !== sourceFilter) return false;
      if (!embedded && roomPick !== 'all') {
        const room = event.room || 0;
        if (roomPick === 'system' ? room !== 0 : room !== Number(roomPick)) return false;
      }
      if (!needle) return true;
      return (
        (event.message || '').toLowerCase().includes(needle) ||
        (event.source || '').toLowerCase().includes(needle) ||
        event.time.includes(needle)
      );
    });
  }, [merged, query, showDebug, clearedSeq, levelFilter, sourceFilter, roomPick, embedded]);

  const lastVisibleKey = filtered.length ? filtered[filtered.length - 1].key : '';

  useEffect(() => {
    if (autoScroll && terminal.current) {
      terminal.current.scrollTop = terminal.current.scrollHeight;
    }
  }, [lastVisibleKey, autoScroll]);

  useEffect(() => {
    if (debugEnabled) setShowDebug(true);
  }, [debugEnabled]);

  const appendLines = lines => {
    setTranscript(current => {
      const next = [...current, ...lines];
      return next.length > maxTranscriptLines ? next.slice(next.length - maxTranscriptLines) : next;
    });
  };

  const localLine = (message, level = 'info') => {
    lineSeq.current += 1;
    return {
      id: `console-${lineSeq.current}`,
      time: clockNow(),
      source: '控制台',
      level,
      message,
    };
  };

  const submit = async () => {
    const line = command.trim();
    if (!line || busy) return;
    appendLines([localLine(`❯ ${line}`)]);
    setHistory(current => {
      const next = [...current, line];
      return next.length > maxHistoryLines ? next.slice(next.length - maxHistoryLines) : next;
    });
    historyPos.current = -1;
    draft.current = '';
    setCommand('');
    setBusy(true);
    try {
      const result = await runConsole(line);
      const output = result?.output?.length ? result.output : ['（无输出）'];
      appendLines(output.map(text => localLine(text)));
    } catch (failure) {
      appendLines([localLine(`错误：${failure.message || '命令执行失败'}`, 'error')]);
    } finally {
      setBusy(false);
      input.current?.focus();
    }
  };

  const keyDown = event => {
    if (event.key === 'Enter') {
      if (event.nativeEvent?.isComposing) return;
      event.preventDefault();
      submit();
      return;
    }
    if (event.key === 'ArrowUp') {
      if (!history.length) return;
      event.preventDefault();
      if (historyPos.current === -1) {
        draft.current = command;
        historyPos.current = history.length - 1;
      } else {
        historyPos.current = Math.max(0, historyPos.current - 1);
      }
      setCommand(history[historyPos.current]);
      return;
    }
    if (event.key === 'ArrowDown') {
      if (historyPos.current === -1) return;
      event.preventDefault();
      if (historyPos.current < history.length - 1) {
        historyPos.current += 1;
        setCommand(history[historyPos.current]);
      } else {
        historyPos.current = -1;
        setCommand(draft.current);
      }
    }
  };

  const changeCommand = event => {
    setCommand(event.target.value);
    if (historyPos.current !== -1) {
      historyPos.current = -1;
      draft.current = event.target.value;
    }
  };

  const toggleDebug = async enabled => {
    setDebugBusy(true);
    try {
      await api('debug', { enabled });
      notify(enabled ? 'Debug 详细日志已开启' : 'Debug 详细日志已关闭', 'success');
      await refreshServer();
    } catch (failure) {
      notify(failure.message || '切换 Debug 失败', 'error');
    } finally {
      setDebugBusy(false);
    }
  };

  // Clearing the view records the newest server event sequence as a watermark
  // and drops the local console transcript: only events after this point are
  // shown (the server ring keeps its history; 恢复 brings it back).
  const clearView = () => {
    let latest = null;
    scopedEvents.forEach(event => {
      if (typeof event.seq === 'number' && (latest === null || event.seq > latest)) latest = event.seq;
    });
    setClearedSeq(latest);
    setTranscript([]);
  };

  const copyLine = async line => {
    try {
      await copyText(line);
      notify('日志行已复制', 'success');
    } catch (failure) {
      notify(failure.message || '复制失败', 'error');
    }
  };

  const download = () => {
    if (!filtered.length) {
      notify('当前筛选结果没有日志可导出', 'warning');
      return;
    }
    const text = filtered.map(event => `${event.time} [${event.source || '系统'}] ${event.message}`).join('\n');
    downloadText(`cubedock-logs-${timestamp()}.txt`, text);
    notify('当前筛选日志已导出', 'success');
  };

  const color = level => {
    if (level === 'error') return 'var(--cd-terminal-error)';
    if (level === 'debug') return 'var(--cd-terminal-debug)';
    if (level === 'warning') return 'var(--cd-terminal-warning)';
    return 'var(--cd-terminal-text)';
  };

  const sourceColor = source => {
    if (source === '控制台') return 'var(--cd-terminal-source-console)';
    if (source?.startsWith('房间')) return 'var(--cd-terminal-warning)';
    if (source === '网易登录') return 'var(--cd-terminal-source-console)';
    if (source === '账号') return 'var(--cd-terminal-source-account)';
    if (source === '游戏') return 'var(--cd-terminal-warning)';
    if (source === '管理员') return 'var(--cd-terminal-error)';
    return 'var(--cd-terminal-source-default)';
  };

  const needle = query.trim();

  return (
    <Stack spacing={2}>
      <Stack spacing={1.2}>
        <TextField
          size="small"
          placeholder="搜索日志"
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
        <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
          {!embedded && roomOptions.length > 0 && (
            <TextField
              select
              size="small"
              label="房间"
              value={roomPick}
              onChange={event => setRoomPick(event.target.value)}
              sx={{ minWidth: 132 }}
            >
              <MenuItem value="all">全部房间</MenuItem>
              <MenuItem value="system">仅系统</MenuItem>
              {roomOptions.map(option => (
                <MenuItem key={option.value} value={option.value}>
                  {option.label}
                </MenuItem>
              ))}
            </TextField>
          )}
          <ToggleButtonGroup
            exclusive
            size="small"
            aria-label="日志级别"
            value={levelFilter}
            onChange={(_, value) => {
              if (value !== null) setLevelFilter(value);
            }}
          >
            {LEVEL_FILTERS.map(([value, label]) => (
              <ToggleButton key={value} value={value}>
                {label}
              </ToggleButton>
            ))}
          </ToggleButtonGroup>
          <TextField
            select
            size="small"
            label="来源"
            value={sourceFilter}
            onChange={event => setSourceFilter(event.target.value)}
            sx={{ minWidth: 120 }}
          >
            <MenuItem value="all">全部来源</MenuItem>
            {sources.map(source => (
              <MenuItem key={source} value={source}>
                {source}
              </MenuItem>
            ))}
          </TextField>
        </Stack>
        <Stack direction="row" spacing={{ xs: 0.8, sm: 1.5 }} alignItems="center" flexWrap="wrap" useFlexGap>
          {!embedded && (
            <FormControlLabel
              sx={controlLabelSx}
              control={
                <Switch
                  checked={debugEnabled}
                  disabled={debugBusy}
                  onChange={event => toggleDebug(event.target.checked)}
                />
              }
              label="Debug 详细日志"
            />
          )}
          <FormControlLabel
            sx={controlLabelSx}
            control={<Switch checked={showDebug} onChange={event => setShowDebug(event.target.checked)} />}
            label="显示 Debug 行"
          />
          <FormControlLabel
            sx={controlLabelSx}
            control={<Switch checked={autoScroll} onChange={event => setAutoScroll(event.target.checked)} />}
            label="自动滚动"
          />
          <Button variant="outlined" startIcon={<Download />} onClick={download}>
            导出日志
          </Button>
          <Button variant="outlined" startIcon={<Delete />} onClick={clearView} disabled={!merged.length}>
            清屏
          </Button>
        </Stack>
      </Stack>

      <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
        <Chip size="small" label={`最近 ${merged.length} 条`} />
        <Chip size="small" variant="outlined" label={`当前显示 ${filtered.length} 条`} />
        {clearedSeq !== null && (
          <>
            <Chip size="small" variant="outlined" label="已清屏（只显示之后的新日志）" />
            <Button size="small" onClick={() => setClearedSeq(null)}>
              恢复
            </Button>
          </>
        )}
        {!embedded && (
          <Typography variant="caption" color="text.secondary">
            日志文件：logs/cubedock.log
          </Typography>
        )}
      </Stack>
      {!appMode && (
        <Typography variant="caption" color="text.secondary">
          “Debug 详细日志”立即生效；“显示 Debug 行”只控制当前视图。玩家加入/离开默认显示。
        </Typography>
      )}

      <Box
        sx={{
          bgcolor: 'var(--cd-terminal-bg)',
          color: 'var(--cd-terminal-text)',
          borderRadius: appMode ? 0 : 3,
          border: appMode ? 0 : '1px solid',
          borderColor: 'divider',
          overflow: 'hidden',
          mx: appMode ? -2 : 0,
        }}
      >
        <Box
          ref={terminal}
          sx={{
            p: appMode ? 1.5 : 2,
            minHeight: appMode ? 220 : 360,
            maxHeight: appMode ? 'max(220px, calc(100dvh - 360px))' : { xs: '55vh', md: 540 },
            overflow: 'auto',
            fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
            fontSize: appMode ? 13 : 12.5,
            lineHeight: appMode ? 1.6 : 1.75,
            whiteSpace: 'pre-wrap',
            wordBreak: 'break-word',
          }}
        >
          {filtered.length === 0 ? (
            <Box sx={{ py: 8, textAlign: 'center', color: 'var(--cd-terminal-muted)' }}>暂无匹配日志</Box>
          ) : (
            filtered.map((event, index) => {
              const level = eventLevel(event);
              const source = event.source || '系统';
              const echo = source === '控制台' && (event.message || '').startsWith('❯');
              const line = `${event.time} [${source}] ${event.message}`;
              return (
                <Box
                  key={event.key || `${event.time}-${index}`}
                  className="cd-log-line"
                  sx={{ display: 'flex', gap: 1.1, alignItems: 'flex-start' }}
                >
                  <Box component="span" sx={{ color: 'var(--cd-terminal-time)', flex: '0 0 auto' }}>
                    {event.time}
                  </Box>
                  <Box
                    component="span"
                    sx={{
                      color: sourceColor(source),
                      flex: '0 0 auto',
                      minWidth: 64,
                      fontWeight: 700,
                    }}
                  >
                    [{source}]
                  </Box>
                  <Box
                    component="span"
                    sx={{ color: echo ? 'var(--cd-terminal-echo)' : color(level), flexGrow: 1, minWidth: 0 }}
                  >
                    {highlightText(event.message || '', needle)}
                  </Box>
                  <Tooltip title="复制此行">
                    <IconButton
                      size="small"
                      aria-label="复制此行"
                      onClick={() => copyLine(line)}
                      sx={{
                        p: 0.25,
                        flex: '0 0 auto',
                        color: 'var(--cd-terminal-muted)',
                        opacity: 0.7,
                        '&:hover': { opacity: 1, color: 'var(--cd-terminal-text)' },
                      }}
                    >
                      <ContentCopy sx={{ fontSize: 14 }} />
                    </IconButton>
                  </Tooltip>
                </Box>
              );
            })
          )}
        </Box>
        {!embedded && (
          <Box
            sx={{
              display: 'flex',
              alignItems: 'center',
              gap: 1,
              px: 1.4,
              py: 1,
              borderTop: '1px solid',
              borderColor: 'divider',
            }}
          >
            <Box component="span" sx={{ color: 'var(--cd-terminal-echo)', fontFamily: 'monospace', fontWeight: 800 }}>
              ❯
            </Box>
            <TextField
              size="small"
              fullWidth
              value={command}
              onChange={changeCommand}
              onKeyDown={keyDown}
              disabled={busy}
              placeholder="输入命令，help 查看帮助"
              autoComplete="off"
              variant="standard"
              slotProps={{
                htmlInput: { ref: input },
                input: {
                  disableUnderline: true,
                  sx: { fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace', fontSize: 13 },
                },
              }}
            />
            {busy && <CircularProgress size={16} />}
            <IconButton color="primary" onClick={submit} disabled={busy || !command.trim()} size="small">
              <Send fontSize="small" />
            </IconButton>
          </Box>
        )}
      </Box>
      {!embedded && (
        <Typography variant="caption" color="text.secondary">
          输入 help 查看命令 · ↑/↓ 历史 · Enter 执行。命令输出仅保留在当前页面会话中。
        </Typography>
      )}
    </Stack>
  );
}

export default React.memo(LogsPanel);
