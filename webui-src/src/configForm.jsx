import React, { createContext, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { api } from './api.js';
import { useToast } from './App.jsx';
import { jsonEqual, refreshServer, useServerStatus } from './serverStore.js';

const ConfigFormContext = createContext(null);

export const useConfigForm = () => useContext(ConfigFormContext);

export function newProfile(index, profiles = []) {
  const used = new Set(profiles.map(profile => profile.limbo_upstream).filter(Boolean));
  let port = 19133;
  while (used.has(`127.0.0.1:${port}`)) port += 1;
  const suffix = `${Date.now().toString(36)}-${profiles.length + 1}`;
  return {
    id: `profile-${suffix}`,
    name: `配置方案 ${index + 1}`,
    connection_mode: 'proxy',
    upstream: '127.0.0.1:19132',
    proxy_protocol_v2: false,
    limbo_upstream: `127.0.0.1:${port}`,
    limbo_packs_dir: '',
    limbo_auto_pull_packs: true,
    auto_transfer: true,
    limbo_form_title: 'CubeDock Limbo',
    limbo_form_content: '点击下方按钮进入服务器。',
    limbo_form_button: '进入服务器',
    lobby_protocol_id: 43,
    lobby_platform: 0,
    room_name: '来和我一起玩吧！',
    room_game_version: '1.21.130.0',
    room_password: '',
    item_ids: [],
    max_players: 10,
    privacy: 0,
    friends_only: false,
    disallow_pc: false,
    auto_accept_friends: true,
    allow_pvp: true,
    player_auth: 1,
    game_type: 0,
    ready_broadcast_seconds: 0,
    room_refresh_minutes: 0,
    retry_seconds: 10,
  };
}

export function duplicateProfile(profile, profiles) {
  const copy = { ...profile };
  delete copy.id;
  const next = newProfile(profiles.length, profiles);
  return { ...next, ...copy, id: next.id, name: `${profile.name} 副本` };
}

// ConfigFormProvider keeps one editable Config shared by the Settings,
// Profiles and Transfer pages, so editing one page cannot overwrite unsaved
// changes from another. The saved config and revision come from the shared
// server store.
function selectConfigView(status) {
  if (!status) return null;
  return { config: status.config || null, revision: status.config_revision ?? 0 };
}

export function ConfigFormProvider({ children }) {
  const notify = useToast();
  const serverView = useServerStatus(selectConfigView, jsonEqual);
  const serverConfig = serverView?.config || null;
  const serverRevision = serverView?.revision ?? 0;
  const [form, setForm] = useState(null);
  const editVersion = useRef(0);
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [externalChanged, setExternalChanged] = useState(false);
  const signature = useMemo(() => JSON.stringify(serverConfig || {}), [serverConfig]);
  const [seenSignature, setSeenSignature] = useState(() => signature);
  // The revision must be the one seen when this draft started. Using the live
  // revision would silently accept an external edit made while the form is
  // dirty and overwrite it.
  const [seenRevision, setSeenRevision] = useState(() => serverRevision);

  useEffect(() => {
    if (serverRevision < seenRevision) return;
    if (
      !dirty &&
      serverConfig &&
      (JSON.stringify(form) !== signature || signature !== seenSignature || serverRevision !== seenRevision)
    ) {
      setForm(JSON.parse(JSON.stringify(serverConfig)));
      setSeenSignature(signature);
      setSeenRevision(serverRevision);
      setExternalChanged(false);
    } else if (dirty) {
      setExternalChanged(signature !== seenSignature);
    }
  }, [signature, dirty, seenSignature, seenRevision, serverRevision, serverConfig, form]);

  const update = (field, value) => {
    setForm(current => ({ ...current, [field]: value }));
    editVersion.current++;
    setDirty(true);
    setError('');
  };

  const updateProfile = (id, field, value) => {
    setForm(current => ({
      ...current,
      profiles: (current.profiles || []).map(profile => (profile.id === id ? { ...profile, [field]: value } : profile)),
    }));
    editVersion.current++;
    setDirty(true);
    setError('');
  };

  const addProfile = () => {
    const profiles = form?.profiles || [];
    const profile = newProfile(profiles.length, profiles);
    setForm(current => ({ ...current, profiles: [...(current.profiles || []), profile] }));
    editVersion.current++;
    setDirty(true);
    setError('');
    return profile;
  };

  const duplicate = id => {
    const profiles = form?.profiles || [];
    const source = profiles.find(profile => profile.id === id);
    if (!source) return null;
    const profile = duplicateProfile(source, profiles);
    setForm(current => ({ ...current, profiles: [...(current.profiles || []), profile] }));
    editVersion.current++;
    setDirty(true);
    setError('');
    return profile;
  };

  const removeProfile = id => {
    setForm(current => ({
      ...current,
      profiles: (current.profiles || []).filter(profile => profile.id !== id),
    }));
    editVersion.current++;
    setDirty(true);
    setError('');
  };

  const save = async event => {
    event?.preventDefault();
    if (!form || busy) return false;
    const submitted = editVersion.current;
    setBusy(true);
    setError('');
    try {
      // Debug is toggled live from the console page; keep the server's value.
      // The revision makes a concurrent TUI save fail instead of being
      // silently overwritten.
      const result = await api('config', {
        config: { ...form, debug: !!serverConfig?.debug },
        revision: seenRevision,
      });
      if (typeof result?.config_revision === 'number') {
        setSeenRevision(result.config_revision);
      }
      setSeenSignature(JSON.stringify(form));
      await refreshServer();
      if (editVersion.current !== submitted) {
        notify('已保存提交时的设置，后续修改尚未保存', 'success');
        return false;
      }
      notify('设置已保存', 'success');
      setDirty(false);
      setExternalChanged(false);
      return true;
    } catch (failure) {
      setError(failure.message || '保存设置失败');
      return false;
    } finally {
      setBusy(false);
    }
  };

  const reload = () => {
    if (!serverConfig) return;
    setForm(JSON.parse(JSON.stringify(serverConfig)));
    setDirty(false);
    setSeenSignature(signature);
    setSeenRevision(serverRevision);
    setExternalChanged(false);
    setError('');
  };

  return (
    <ConfigFormContext.Provider
      value={{
        form,
        update,
        updateProfile,
        addProfile,
        duplicateProfile: duplicate,
        removeProfile,
        save,
        busy,
        error,
        dirty,
        externalChanged,
        reload,
        discard: () => {
          setDirty(false);
          setExternalChanged(false);
        },
      }}
    >
      {children}
    </ConfigFormContext.Provider>
  );
}
