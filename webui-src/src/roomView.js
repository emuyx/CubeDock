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
    if (!room?.phase || room.phase === 'stopped') {
      stopped.push({ account, index });
      return;
    }
    const id = room.profile_id || account.profile_id || profiles[0]?.id;
    const profile = profiles.find(item => item.id === id);
    // Online edits (room.settings) override the profile. The share dialog and
    // invitation text must use the effective values so they match the live room.
    const roomName = room.settings?.room_name || profile?.room_name || '';
    const roomPassword = room.settings?.room_password || profile?.room_password || '';
    activeRooms.push({
      room,
      index,
      profile,
      roomId: shareableId(room),
      profileName: room.profile_name || profile?.name || '方案未知',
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
