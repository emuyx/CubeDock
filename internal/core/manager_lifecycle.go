// Package core owns CubeDock's room lifecycle, account list and event log. It
// has no HTTP dependencies so the console is only one possible front end.
package core

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
)

// ErrRoomRunning means an account already has a room runtime.
var ErrRoomRunning = errors.New("该房间已经在运行")

// StartAccount starts one account's room without touching any other room.
func (m *Manager) StartAccount(index int) error { return m.rooms.StartAccount(index) }

// Start starts every account that is not already running.
func (m *Manager) Start() error { return m.rooms.Start() }

// StopAccount asks one room to shut down without affecting other rooms.
func (m *Manager) StopAccount(index int) error { return m.rooms.StopAccount(index) }

// SetAutoFriendMembers toggles the one-shot per-room auto friend request
// switch. It only applies while the room is running and resets on stop.
func (m *Manager) SetAutoFriendMembers(index int, enabled bool) error {
	return m.rooms.SetAutoFriendMembers(index, enabled)
}

// Stop asks every room to shut down.
func (m *Manager) Stop() { m.rooms.Stop() }

// RestartAccount stops one room and starts it again.
func (m *Manager) RestartAccount(index int) error { return m.rooms.RestartAccount(index) }

// Wait blocks until no room runtime remains.
func (m *Manager) Wait() { m.rooms.Wait() }

// resolveAccountLocked returns the profile, token and auth method for one account.
// Callers must hold m.mu.
func (m *Manager) resolveAccountLocked(index int) (config.Profile, string, netease.AuthMethod, error) {
	if index < 0 || index >= len(m.tokens) {
		return config.Profile{}, "", netease.AuthInterop, fmt.Errorf("账号序号无效")
	}
	record := m.accounts[index]
	cfg := m.config.Config()
	profileID := record.ProfileID
	if profileID == "" {
		profileID = cfg.DefaultProfileID()
	}
	profile, ok := cfg.Profile(profileID)
	if !ok {
		return config.Profile{}, "", netease.AuthInterop, fmt.Errorf("房间 %d 选择的配置方案 %q 不存在", index+1, profileID)
	}
	method := netease.AuthInterop
	if record.AuthMethod != "" {
		parsed, err := netease.ParseAuthMethod(record.AuthMethod)
		if err != nil {
			return config.Profile{}, "", netease.AuthInterop, fmt.Errorf("房间 %d 的登录方式无效：%w", index+1, err)
		}
		method = parsed
	}
	return profile, m.tokens[index], method, nil
}

// packIdentity picks an account assigned to the profile for pack pulls, falling
// back to the shared bot identity when the profile is unused.
func (m *Manager) packIdentity(profileID string) (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fallback := m.config.Config().DefaultProfileID()
	for _, record := range m.accounts {
		id := record.ProfileID
		if id == "" {
			id = fallback
		}
		if id != profileID {
			continue
		}
		name := strings.TrimSpace(record.Name)
		uid := strings.TrimSpace(record.UID)
		if name != "" || uid != "" {
			if name == "" {
				name = "CubeDockPackBot"
			}
			if uid == "" {
				uid = "1000000000"
			}
			return name, uid
		}
	}
	return "CubeDockPackBot", "1000000000"
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func playerLabel(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "未知玩家"
	}
	return name
}

func shortDuration(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d 秒", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分 %d 秒", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%d 时 %d 分", int(d.Hours()), int(d.Minutes())%60)
}

// roomOccupancy returns the current guest count for console messages. The host
// bot occupies one slot, so the guest capacity is maxPlayers-1.
func (m *Manager) roomOccupancy(index, maxPlayers int) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.status.Rooms) {
		return ""
	}
	return fmt.Sprintf("（房间在线 %d/%d）", m.status.Rooms[index].Players, maxPlayers-1)
}

type roomLog struct {
	manager *Manager
	index   int
	profile string
}

func (l roomLog) record(level, message string) {
	l.manager.record(level, fmt.Sprintf("房间 %d", l.index+1), message, l.index+1, l.profile)
}

func (l roomLog) event(message string) { l.record(EventLevelInfo, message) }

func (l roomLog) warn(message string) { l.record(EventLevelWarn, message) }

func (l roomLog) error(message string) { l.record(EventLevelError, message) }

func (l roomLog) debug(message string) { l.record(EventLevelDebug, message) }
