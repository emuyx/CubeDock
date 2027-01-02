import React, { useEffect, useState } from 'react';
import { Alert, Box, Button } from './ui/index.js';
import Stack from './Stack.jsx';
import Typography from './Typography.jsx';
import ComponentBrowser, { MAX_ROOM_COMPONENTS } from './ComponentBrowser.jsx';
import { useConfigForm } from './configForm.jsx';
import { useToast } from './App.jsx';
import { jsonEqual, useServerStatus } from './serverStore.js';

// ComponentCenterPage is the standalone component-center entry. It browses
// with a chosen account (so the owned list follows that account); adding a
// component asks which profile to write it to in the detail dialog.
function selectComponentCenterView(status) {
  if (!status) return null;
  return { accounts: status.accounts || [], profiles: status.config?.profiles || [], rooms: status.rooms || [] };
}

function ComponentCenterPage({ active = false, onOpenProfiles }) {
  const notify = useToast();
  const { form, updateProfile, save, busy, dirty, error } = useConfigForm();
  const view = useServerStatus(selectComponentCenterView, jsonEqual);
  const accounts = view?.accounts || [];
  const profiles = form?.profiles || view?.profiles || [];
  const fallbackProfile = profiles[0]?.id || view?.profiles?.[0]?.id || 'default';
  const runningProfileIDs = new Set(
    accounts
      .filter(account => {
        const phase = view?.rooms?.[account.index]?.phase;
        return !!phase && phase !== 'stopped';
      })
      .map(account => account.profile_id || fallbackProfile),
  );
  const [accountIndex, setAccountIndex] = useState(0);

  useEffect(() => {
    setAccountIndex(current => (current < accounts.length ? current : 0));
  }, [accounts.length]);

  const addToProfile = (profileID, component) => {
    if (runningProfileIDs.has(profileID)) {
      notify('该方案有房间正在运行，请先停止该方案绑定的房间', 'warning');
      return;
    }
    const target = profiles.find(profile => profile.id === profileID);
    if (!target) return;
    const key = String(component?.item_id ?? '');
    if (!key) return;
    const ids = (target.item_ids || []).map(String);
    if (ids.includes(key)) {
      notify(`「${target.name}」已包含该组件`, 'info');
      return;
    }
    if (ids.length >= MAX_ROOM_COMPONENTS) {
      notify(`每个方案最多 ${MAX_ROOM_COMPONENTS} 个组件`, 'warning');
      return;
    }
    updateProfile(target.id, 'item_ids', [...ids, key]);
    notify(`已加入「${target.name}」草稿，保存后重启房间生效`, 'success');
  };

  return (
    <Stack spacing={2.2}>
      <Stack direction="row" spacing={1.2} alignItems="flex-start">
        <Box sx={{ flexGrow: 1, minWidth: 0 }}>
          <Typography variant="h5" fontWeight={800}>
            组件中心
          </Typography>
          <Typography variant="body2" color="text.secondary" sx={{ mt: 0.4 }}>
            选择账号浏览组件：结果和「已拥有」按该账号变化。点卡片查看详情，加入时再选择配置方案；
            不要求账号已拥有，保存后需重启房间生效。
          </Typography>
        </Box>
        {onOpenProfiles && (
          <Button size="small" onClick={onOpenProfiles} sx={{ flexShrink: 0 }}>
            返回配置方案
          </Button>
        )}
      </Stack>

      {runningProfileIDs.size > 0 && (
        <Alert severity="warning">有房间运行的方案暂不可修改；其他未运行的方案仍可加入组件。</Alert>
      )}
      {error && <Alert severity="error">{error}</Alert>}
      {dirty && (
        <Alert
          severity="info"
          action={
            <Button color="inherit" size="small" onClick={save} disabled={busy}>
              保存设置
            </Button>
          }
        >
          配置改动保存在草稿中，点击「保存设置」后生效。
        </Alert>
      )}
      {profiles.length === 0 && <Alert severity="warning">还没有配置方案，请先到「配置方案」创建后再加入组件。</Alert>}

      <ComponentBrowser
        active={active}
        accounts={accounts}
        accountIndex={accountIndex}
        onAccountChange={setAccountIndex}
        profiles={profiles}
        disabledProfileIDs={[...runningProfileIDs]}
        onAddToProfile={addToProfile}
      />
    </Stack>
  );
}

export default React.memo(ComponentCenterPage);
