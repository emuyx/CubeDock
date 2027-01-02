import React, { useEffect, useRef, useState } from 'react';
import { isAppMode } from './appMode.js';
import NumericField from './NumericField.jsx';
import {
  Alert,
  Box,
  Button,
  Chip,
  CircularProgress,
  Divider,
  FormControlLabel,
  Switch,
  Tab,
  TabPanel,
  Tabs,
  TextField,
} from './ui/index.js';
import Typography from './Typography.jsx';
import Stack from './Stack.jsx';
import { Download, Save, UploadFile } from './ui/index.js';
import { getBackup, restoreConfig } from './api.js';
import { useConfigForm } from './configForm.jsx';
import { downloadText, timestamp } from './util.js';
import { useConfirm, useToast } from './App.jsx';
import { refreshServer, useServerStatus } from './serverStore.js';
import { AppearanceSettings } from './AppearanceSettings.jsx';
import FaqPanel from './FaqPanel.jsx';

const grid = { display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' } };

function SettingsForm() {
  const appMode = isAppMode();
  const notify = useToast();
  const confirm = useConfirm();
  const { form, update, save, busy, error, externalChanged, reload, discard } = useConfigForm();
  const running = useServerStatus(status => !!status?.running);
  const configRevision = useServerStatus(status => status?.config_revision ?? 0);
  const [tab, setTab] = useState(0);
  const [includePassword, setIncludePassword] = useState(false);
  const [includePii, setIncludePii] = useState(false);
  const [restoring, setRestoring] = useState(false);
  const [backupError, setBackupError] = useState('');
  const [batteryIgnored, setBatteryIgnored] = useState(null);
  const [batteryRom, setBatteryRom] = useState('');
  const fileInput = useRef(null);

  const checkBatteryOptimization = () => {
    try {
      const bridge = typeof window !== 'undefined' ? window.CubeDockNative : null;
      if (bridge && typeof bridge.isIgnoringBatteryOptimizations === 'function') {
        setBatteryIgnored(Boolean(bridge.isIgnoringBatteryOptimizations()));
      } else {
        setBatteryIgnored(null);
      }
      setBatteryRom(bridge && typeof bridge.batteryRomName === 'function' ? String(bridge.batteryRomName() || '') : '');
    } catch {
      setBatteryIgnored(null);
      setBatteryRom('');
    }
  };

  useEffect(() => {
    if (!appMode) return undefined;
    checkBatteryOptimization();
    const refresh = () => {
      if (!document.hidden) checkBatteryOptimization();
    };
    document.addEventListener('visibilitychange', refresh);
    window.addEventListener('focus', refresh);
    const timer = setInterval(() => {
      if (!document.hidden) checkBatteryOptimization();
    }, 2500);
    return () => {
      clearInterval(timer);
      document.removeEventListener('visibilitychange', refresh);
      window.removeEventListener('focus', refresh);
    };
  }, [appMode]);

  const backup = async () => {
    setBackupError('');
    try {
      const payload = await getBackup(includePassword, includePii);
      downloadText(`cubedock-backup-${timestamp()}.json`, JSON.stringify(payload, null, 2));
      notify('配置备份已下载', 'success');
    } catch (failure) {
      setBackupError(failure.message || '导出备份失败');
    }
  };

  const restore = async event => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    const confirmed = await confirm({
      title: '恢复配置',
      message: '恢复配置会覆盖当前方案和全局设置，且不会恢复网易登录凭证或账号的方案选择。确认继续？',
      confirmLabel: '恢复配置',
      severity: 'warning',
    });
    if (!confirmed) return;
    setRestoring(true);
    setBackupError('');
    try {
      const parsed = JSON.parse(await file.text());
      if (!parsed?.config) throw new Error('这个文件不是 CubeDock 的配置备份');
      const result = await restoreConfig(parsed.config, configRevision);
      discard?.();
      await refreshServer();
      notify(
        result.warnings?.length ? `配置已恢复；${result.warnings.join('；')}` : '配置已恢复',
        result.warnings?.length ? 'warning' : 'success',
      );
    } catch (failure) {
      setBackupError(failure.message || '恢复配置失败');
    } finally {
      setRestoring(false);
    }
  };

  if (!form) {
    return (
      <Box sx={{ py: 8, display: 'grid', placeItems: 'center' }}>
        <CircularProgress />
      </Box>
    );
  }

  return (
    <Box component="form" onSubmit={save}>
      <Stack spacing={2.4}>
        {!appMode && (
          <Box>
            <Typography variant="h5">全局设置</Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 0.3 }}>
              服务器、房间、资源包和提示页面在「配置方案」中按方案编辑。
            </Typography>
          </Box>
        )}
        {running && <Alert severity="info">有房间运行中，全局设置暂时不可修改。</Alert>}
        {externalChanged && (
          <Alert
            severity="warning"
            action={
              <Button color="inherit" size="small" onClick={reload}>
                加载最新
              </Button>
            }
          >
            服务端配置已在别处更新；当前修改尚未保存。
          </Alert>
        )}
        {error && <Alert severity="error">{error}</Alert>}

        <Tabs
          id="settings-tabs"
          value={tab}
          onChange={(_, value) => setTab(value)}
          variant="scrollable"
          allowScrollButtonsMobile
        >
          <Tab label="常规" />
          <Tab label="外观" />
          <Tab label="备份" />
          <Tab label="常见问题" />
        </Tabs>
        <Divider />

        {tab === 0 && (
          <TabPanel owner="settings-tabs" index={0}>
            <Stack spacing={2.4}>
              <Typography variant="caption" color="text.secondary">
                当前共有 {(form.profiles || []).length} 个配置方案 · 房间/服务器设置请到「配置方案」页编辑
              </Typography>
              {appMode && (
                <Box>
                  <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                    <Typography variant="subtitle2" fontWeight={750}>
                      后台运行与电池优化
                    </Typography>
                    <Chip
                      size="small"
                      color={batteryIgnored === null ? 'default' : batteryIgnored ? 'success' : 'warning'}
                      label={
                        batteryIgnored === null
                          ? '无法检测'
                          : batteryIgnored
                            ? '已忽略系统电池优化'
                            : '未忽略系统电池优化'
                      }
                    />
                  </Stack>
                  <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.5 }}>
                    锁屏或切换应用时允许 CubeDock 在后台运行，避免系统断开房间连接。
                    {batteryIgnored === false ? ' 当前尚未授权，建议前往开启。' : ''}
                  </Typography>
                  <Alert severity="warning" variant="outlined" sx={{ mt: 1 }}>
                    {batteryRom
                      ? `检测到 ${batteryRom}：厂商系统除了电池优化外还有自己的后台管理。即使这里显示已忽略电池优化，锁屏后仍可能被清理；请手动在系统设置中允许 CubeDock 自启动、后台运行（省电策略设为「无限制」）。`
                      : '如果锁屏后房间仍被断开，可能是厂商系统的后台管理导致：请在系统设置中允许 CubeDock 自启动、后台运行（省电策略设为「无限制」）。MIUI / HyperOS、ColorOS、OriginOS、EMUI / HarmonyOS、Flyme 等系统通常需要手动设置。'}
                  </Alert>
                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1} sx={{ mt: 1 }}>
                    <Button
                      variant={batteryIgnored ? 'outlined' : 'contained'}
                      size="small"
                      onClick={() => {
                        window.CubeDockNative?.openBatterySettings?.();
                        setTimeout(checkBatteryOptimization, 800);
                      }}
                    >
                      {batteryIgnored ? '查看电池优化设置' : '去开启后台运行'}
                    </Button>
                    {typeof window !== 'undefined' &&
                      typeof window.CubeDockNative?.openBackgroundSettings === 'function' && (
                        <Button
                          variant="outlined"
                          size="small"
                          onClick={() => window.CubeDockNative.openBackgroundSettings()}
                        >
                          {batteryRom ? `打开 ${batteryRom} 后台设置` : '打开应用后台设置'}
                        </Button>
                      )}
                  </Stack>
                </Box>
              )}
              <Box sx={grid}>
                <TextField
                  label="控制台端口"
                  value={form.web_port ?? 18321}
                  disabled
                  fullWidth
                  helperText="关闭程序后在 config.json 修改"
                />
              </Box>
              <Box>
                <FormControlLabel
                  control={
                    <Switch
                      checked={!!form.lan_access}
                      onChange={event => update('lan_access', event.target.checked)}
                      disabled={running}
                    />
                  }
                  label="允许局域网访问控制台"
                />
                <Typography variant="caption" color="text.secondary" display="block" sx={{ ml: 6 }}>
                  默认关闭：控制台只监听 127.0.0.1，仅本机可访问。开启后监听 0.0.0.0，同一网络的设备也能打开控制台
                  （HTTP 明文、不加密，仅在可信网络开启）；账号登录与密码接口仍只允许本机。修改后需重启 CubeDock 生效。
                </Typography>
              </Box>
              <Box>
                <FormControlLabel
                  control={
                    <Switch
                      checked={!!form.auto_start}
                      onChange={event => update('auto_start', event.target.checked)}
                      disabled={running}
                    />
                  }
                  label="打开程序时自动启动全部房间"
                />
                <Typography variant="caption" color="text.secondary" display="block" sx={{ ml: 6 }}>
                  每个账号使用自己选择的配置方案；账号或服务器未准备好时建议关闭。
                </Typography>
              </Box>
              <Box>
                <FormControlLabel
                  control={
                    <Switch
                      checked={!!form.keep_alive}
                      onChange={event => update('keep_alive', event.target.checked)}
                      disabled={running}
                    />
                  }
                  label="空闲账号保活"
                />
                <NumericField
                  label="保活间隔（分钟）"
                  value={form.keep_alive_minutes ?? 30}
                  onValueChange={value => update('keep_alive_minutes', value)}
                  disabled={running || !form.keep_alive}
                  slotProps={{ htmlInput: { min: 5, max: 1440 } }}
                  sx={{ maxWidth: 220, mt: 1, ml: { xs: 0, sm: 6 } }}
                  helperText="后台定期验证空闲账号的登录凭据并刷新资料/头像；凭据过期且保存了密码时会自动更新登录。"
                />
              </Box>
              <Box>
                <FormControlLabel
                  control={
                    <Switch
                      checked={!!form.transfer_status_filter}
                      onChange={event => update('transfer_status_filter', event.target.checked)}
                      disabled={running}
                    />
                  }
                  label="优先使用在线转发节点（status=3）"
                />
                <Typography variant="caption" color="text.secondary" display="block" sx={{ ml: 6 }}>
                  实验开关，默认关闭。开启后只在已验证的 dockerB 节点内优先选择 status=3；没有 dockerB status=3 时保持
                  dockerB。真实测试中 其他类型的 status=3 节点会出现“房主还未开始游戏”，暂不选用。
                </Typography>
              </Box>
              <Box>
                <FormControlLabel
                  control={
                    <Switch
                      checked={form.player_history ?? true}
                      onChange={event => update('player_history', event.target.checked)}
                      disabled={running}
                    />
                  }
                  label="保存玩家档案历史"
                />
                <Typography variant="caption" color="text.secondary" display="block" sx={{ ml: 6 }}>
                  记录在本机进过代理服玩家的昵称/曾用名、来源 IP 与设备摘要，仅保存在本机
                  player-history.json，不进入备份与诊断包；关闭后不再记录新的玩家档案。
                </Typography>
              </Box>
              <Box>
                <NumericField
                  label="就绪广播间隔（秒）"
                  value={form.ready_broadcast_seconds ?? 2}
                  onValueChange={value => update('ready_broadcast_seconds', value)}
                  disabled={running}
                  slotProps={{ htmlInput: { min: 1, max: 300 } }}
                  sx={{ maxWidth: 220 }}
                  helperText="默认 2 秒。房间靠周期广播保持可加入；退出后重进最多等待一个间隔。方案可在「配置方案 → 高级」单独覆盖。改动需先停止所有房间。"
                />
              </Box>
              <Typography variant="caption" color="text.secondary">
                Debug 详细日志在「日志」页即时开关。
              </Typography>
              <Divider />
              <Box sx={{ display: 'flex', justifyContent: 'flex-end' }}>
                <Button
                  type="submit"
                  variant="contained"
                  startIcon={<Save />}
                  disabled={running || busy}
                  sx={{ width: { xs: '100%', sm: 'auto' } }}
                >
                  {busy ? '保存中…' : '保存设置'}
                </Button>
              </Box>
            </Stack>
          </TabPanel>
        )}

        {tab === 1 && (
          <TabPanel owner="settings-tabs" index={1}>
            <AppearanceSettings />
          </TabPanel>
        )}

        {tab === 2 && (
          <TabPanel owner="settings-tabs" index={2}>
            <Stack spacing={2}>
              <Box>
                <Typography variant="h6">配置备份与恢复</Typography>
                <Typography variant="body2" color="text.secondary" sx={{ mt: 0.4 }}>
                  备份包含全部配置方案、全局设置和账号信息（默认隐去账号邮箱、UID、头像与备注，与诊断包一致），
                  不包含网易登录凭证；恢复后需要重新登录或导入账号，账号的方案选择保持不变。
                </Typography>
              </Box>
              {backupError && <Alert severity="error">{backupError}</Alert>}
              <Stack
                direction={{ xs: 'column', sm: 'row' }}
                spacing={1}
                flexWrap="wrap"
                useFlexGap
                alignItems={{ xs: 'stretch', sm: 'center' }}
              >
                <FormControlLabel
                  control={
                    <Switch checked={includePassword} onChange={event => setIncludePassword(event.target.checked)} />
                  }
                  label="备份包含房间密码"
                />
                <FormControlLabel
                  control={<Switch checked={includePii} onChange={event => setIncludePii(event.target.checked)} />}
                  label="备份包含账号邮箱与 UID（不脱敏）"
                />
                <Button variant="contained" startIcon={<Download />} onClick={backup}>
                  下载配置备份
                </Button>
                <Button
                  variant="outlined"
                  startIcon={<UploadFile />}
                  onClick={() => fileInput.current?.click()}
                  disabled={running || restoring}
                >
                  {restoring ? '恢复中…' : '从备份恢复'}
                </Button>
                <input ref={fileInput} type="file" accept="application/json,.json" hidden onChange={restore} />
              </Stack>
            </Stack>
          </TabPanel>
        )}

        {tab === 3 && (
          <TabPanel owner="settings-tabs" index={3}>
            <FaqPanel />
          </TabPanel>
        )}
      </Stack>
    </Box>
  );
}

export default React.memo(SettingsForm);
