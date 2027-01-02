package core

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/session"
)

// A running room only protects the profile it is bound to; unrelated profiles
// and newly added profiles stay editable.
func TestConfigureOnlyLocksRunningProfile(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	alt := config.DefaultProfile()
	alt.ID = "alt"
	alt.Name = "备用方案"
	alt.RoomName = "备用房间"
	alt.LimboUpstream = "127.0.0.1:19134"
	cfg.Profiles = append(cfg.Profiles, alt)
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	addTestAccounts(t, manager, 1)

	manager.deps.Locker = lockerFunc(func(token string) (leaseHandle, error) {
		return session.ClaimIn(t.TempDir(), token)
	})
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	manager.deps.Auth = roomAuthenticatorFunc(func(_ context.Context, _ netease.AuthMethod, _ uint8, token string, _ bool) (auth.RoomInfo, error) {
		return auth.RoomInfo{UserID: 1, PlayerName: "bot-" + token, ProtocolID: 43}, nil
	})
	manager.deps.Rooms = roomOpenerFunc(func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error) {
		return newFakeRoomHost(900001), nil
	})

	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not reach online")

	// Editing a profile without a running room is allowed.
	unused := manager.Config()
	for index := range unused.Profiles {
		if unused.Profiles[index].ID == "alt" {
			unused.Profiles[index].RoomName = "新备用房间"
		}
	}
	if err := manager.Configure(unused); err != nil {
		t.Fatalf("editing unused profile: %v", err)
	}

	// Editing the running profile is rejected.
	running := manager.Config()
	running.Profiles[0].RoomName = "改运行中的房间"
	if err := manager.Configure(running); err == nil || !strings.Contains(err.Error(), "正在运行") {
		t.Fatalf("expected running-profile error, got %v", err)
	}

	// Global settings still require all rooms stopped.
	global := manager.Config()
	global.ReadyBroadcastSeconds = 9
	if err := manager.Configure(global); err == nil || !strings.Contains(err.Error(), "全局") {
		t.Fatalf("expected global-config error, got %v", err)
	}

	manager.Stop()
	waitForStop(t, manager)
}

// Saving a config only drops the pack precheck cache for profiles whose
// definition changed; unrelated profiles keep their probe comparison cache.
func TestConfigureKeepsPackCacheForUnchangedProfiles(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	alt := config.DefaultProfile()
	alt.ID = "alt"
	alt.Name = "备用方案"
	alt.LimboUpstream = "127.0.0.1:19134"
	cfg.Profiles = append(cfg.Profiles, alt)
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	checked := time.Now()
	manager.mu.Lock()
	manager.preparedPacks["default"] = true
	manager.packCheckedAt["default"] = checked
	manager.preparedPacks["alt"] = true
	manager.packCheckedAt["alt"] = checked
	manager.mu.Unlock()

	next := manager.Config()
	next.Profiles[1].RoomName = "改过的备用房间"
	if err := manager.Configure(next); err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	defaultKept := manager.preparedPacks["default"] && manager.packCheckedAt["default"].Equal(checked)
	altCleared := !manager.preparedPacks["alt"] && manager.packCheckedAt["alt"].IsZero()
	manager.mu.Unlock()
	if !defaultKept {
		t.Fatal("unchanged profile lost its pack cache")
	}
	if !altCleared {
		t.Fatal("changed profile kept its stale pack cache")
	}

	// A save that leaves every profile untouched keeps all caches.
	manager.mu.Lock()
	manager.preparedPacks["default"] = true
	manager.packCheckedAt["default"] = checked
	manager.mu.Unlock()
	if err := manager.Configure(manager.Config()); err != nil {
		t.Fatal(err)
	}
	manager.mu.Lock()
	defer manager.mu.Unlock()
	if !manager.preparedPacks["default"] || !manager.packCheckedAt["default"].Equal(checked) {
		t.Fatal("no-op save dropped the default profile cache")
	}
}
