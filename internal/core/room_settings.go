package core

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/room"
)

// RoomSettings are the online-editable fields of one hosted room. Name, game
// type and PvP cannot be changed online: TanLobby's CHANGE_ROOMINFO packet has
// no PvP field, so the PvP lobby marker only comes from the profile when the
// room is created.
type RoomSettings struct {
	RoomName     string  `json:"room_name"`
	RoomPassword string  `json:"room_password"`
	RoomTags     []uint8 `json:"room_tags"`
	MinLevel     uint32  `json:"min_level"`
	MaxPlayers   int     `json:"max_players"`
	FriendsOnly  bool    `json:"friends_only"`
	// AllowPvP is accepted for compatibility with consoles built before the
	// PvP semantics fix, but it is intentionally ignored: TanLobby's online
	// edit packet has no PvP field.
	AllowPvP bool `json:"allow_pvp,omitempty"`
}

// ConfigRevision returns the current configuration revision.
func (m *Manager) ConfigRevision() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.configRevision
}

type roomSettingsHost interface {
	ChangeRoomInfo(ctx context.Context, settings room.RoomSettings) error
	SetTags(ctx context.Context, tags []uint8) error
}

// UpdateRoomSettings applies temporary room settings to a running room. It
// does not write config.json or change the account's profile: the override
// lives with this room runtime and is discarded when the room stops. Restart
// the room to fall back to the configured values.
func (m *Manager) UpdateRoomSettings(ctx context.Context, index int, settings RoomSettings) (uint64, error) {
	settings.RoomName = strings.TrimSpace(settings.RoomName)
	if settings.MaxPlayers < 1 || settings.MaxPlayers > 255 {
		return m.ConfigRevision(), fmt.Errorf("房间人数需在 1–255 之间")
	}
	if len(settings.RoomTags) > 2 {
		return m.ConfigRevision(), fmt.Errorf("房间标签最多 2 个")
	}

	host := m.rooms
	if host == nil {
		return m.ConfigRevision(), fmt.Errorf("房间尚未初始化")
	}
	lock := host.actionLock(index)
	lock.Lock()
	defer lock.Unlock()

	m.mu.Lock()
	runtime := host.runtimes[index]
	roomHost := host.hosts[index]
	if runtime == nil || roomHost == nil {
		m.mu.Unlock()
		return m.configRevision, fmt.Errorf("房间未运行，无法在线修改")
	}
	currentPassword := runtime.profile.RoomPassword
	m.mu.Unlock()

	target, ok := roomHost.(roomSettingsHost)
	if !ok {
		return m.ConfigRevision(), fmt.Errorf("当前房间不支持在线修改")
	}
	privacy := uint8(0)
	if settings.FriendsOnly {
		privacy = 1
	}
	tags := append([]uint8(nil), settings.RoomTags...)

	applyCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := target.ChangeRoomInfo(applyCtx, room.RoomSettings{
		Privacy:        privacy,
		MaxCount:       uint8(settings.MaxPlayers),
		ChangePassword: settings.RoomPassword != currentPassword,
		NewPassword:    settings.RoomPassword,
		Slogan:         settings.RoomName,
		MinLevel:       settings.MinLevel,
		PlayerAuth:     1,
	}); err != nil {
		return m.ConfigRevision(), err
	}
	if err := target.SetTags(applyCtx, tags); err != nil {
		return m.ConfigRevision(), err
	}

	settings.RoomTags = tags
	m.mu.Lock()
	if current := host.runtimes[index]; current != nil {
		current.profile.RoomName = settings.RoomName
		current.profile.RoomPassword = settings.RoomPassword
		current.profile.RoomTags = config.RoomTags(append([]uint8(nil), tags...))
		current.profile.MinLevel = settings.MinLevel
		current.profile.MaxPlayers = settings.MaxPlayers
		current.profile.FriendsOnly = settings.FriendsOnly
		// PvP is a creation-time marker (TanCreateRoomRequest.PvP) and is not
		// part of CHANGE_ROOMINFO, so it deliberately keeps the profile value.
	}
	m.syncRoomsLocked()
	if index >= 0 && index < len(m.status.Rooms) {
		stored := settings
		stored.RoomTags = append([]uint8(nil), tags...)
		m.status.Rooms[index].Settings = &stored
	}
	revision := m.configRevision
	m.mu.Unlock()
	m.persist()

	m.emit("房间", fmt.Sprintf("房间 %d 已临时更新设置（人数 %d，标签 %d 个；停止房间后恢复配置方案）",
		index+1, settings.MaxPlayers, len(tags)))
	return revision, nil
}
