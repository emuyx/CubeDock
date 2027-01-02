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
	// Privacy is the TanLobby visibility: 0 everyone, 1 friends, 2 invited.
	// Nil falls back to the legacy FriendsOnly flag.
	Privacy *uint8 `json:"privacy,omitempty"`
	// FriendsOnly is kept for older consoles.
	FriendsOnly bool `json:"friends_only"`
	// DisallowPC sets the ONLY_PE platform bit through CHANGE_ROOM_PRIVACY.
	// Nil keeps the room's current value.
	DisallowPC *bool `json:"disallow_pc,omitempty"`
	// PlayerAuth is the default member permission: 0 visitor, 1 member,
	// 2 admin. Nil keeps the room's current value.
	PlayerAuth *uint32 `json:"player_auth,omitempty"`
	// AllowPvP is accepted for compatibility with consoles built before the
	// PvP semantics fix, but it is intentionally ignored: TanLobby's online
	// edit packet has no PvP field.
	AllowPvP bool `json:"allow_pvp,omitempty"`
}

// ConfigRevision returns the current configuration revision.
func (m *Manager) ConfigRevision() uint64 {
	return m.config.Revision()
}

// UpdateRoomSettings applies temporary room settings to a running room. It
// does not write config.json or change the account's profile: the override
// lives with this room runtime and is discarded when the room stops. Restart
// the room to fall back to the configured values.
func (m *Manager) UpdateRoomSettings(ctx context.Context, index int, settings RoomSettings) (uint64, error) {
	settings.RoomName = strings.TrimSpace(settings.RoomName)
	if err := config.ValidateMaxPlayers(settings.MaxPlayers); err != nil {
		return m.ConfigRevision(), err
	}
	if err := config.ValidateRoomTagCount(len(settings.RoomTags)); err != nil {
		return m.ConfigRevision(), err
	}
	if settings.PlayerAuth != nil {
		if err := config.ValidatePlayerAuth(*settings.PlayerAuth); err != nil {
			return m.ConfigRevision(), err
		}
	}

	host := m.rooms
	if host == nil {
		return m.ConfigRevision(), fmt.Errorf("房间尚未初始化")
	}
	// Online settings updates may wait up to 30 seconds on TanLobby round
	// trips, so they serialize on a room-scoped settings lock instead of
	// actionLock: StartAccount/RestartAccount stay responsive meanwhile.
	lock := host.settingsLock(index)
	lock.Lock()
	defer lock.Unlock()

	m.mu.Lock()
	runtime := host.runtimes[index]
	roomHost := host.hosts[index]
	if runtime == nil || roomHost == nil {
		m.mu.Unlock()
		return m.config.Revision(), fmt.Errorf("房间未运行，无法在线修改")
	}
	currentName := runtime.profile.RoomName
	currentPassword := runtime.profile.RoomPassword
	currentMinLevel := runtime.profile.MinLevel
	currentMaxPlayers := runtime.profile.MaxPlayers
	currentPlayerAuth := runtime.profile.EffectivePlayerAuth()
	currentPrivacy := runtime.profile.EffectivePrivacy()
	currentTags := append([]uint8(nil), runtime.profile.RoomTags...)
	currentDisallowPC := runtime.profile.DisallowPC
	m.mu.Unlock()

	passwordChanged := settings.RoomPassword != currentPassword
	if passwordChanged && settings.RoomPassword != "" && !isSixDigitPassword(settings.RoomPassword) {
		return m.ConfigRevision(), fmt.Errorf("房间密码应为 6 位数字，留空表示不设密码")
	}
	playerAuth := currentPlayerAuth
	if settings.PlayerAuth != nil {
		playerAuth = *settings.PlayerAuth
	}
	disallowPC := currentDisallowPC
	if settings.DisallowPC != nil {
		disallowPC = *settings.DisallowPC
	}

	target, ok := roomHost.(settingsHost)
	if !ok {
		return m.ConfigRevision(), fmt.Errorf("当前房间不支持在线修改")
	}
	privacy := currentPrivacy
	switch {
	case settings.Privacy != nil:
		privacy = *settings.Privacy
	case settings.FriendsOnly:
		// Older consoles only know the two-state flag. Preserve an
		// invited-only room instead of silently downgrading it to friends.
		if currentPrivacy != config.PrivacyInvited {
			privacy = config.PrivacyFriends
		}
	default:
		privacy = config.PrivacyEveryone
	}
	if err := config.ValidatePrivacy(privacy); err != nil {
		return m.ConfigRevision(), err
	}
	tags := append([]uint8(nil), settings.RoomTags...)
	tagsChanged := !equalRoomTags(currentTags, tags)
	if tagsChanged && len(tags) == 0 {
		return m.ConfigRevision(), fmt.Errorf("在线清空房间标签不受支持，请停止房间后修改配置方案")
	}

	// TanLobby applies the change in separate steps. Record every step that
	// succeeds right away so a later failure leaves the runtime and status
	// showing what actually took effect (L2); a failure message names the
	// steps that were already applied.
	tagsApplied := !tagsChanged
	infoApplied := false
	platformChanged := disallowPC != currentDisallowPC
	platformApplied := !platformChanged
	storeApplied := func() {
		m.mu.Lock()
		current := host.runtimes[index]
		if current == runtime {
			if tagsApplied {
				current.profile.RoomTags = config.RoomTags(append([]uint8(nil), tags...))
			}
			if infoApplied {
				current.profile.RoomName = settings.RoomName
				current.profile.RoomPassword = settings.RoomPassword
				current.profile.MinLevel = settings.MinLevel
				current.profile.MaxPlayers = settings.MaxPlayers
				current.profile.FriendsOnly = privacy != config.PrivacyEveryone
				current.profile.Privacy = &privacy
				current.profile.PlayerAuth = &playerAuth
			}
			if platformApplied && platformChanged {
				current.profile.DisallowPC = disallowPC
			}
			// PvP is a creation-time marker (TanCreateRoomRequest.PvP) and is
			// not part of CHANGE_ROOMINFO, so it deliberately keeps the
			// profile value.
		}
		m.syncRoomsLocked()
		if current == runtime && index >= 0 && index < len(m.status.Rooms) {
			stored := settings
			if tagsApplied {
				stored.RoomTags = append([]uint8(nil), tags...)
			} else {
				stored.RoomTags = append([]uint8(nil), currentTags...)
			}
			effectivePrivacy := privacy
			effectivePlayerAuth := playerAuth
			if !infoApplied {
				stored.RoomName = currentName
				stored.RoomPassword = currentPassword
				stored.MinLevel = currentMinLevel
				stored.MaxPlayers = currentMaxPlayers
				effectivePrivacy = currentPrivacy
				effectivePlayerAuth = currentPlayerAuth
			}
			effectiveDisallowPC := disallowPC
			if !platformApplied {
				effectiveDisallowPC = currentDisallowPC
			}
			stored.Privacy = &effectivePrivacy
			stored.FriendsOnly = effectivePrivacy != config.PrivacyEveryone
			stored.PlayerAuth = &effectivePlayerAuth
			stored.DisallowPC = &effectiveDisallowPC
			m.status.Rooms[index].Settings = &stored
		}
		m.mu.Unlock()
	}

	applyCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Apply tags first: TanLobby rejects an empty tag list, and applying it
	// before the other fields keeps a failed tag update from leaving a
	// partially-applied room change.
	if tagsChanged {
		if err := target.SetTags(applyCtx, tags); err != nil {
			return m.ConfigRevision(), err
		}
		tagsApplied = true
		storeApplied()
	}
	if err := target.ChangeRoomInfo(applyCtx, room.RoomSettings{
		Privacy:        privacy,
		MaxCount:       uint8(settings.MaxPlayers),
		ChangePassword: passwordChanged,
		NewPassword:    settings.RoomPassword,
		Slogan:         settings.RoomName,
		MinLevel:       settings.MinLevel,
		PlayerAuth:     playerAuth,
	}); err != nil {
		if tagsApplied && tagsChanged {
			return m.ConfigRevision(), fmt.Errorf("房间标签已生效，但房间信息未修改：%w", err)
		}
		return m.ConfigRevision(), err
	}
	infoApplied = true
	storeApplied()
	if platformChanged {
		platform := config.PrivacyEveryone // zero platform bit
		if disallowPC {
			platform = config.PlatformOnlyPE
		}
		// CHANGE_ROOMINFO carries privacy without the platform bit, so apply
		// the platform change afterwards to keep it final.
		if err := target.ChangePrivacy(applyCtx, privacy|platform); err != nil {
			return m.ConfigRevision(), fmt.Errorf("房间基本信息已生效，但在线修改平台位失败：%w", err)
		}
		platformApplied = true
		storeApplied()
	}

	m.mu.Lock()
	stillRunning := host.runtimes[index] == runtime
	revision := m.config.Revision()
	m.mu.Unlock()
	if !stillRunning {
		return revision, fmt.Errorf("房间已停止，在线设置未保存")
	}
	m.persist()

	m.emit("房间", fmt.Sprintf("房间 %d 已临时更新设置（人数 %d，标签 %d 个；停止房间后恢复配置方案）",
		index+1, settings.MaxPlayers, len(tags)))
	return revision, nil
}

func equalRoomTags(a, b []uint8) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func isSixDigitPassword(value string) bool {
	if len(value) != 6 {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}
