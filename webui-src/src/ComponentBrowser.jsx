import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Avatar,
  Box,
  Button,
  FormControlLabel,
  LinearProgress,
  List,
  ListItem,
  ListItemAvatar,
  ListItemText,
  MenuItem,
  Switch,
  Tab,
  TabPanel,
  Tabs,
  TextField,
  ToggleButton,
  ToggleButtonGroup,
} from './ui/index.js';
import Stack from './Stack.jsx';
import Typography from './Typography.jsx';
import ComponentCard from './ComponentCard.jsx';
import ComponentDetailDialog from './ComponentDetailDialog.jsx';
import {
  claimComponent,
  getAccountComponents,
  getComponentDetails,
  getDeveloperComponents,
  searchComponents,
  searchDevelopers,
} from './api.js';
import { useConfirm, useToast } from './App.jsx';
import { isComponentFree } from './componentMeta.js';

export const MAX_ROOM_COMPONENTS = 8;
const PAGE_SIZE = 20;
const CARD_GRID = {
  display: 'grid',
  gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
  gap: 1,
  maxWidth: 760,
  alignItems: 'start',
};
const TYPE_TOGGLE_SX = { '& .cd-toggle': { borderRadius: 0 } };

const accountLabel = (account, index) =>
  `账号 ${index + 1}${account?.name ? ` · ${account.name}` : account?.label ? ` · ${account.label}` : ''}`;

const appendUnique = (current, next, key = 'item_id') => {
  const seen = new Set(current.map(entry => String(entry[key])));
  return [...current, ...next.filter(entry => !seen.has(String(entry[key])))];
};

const typeMatches = (component, type) => type === 0 || component.first_type === type;
const freeMatches = (component, freeOnly) => !freeOnly || isComponentFree(component);

