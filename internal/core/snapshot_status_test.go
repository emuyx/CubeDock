package core

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/session"
)

// The top-level room fields must describe the same highest-priority room as
// the top-level phase (online outranks retrying even when it has a higher
// index), while the error fields stay independent.
func TestSnapshotMirrorsPrimaryRoom(t *testing.T) {
	manager := newTestManager(t)
	addTestAccounts(t, manager, 2)

	manager.mu.Lock()
	manager.syncRoomsLocked()
	rooms := manager.status.Rooms
	if len(rooms) != 2 {
		manager.mu.Unlock()
		t.Fatalf("rooms = %d, want 2", len(rooms))
	}
	rooms[0].Phase = "retrying"
	rooms[0].RoomID = 111
	rooms[0].Account = "RetryBot"
	rooms[0].ProtocolID = 42
	rooms[0].ConnectedAt = "2020-01-01T00:00:00Z"
	rooms[0].RetryAt = "2020-01-01T00:00:10Z"
	rooms[0].Attempts = 3
	rooms[0].LastError = "boom"
	rooms[0].ErrorStage = "node"
	rooms[0].ErrorHint = "hint"
	rooms[1].Phase = "online"
	rooms[1].RoomID = 222
	rooms[1].Account = "OnlineBot"
	rooms[1].ProtocolID = 43
	rooms[1].ConnectedAt = "2021-01-01T00:00:00Z"
	rooms[1].Attempts = 1
	manager.mu.Unlock()

	snapshot := manager.Snapshot()
	if snapshot.Phase != "online" {
		t.Fatalf("phase = %q, want online", snapshot.Phase)
	}
	if snapshot.RoomID != 222 || snapshot.Account != "OnlineBot" || snapshot.ProtocolID != 43 ||
		snapshot.ConnectedAt != "2021-01-01T00:00:00Z" || snapshot.RetryAt != "" || snapshot.Attempts != 1 {
		t.Fatalf("top-level mirror does not match the online room: %+v", snapshot)
	}
	if !strings.Contains(snapshot.LastError, "boom") || snapshot.ErrorStage != "node" || snapshot.ErrorHint != "hint" {
		t.Fatalf("error fields changed: %q %q %q", snapshot.LastError, snapshot.ErrorStage, snapshot.ErrorHint)
	}
}

// A room that goes online and then loses its host enters retrying with an
// empty ConnectedAt so the dashboard stops counting the old uptime.
func TestRetryClearsConnectedAt(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].AutoAcceptFriends = false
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
	var mu sync.Mutex
	var hosts []*fakeRoomHost
	manager.deps.Rooms = roomOpenerFunc(func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error) {
		mu.Lock()
		defer mu.Unlock()
		host := newFakeRoomHost(uint32(900100 + len(hosts)))
		hosts = append(hosts, host)
		return host, nil
	})
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online" && rooms[0].ConnectedAt != ""
	}, "room did not reach online with ConnectedAt")

	mu.Lock()
	host := hosts[0]
	mu.Unlock()
	host.Close()

	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "retrying"
	}, "room did not enter retrying after the host closed")
	rooms := manager.Snapshot().Rooms
	if rooms[0].ConnectedAt != "" {
		t.Fatalf("ConnectedAt = %q while retrying, want empty", rooms[0].ConnectedAt)
	}
	if rooms[0].RetryAt == "" {
		t.Fatal("RetryAt is empty while retrying")
	}
	if top := manager.Snapshot(); top.ConnectedAt != "" || top.Phase != "retrying" {
		t.Fatalf("top-level retry mirror = phase %q connected_at %q", top.Phase, top.ConnectedAt)
	}

	manager.Stop()
	waitForStop(t, manager)
}
