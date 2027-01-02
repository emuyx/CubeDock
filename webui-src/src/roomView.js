export function shareableId(room) {
  return room?.phase === 'online' && Number(room.room_id) > 0 ? room.room_id : null;
}

export function roomView(status) {
  const accounts = status.accounts || [];
  const profiles = status.config?.profiles || [];
  const activeRooms = [];
  const stopped = [];
  accounts.forEach((account, index) => {
    const room = status.rooms?.[index];
    const id = room?.profile_id || account.profile_id || profiles[0]?.id;
    const profile = profiles.find(item => item.id === id);
    const profileName = room?.profile_name || profile?.name || '方案未知';
    if (!room?.phase || room.phase === 'stopped') {
      stopped.push({ account, index, profile, profileName });
      return;
    }
    // Online edits (room.settings) override the profile. The share dialog and
    // invitation text must use the effective values so they match the live room.
    const roomName = room.settings?.room_name || profile?.room_name || '';
    const roomPassword = room.settings?.room_password || profile?.room_password || '';
    activeRooms.push({
      room,
      index,
      profile,
      roomId: shareableId(room),
      profileName,
      roomName,
      roomPassword,
    });
  });
  const online = activeRooms.filter(({ room }) => room.phase === 'online').length;
  const offline = activeRooms.filter(({ room }) => room.phase === 'upstream_offline').length;
  const allStarted = accounts.length > 0 && !stopped.length;
  return {
    accounts,
    activeRooms,
    stopped,
    online,
    offline,
    allStarted,
    allOnline: allStarted && online === accounts.length,
  };
}

// homeView aggregates everything the home page renders (room view plus the
// top-level summary fields) into one comparable slice for the server store.
export function homeView(status) {
  if (!status) return null;
  return {
    ...roomView(status),
    profiles: status.config?.profiles || [],
    phase: status.phase || 'stopped',
    running: !!status.running,
    players: status.players ?? 0,
    connectedAt: status.connected_at || '',
    retryAt: status.retry_at || '',
    lastError: status.last_error || '',
    errorStage: status.error_stage || '',
    errorHint: status.error_hint || '',
  };
}