function LoadMore({ onLoad, disabled }) {
  const ref = useRef(null);
  const callback = useRef(onLoad);
  useEffect(() => {
    callback.current = onLoad;
  }, [onLoad]);
  useEffect(() => {
    const node = ref.current;
    if (!node || disabled) return undefined;
    const observer = new IntersectionObserver(
      entries => {
        if (entries[0].isIntersecting) callback.current?.();
      },
      { rootMargin: '0px' },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, [disabled]);
  return <Box ref={ref} sx={{ height: 1 }} />;
}

// ComponentBrowser is shared by the standalone component-center page. The
// selected account only supplies the signed session and the "owned" list;
// adding to a room never requires ownership.
export default function ComponentBrowser({
  active = true,
  accounts = [],
  accountIndex = 0,
  onAccountChange,
  profiles = [],
  disabledProfileIDs = [],
  onAddToProfile,
}) {
  const notify = useToast();
  const confirm = useConfirm();
  const safeIndex = Math.min(Math.max(accountIndex, 0), Math.max(accounts.length - 1, 0));

  const [tab, setTab] = useState(0);
  const [freeOnly, setFreeOnly] = useState(false);
  const [keyword, setKeyword] = useState('');
  const [kind, setKind] = useState(3);
  const [results, setResults] = useState([]);
  const [total, setTotal] = useState(0);
  const [exact, setExact] = useState(false);
  const [loading, setLoading] = useState(false);
  const [searchError, setSearchError] = useState('');

  const [owned, setOwned] = useState([]);
  const [ownedLoading, setOwnedLoading] = useState(false);
  const [ownedError, setOwnedError] = useState('');
  const [ownedType, setOwnedType] = useState(0);

  const [devKeyword, setDevKeyword] = useState('');
  const [developers, setDevelopers] = useState([]);
  const [devTotal, setDevTotal] = useState(0);
  const [devLoading, setDevLoading] = useState(false);
  const [devError, setDevError] = useState('');
  const [activeDeveloper, setActiveDeveloper] = useState(null);
  const [devComponents, setDevComponents] = useState([]);
  const [devCompTotal, setDevCompTotal] = useState(0);
  const [devCompLoading, setDevCompLoading] = useState(false);
  const [devCompError, setDevCompError] = useState('');
  const [devType, setDevType] = useState(0);

  const [claiming, setClaiming] = useState('');
  const [detail, setDetail] = useState(null);
  const [loaded, setLoaded] = useState([]);
  const [loadedLoading, setLoadedLoading] = useState(false);
  const [loadedError, setLoadedError] = useState('');
  const [pull, setPull] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const wrapRef = useRef(null);
  const startYRef = useRef(null);

  // 「已装载」 mirrors the official mod-management vocabulary: the room
  // components loaded by the profiles (item_ids), one card per component with
  // the profiles that include it.
  const loadedKey = useMemo(() => {
    const ids = new Set();
    profiles.forEach(profile => (profile.item_ids || []).map(String).forEach(id => ids.add(id)));
    return [...ids].join(',');
  }, [profiles]);

  useEffect(() => {
    const ids = loadedKey ? loadedKey.split(',') : [];
    if (!ids.length) {
      setLoaded([]);
      setLoadedError('');
      setLoadedLoading(false);
      return undefined;
    }
    const fallback = ids.map(id => ({ item_id: id, free: false }));
    if (!accounts.length) {
      // Without a signed session the ids are still listed, just without names.
      setLoaded(fallback);
      setLoadedError('');
      setLoadedLoading(false);
      return undefined;
    }
    let cancelled = false;
    setLoadedLoading(true);
    setLoadedError('');
    getComponentDetails(safeIndex, ids)
      .then(result => {
        if (cancelled) return;
        const byID = new Map((result.components || []).map(component => [String(component.item_id), component]));
        setLoaded(ids.map(id => ({ ...(byID.get(id) || {}), item_id: id })));
      })
      .catch(failure => {
        if (cancelled) return;
        setLoadedError(failure.message || '读取已装载组件详情失败');
        setLoaded(fallback);
      })
      .finally(() => {
        if (!cancelled) setLoadedLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [loadedKey, safeIndex, accounts.length]);

  const ownedIds = useMemo(() => new Set(owned.map(component => String(component.item_id))), [owned]);
  const profileNamesByItem = useMemo(() => {
    const map = new Map();
    profiles.forEach(profile => {
      (profile.item_ids || []).map(String).forEach(id => {
        const names = map.get(id) || [];
        if (!names.includes(profile.name)) names.push(profile.name);
        map.set(id, names);
      });
    });
    return map;
  }, [profiles]);
  const namesFor = useCallback(
    component => (component ? profileNamesByItem.get(String(component.item_id)) || [] : []),
    [profileNamesByItem],
  );

  const enrich = useCallback(
    async (list, force = false) => {
      // Owned/developer list APIs omit component codes, developer names and
      // images; the detail endpoint has them. Search results usually carry the
      // metadata already, so only fill entries with gaps there.
      const targets = force
        ? list
        : list.filter(
            component =>
              !component.icon_url || !component.developer || (!component.normal_number && !component.vanity_number),
          );
      const ids = [...new Set(targets.map(component => String(component.item_id)))];
      if (!ids.length) return list;
      const batches = [];
      for (let index = 0; index < ids.length; index += 50) {
        batches.push(ids.slice(index, index + 50));
      }
      try {
        const results = await Promise.all(batches.map(batch => getComponentDetails(safeIndex, batch)));
        const byID = new Map();
        results.forEach(result => {
          (result.components || []).forEach(component => byID.set(String(component.item_id), component));
        });
        return list.map(component => {
          const resolved = byID.get(String(component.item_id));
          if (!resolved) return component;
          const points = component.points || resolved.points || 0;
          const diamond = component.diamond || resolved.diamond || 0;
          return {
            ...component,
            name: component.name || resolved.name,
            developer: component.developer || resolved.developer,
            normal_number: component.normal_number || resolved.normal_number,
            vanity_number: component.vanity_number || resolved.vanity_number,
            points,
            diamond,
            free: points === 0 && diamond === 0,
            first_type: component.first_type || resolved.first_type,
            second_type: component.second_type || resolved.second_type,
            size: component.size || resolved.size,
            icon_url: component.icon_url || resolved.icon_url,
            images: component.images && component.images.length ? component.images : resolved.images,
          };
        });
      } catch {
        return list;
      }
    },
    [safeIndex],
  );

  const fetchOwned = useCallback(async () => {
    const result = await getAccountComponents(safeIndex);
    return enrich(result.components || [], true);
  }, [safeIndex, enrich]);

  useEffect(() => {
    if (!active || !accounts.length) {
      setOwnedLoading(false);
      return undefined;
    }
    let cancelled = false;
    setOwnedLoading(true);
    setOwnedError('');
    fetchOwned()
      .then(list => {
        if (!cancelled) setOwned(list);
      })
      .catch(failure => {
        if (!cancelled) setOwnedError(failure.message || '读取已拥有组件失败');
      })
      .finally(() => {
        if (!cancelled) setOwnedLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [active, accounts.length, fetchOwned]);

  const searchSeqRef = useRef(0);
  const devSearchSeqRef = useRef(0);
  const devCompSeqRef = useRef(0);

  const runSearch = async append => {
    if (!accounts.length) return;
    const query = keyword.trim();
    if (!query && !kind) {
      setSearchError('请输入关键词、组件 ID 或组件码');
      return;
    }
    const seq = ++searchSeqRef.current;
    setLoading(true);
    setSearchError('');
    try {
      const result = await searchComponents(safeIndex, {
        keyword: query,
        firstType: kind,
        offset: append ? results.length : 0,
        length: PAGE_SIZE,
      });
      const list = await enrich(result.components || []);
      if (searchSeqRef.current !== seq) return;
      setResults(current => (append ? appendUnique(current, list) : list));
      setTotal(Number(result.total) || 0);
      setExact(!!result.exact);
    } catch (failure) {
      if (searchSeqRef.current === seq) setSearchError(failure.message || '搜索组件失败');
    } finally {
      if (searchSeqRef.current === seq) setLoading(false);
    }
  };

  const runDeveloperSearch = async append => {
    if (!accounts.length) return;
    if (!devKeyword.trim()) {
      setDevError('请输入开发者关键词');
      return;
    }
    const seq = ++devSearchSeqRef.current;
    setDevLoading(true);
    setDevError('');
    setActiveDeveloper(null);
    try {
      const result = await searchDevelopers(safeIndex, {
        keyword: devKeyword.trim(),
        offset: append ? developers.length : 0,
      });
      if (devSearchSeqRef.current !== seq) return;
      const next = result.developers || [];
      setDevelopers(current => (append ? appendUnique(current, next, 'developer_id') : next));
      setDevTotal(Number(result.total) || 0);
    } catch (failure) {
      if (devSearchSeqRef.current === seq) setDevError(failure.message || '搜索开发者失败');
    } finally {
      if (devSearchSeqRef.current === seq) setDevLoading(false);
    }
  };

  const loadDeveloper = async (developer, append = false) => {
    if (!developer) return;
    if (!append) setActiveDeveloper(developer);
    const seq = ++devCompSeqRef.current;
    setDevCompLoading(true);
    setDevCompError('');
    try {
      const result = await getDeveloperComponents(safeIndex, {
        developerId: developer.developer_id,
        offset: append ? devComponents.length : 0,
        length: PAGE_SIZE,
      });
      const list = await enrich(result.components || [], true);
      if (devCompSeqRef.current !== seq) return;
      setDevComponents(current => (append ? appendUnique(current, list) : list));
      setDevCompTotal(Number(result.total) || 0);
    } catch (failure) {
      if (devCompSeqRef.current === seq) setDevCompError(failure.message || '读取开发者组件失败');
    } finally {
      if (devCompSeqRef.current === seq) setDevCompLoading(false);
    }
  };

  const openDeveloperByName = async name => {
    if (!accounts.length || !name) return;
    setTab(3);
    setActiveDeveloper(null);
    setDevKeyword(name);
    setDevError('');
    setDevCompError('');
    setDevLoading(true);
    try {
      const result = await searchDevelopers(safeIndex, { keyword: name });
      const list = result.developers || [];
      setDevelopers(list);
      setDevTotal(Number(result.total) || 0);
      const match = list.find(developer => developer.name === name) || list[0];
      if (match) await loadDeveloper(match);
    } catch (failure) {
      setDevError(failure.message || '搜索开发者失败');
    } finally {
      setDevLoading(false);
    }
  };

  const claim = async component => {
    const id = String(component.item_id);
    const account = accounts[safeIndex];
    const confirmed = await confirm({
      title: '免费领取组件',
      message: `使用「${accountLabel(account, safeIndex)}」领取「${component.name || id}」？仅限免费组件；领取会改变该账号的已拥有列表，不会自动加入房间。`,
      confirmLabel: '免费领取',
    });
    if (!confirmed) return;
    setClaiming(id);
    try {
      const result = await claimComponent(safeIndex, id, account);
      try {
        const list = await fetchOwned();
        setOwned(list);
      } catch {
        // The claim succeeded; the owned list will refresh on the next pull.
      }
      notify(
        result.claim?.confirmed ? '已领取，可在「已拥有」中快速加入' : '领取已提交，稍后刷新已拥有列表',
        result.claim?.confirmed ? 'success' : 'info',
      );
    } catch (failure) {
      notify(failure.message || '领取组件失败', 'error');
    } finally {
      setClaiming('');
    }
  };

  const refreshCurrent = async () => {
    if (refreshing) return;
    setRefreshing(true);
    try {
      try {
        setOwned(await fetchOwned());
      } catch {
        // Keep the old owned list.
      }
      if (tab === 0 && (results.length > 0 || keyword.trim())) {
        await runSearch(false);
      } else if (tab === 3) {
        if (activeDeveloper) await loadDeveloper(activeDeveloper);
        else if (devKeyword.trim()) await runDeveloperSearch(false);
      }
    } finally {
      setRefreshing(false);
    }
  };

  const atScrollTop = () => {
    if (typeof window !== 'undefined' && window.scrollY > 0) return false;
    let node = wrapRef.current;
    while (node) {
      if (node.scrollTop > 0) return false;
      node = node.parentElement;
    }
    return true;
  };

  const onTouchStart = event => {
    startYRef.current = atScrollTop() ? event.touches[0].clientY : null;
  };
  const onTouchMove = event => {
    if (startYRef.current == null) return;
    const delta = event.touches[0].clientY - startYRef.current;
    if (delta > 0 && atScrollTop()) setPull(Math.min(delta, 80));
  };
  const onTouchEnd = () => {
    if (pull >= 50) refreshCurrent();
    startYRef.current = null;
    setPull(0);
  };

  const visibleResults = useMemo(
    () => results.filter(component => freeMatches(component, freeOnly)),
    [results, freeOnly],
  );
  const visibleOwned = useMemo(
    () => owned.filter(component => typeMatches(component, ownedType) && freeMatches(component, freeOnly)),
    [owned, ownedType, freeOnly],
  );
  const visibleDevComponents = useMemo(
    () => devComponents.filter(component => typeMatches(component, devType) && freeMatches(component, freeOnly)),
    [devComponents, devType, freeOnly],
  );

  const renderCards = list =>
    list.map(component => (
      <ComponentCard
        key={String(component.item_id)}
        component={component}
        profileNames={namesFor(component)}
        onOpen={setDetail}
        onOpenDeveloper={openDeveloperByName}
      />
    ));

  return (
    <Box
      ref={wrapRef}
      onTouchStart={onTouchStart}
      onTouchMove={onTouchMove}
      onTouchEnd={onTouchEnd}
      onTouchCancel={onTouchEnd}
    >
      {(pull > 0 || refreshing) && (
        <Box sx={{ textAlign: 'center', py: 0.6 }}>
          <Typography variant="caption" color="text.secondary">
            {refreshing ? '正在刷新…' : pull >= 50 ? '松开刷新' : '下拉刷新'}
          </Typography>
        </Box>
      )}
      <Stack spacing={1.6}>
        {!accounts.length && <Alert severity="warning">请先登录任意网易账号；组件中心查询需要账号会话。</Alert>}
        {accounts.length > 0 && (
          <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.2} alignItems={{ xs: 'stretch', sm: 'center' }}>
            <TextField
              select
              size="small"
              label="浏览 / 已拥有账号"
              value={String(safeIndex)}
              onChange={event => onAccountChange?.(Number(event.target.value))}
              helperText="仅用于组件中心请求和已拥有列表，不影响房间组件是否需要拥有"
              sx={{ flexGrow: 1 }}
            >
              {accounts.map((account, index) => (
                <MenuItem key={index} value={String(index)}>
                  {accountLabel(account, index)}
                </MenuItem>
              ))}
            </TextField>
            <FormControlLabel
              control={<Switch size="small" checked={freeOnly} onChange={event => setFreeOnly(event.target.checked)} />}
              label="只看免费"
            />
          </Stack>
        )}

        <Tabs id="component-tabs" value={tab} onChange={(_, value) => setTab(value)} variant="fullWidth">
          <Tab label="搜索" value={0} />
          <Tab label={`已拥有（${owned.length}）`} value={1} />
          <Tab label={`已装载（${loadedKey ? loadedKey.split(',').length : 0}）`} value={2} />
          <Tab label="开发者" value={3} />
        </Tabs>

        {tab === 0 && (
          <TabPanel owner="component-tabs" index={0}>
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.2} alignItems={{ xs: 'stretch', sm: 'center' }}>
              <TextField
                fullWidth
                size="small"
                label="关键词 / 组件 ID / 组件码"
                value={keyword}
                onChange={event => setKeyword(event.target.value)}
                onKeyDown={event => {
                  if (event.key === 'Enter') runSearch(false);
                }}
                placeholder="如：材质、PVP、0682359"
              />
              <ToggleButtonGroup
                exclusive
                size="small"
                value={kind}
                sx={TYPE_TOGGLE_SX}
                onChange={(_, value) => {
                  if (value !== null) setKind(value);
                }}
              >
                <ToggleButton value={3}>材质</ToggleButton>
                <ToggleButton value={2}>组件</ToggleButton>
              </ToggleButtonGroup>
              <Button variant="contained" onClick={() => runSearch(false)} disabled={loading || !accounts.length}>
                搜索
              </Button>
            </Stack>
            {searchError && <Alert severity="error">{searchError}</Alert>}
            {exact && (
              <Alert severity={visibleResults.length ? 'info' : 'warning'}>
                {visibleResults.length ? '已按组件 ID / 组件码精确匹配' : '未找到匹配的组件 ID / 组件码'}
              </Alert>
            )}
            {loading && <LinearProgress sx={{ borderRadius: 1 }} />}
            {!loading && results.length === 0 && !exact && (
              <Typography variant="body2" color="text.secondary">
                输入关键词、组件 ID 或组件码后搜索。
              </Typography>
            )}
            {visibleResults.length > 0 && (
              <>
                <Typography variant="caption" color="text.secondary">
                  {exact
                    ? `精确匹配 ${visibleResults.length} 个`
                    : `共 ${total} 个结果，已显示 ${visibleResults.length} 个`}
                </Typography>
                <Box sx={CARD_GRID}>{renderCards(visibleResults)}</Box>
                {results.length < total && !exact && <LoadMore onLoad={() => runSearch(true)} disabled={loading} />}
              </>
            )}
          </TabPanel>
        )}

        {tab === 1 && (
          <TabPanel owner="component-tabs" index={1}>
            <ToggleButtonGroup
              exclusive
              size="small"
              value={ownedType}
              sx={TYPE_TOGGLE_SX}
              onChange={(_, value) => {
                if (value !== null) setOwnedType(value);
              }}
            >
              <ToggleButton value={0}>全部</ToggleButton>
              <ToggleButton value={3}>材质</ToggleButton>
              <ToggleButton value={2}>组件</ToggleButton>
            </ToggleButtonGroup>
            {ownedError && <Alert severity="error">{ownedError}</Alert>}
            {ownedLoading && <LinearProgress sx={{ borderRadius: 1 }} />}
            {!ownedLoading && !ownedError && visibleOwned.length === 0 && (
              <Alert severity="warning">该筛选下暂无已拥有组件。</Alert>
            )}
            {visibleOwned.length > 0 && (
              <>
                <Typography variant="caption" color="text.secondary">
                  已显示 {visibleOwned.length} / {owned.length} 个
                </Typography>
                <Box sx={CARD_GRID}>{renderCards(visibleOwned)}</Box>
              </>
            )}
          </TabPanel>
        )}

        {tab === 2 && (
          <TabPanel owner="component-tabs" index={2}>
            <Typography variant="caption" color="text.secondary">
              已装载 = 各配置方案「房间组件」列表里的组件（item_ids）；保存方案并重启房间后生效。
            </Typography>
            {loadedError && <Alert severity="error">{loadedError}</Alert>}
            {loadedLoading && <LinearProgress sx={{ borderRadius: 1 }} />}
            {!loadedLoading && loaded.length === 0 && (
              <Alert severity="info">
                还没有方案装载组件：在组件卡片详情里点「加入配置方案」，或到「配置方案 → 房间 → 房间组件」设置。
              </Alert>
            )}
            {loaded.length > 0 && (
              <>
                <Typography variant="caption" color="text.secondary">
                  已装载 {loaded.length} 个组件
                </Typography>
                <Box sx={CARD_GRID}>{renderCards(loaded)}</Box>
              </>
            )}
          </TabPanel>
        )}

        {tab === 3 && (
          <TabPanel owner="component-tabs" index={3}>
            {activeDeveloper ? (
              <>
                <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap">
                  <Button
                    size="small"
                    onClick={() => {
                      setActiveDeveloper(null);
                      setDevComponents([]);
                      setDevCompError('');
                    }}
                  >
                    ← 返回开发者
                  </Button>
                  <Avatar src={activeDeveloper.avatar_url || undefined} sx={{ width: 32, height: 32, fontSize: 14 }}>
                    {(activeDeveloper.name || '?').slice(0, 1)}
                  </Avatar>
                  <Typography variant="subtitle2" fontWeight={700}>
                    {activeDeveloper.name}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {visibleDevComponents.length} / {devComponents.length} 个组件
                  </Typography>
                </Stack>
                <ToggleButtonGroup
                  exclusive
                  size="small"
                  value={devType}
                  sx={TYPE_TOGGLE_SX}
                  onChange={(_, value) => {
                    if (value !== null) setDevType(value);
                  }}
                >
                  <ToggleButton value={0}>全部</ToggleButton>
                  <ToggleButton value={3}>材质</ToggleButton>
                  <ToggleButton value={2}>组件</ToggleButton>
                </ToggleButtonGroup>
                {devCompError && <Alert severity="error">{devCompError}</Alert>}
                {devCompLoading && <LinearProgress sx={{ borderRadius: 1 }} />}
                {!devCompLoading && !devCompError && visibleDevComponents.length === 0 && (
                  <Typography variant="body2" color="text.secondary">
                    该筛选下暂无组件。
                  </Typography>
                )}
                {visibleDevComponents.length > 0 && <Box sx={CARD_GRID}>{renderCards(visibleDevComponents)}</Box>}
                {devComponents.length < devCompTotal && !devCompLoading && (
                  <LoadMore onLoad={() => loadDeveloper(activeDeveloper, true)} disabled={devCompLoading} />
                )}
              </>
            ) : (
              <>
                <Stack
                  direction={{ xs: 'column', sm: 'row' }}
                  spacing={1.2}
                  alignItems={{ xs: 'stretch', sm: 'center' }}
                >
                  <TextField
                    fullWidth
                    size="small"
                    label="开发者名称"
                    value={devKeyword}
                    onChange={event => setDevKeyword(event.target.value)}
                    onKeyDown={event => {
                      if (event.key === 'Enter') runDeveloperSearch(false);
                    }}
                    placeholder="如：像素奇、纯白喵"
                  />
                  <Button
                    variant="contained"
                    onClick={() => runDeveloperSearch(false)}
                    disabled={devLoading || !accounts.length}
                  >
                    搜索开发者
                  </Button>
                </Stack>
                {devError && <Alert severity="error">{devError}</Alert>}
                {devLoading && <LinearProgress sx={{ borderRadius: 1 }} />}
                {!devLoading && !devError && developers.length === 0 && (
                  <Typography variant="body2" color="text.secondary">
                    输入开发者名称后搜索。
                  </Typography>
                )}
                {developers.length > 0 && (
                  <>
                    <Typography variant="caption" color="text.secondary">
                      共 {devTotal} 个开发者，已显示 {developers.length} 个
                    </Typography>
                    <List dense disablePadding sx={{ maxHeight: 520, overflowY: 'auto' }}>
                      {developers.map(developer => (
                        <ListItem
                          key={developer.developer_id}
                          disableGutters
                          secondaryAction={
                            <Button size="small" onClick={() => loadDeveloper(developer)}>
                              查看组件
                            </Button>
                          }
                        >
                          <ListItemAvatar>
                            <Avatar
                              src={developer.avatar_url || undefined}
                              sx={{ width: 40, height: 40, fontSize: 16 }}
                            >
                              {(developer.name || '?').slice(0, 1)}
                            </Avatar>
                          </ListItemAvatar>
                          <ListItemText primary={developer.name} secondary="查看该开发者的组件" />
                        </ListItem>
                      ))}
                    </List>
                    {developers.length < devTotal && !devLoading && (
                      <LoadMore onLoad={() => runDeveloperSearch(true)} disabled={devLoading} />
                    )}
                  </>
                )}
              </>
            )}
          </TabPanel>
        )}
      </Stack>

      <ComponentDetailDialog
        open={!!detail}
        component={detail}
        profiles={profiles}
        disabledProfileIDs={disabledProfileIDs}
        profileNames={namesFor(detail)}
        owned={detail ? ownedIds.has(String(detail.item_id)) : false}
        claiming={!!detail && claiming === String(detail.item_id)}
        onClose={() => setDetail(null)}
        onAdd={(profileID, component) => onAddToProfile?.(profileID, component)}
        onClaim={claim}
        onOpenDeveloper={openDeveloperByName}
      />
    </Box>
  );
}
