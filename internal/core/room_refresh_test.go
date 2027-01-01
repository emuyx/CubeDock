package core

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/room"
	"github.com/emuyx/cubedock/internal/session"
)

func TestRoomRefreshInterval(t *testing.T) {
	cases := []struct {
		minutes int
		want    time.Duration
	}{
		{minutes: 0, want: 0},
		{minutes: 1, want: time.Minute},
		{minutes: 60, want: time.Hour},
		{minutes: 1440, want: 24 * time.Hour},
	}
	for _, test := range cases {
		profile := config.DefaultProfile()
		profile.RoomRefreshMinutes = test.minutes
		if got := roomRefreshInterval(profile); got != test.want {
			t.Fatalf("roomRefreshInterval(%d) = %s, want %s", test.minutes, got, test.want)
		}
	}

	supervisor := &roomSupervisor{refreshOverride: time.Hour}
	profile := config.DefaultProfile()
	if got := supervisor.refreshInterval(profile); got != 0 {
		t.Fatalf("disabled profile interval = %s, want 0", got)
	}
	profile.RoomRefreshMinutes = 10
	if got := supervisor.refreshInterval(profile); got != time.Hour {
		t.Fatalf("override interval = %s, want 1h", got)
	}
}

func newRefreshTestManager(t *testing.T, minutes int) (*Manager, *[]*fakeRoomHost, *sync.Mutex) {
	t.Helper()
	manager := newTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].AutoAcceptFriends = false
	cfg.Profiles[0].RoomRefreshMinutes = minutes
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
	opened := make([]*fakeRoomHost, 0, 2)
	manager.deps.Rooms = roomOpenerFunc(func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error) {
		mu.Lock()
		defer mu.Unlock()
		host := newFakeRoomHost(uint32(900001 + len(opened)))
		host.members = []room.RoomMember{{PlayerID: 7}}
		opened = append(opened, host)
		return host, nil
	})
	return manager, &opened, &mu
}

func TestRoomAutoRefreshReopensRoom(t *testing.T) {
	manager, opened, mu := newRefreshTestManager(t, 1)
	manager.rooms.refreshOverride = 2 * time.Second
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(*opened) >= 2
	}, "room was not reopened after the refresh interval")

	waitFor(t, 5*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online" &&
			rooms[0].RoomRefreshSeconds == 60 && rooms[0].NextRoomRefreshAt != ""
	}, "recreated room did not reach online with refresh status")

	mu.Lock()
	first, second := (*opened)[0], (*opened)[1]
	mu.Unlock()
	if first.closed.Load() != 1 {
		t.Fatalf("old host closed = %d, want 1", first.closed.Load())
	}
	if got := first.kicked.Load(); got != 7 {
		t.Fatalf("old host kicked player = %d, want 7", got)
	}
	if second.closed.Load() != 0 {
		t.Fatal("new host was closed while online")
	}
	if second.id == first.id {
		t.Fatalf("room ID did not change: %d", second.id)
	}

	rooms := manager.Snapshot().Rooms
	if rooms[0].RoomID != second.id {
		t.Fatalf("status room ID = %d, want %d", rooms[0].RoomID, second.id)
	}
	if rooms[0].Attempts != 1 {
		t.Fatalf("refresh incremented attempts to %d", rooms[0].Attempts)
	}
	if rooms[0].ConnectedAt == "" {
		t.Fatal("recreated room has no ConnectedAt")
	}
	if rooms[0].LastError != "" || rooms[0].RetryAt != "" {
		t.Fatalf("refresh left error/retry state: %q %q", rooms[0].LastError, rooms[0].RetryAt)
	}
	if rooms[0].RoomRefreshSeconds != 60 {
		t.Fatalf("refresh seconds = %d, want 60", rooms[0].RoomRefreshSeconds)
	}
	if rooms[0].NextRoomRefreshAt == "" {
		t.Fatal("next refresh time is empty")
	}

	manager.Stop()
	waitForStop(t, manager)
}

func TestRoomAutoRefreshDisabledByDefault(t *testing.T) {
	manager, opened, mu := newRefreshTestManager(t, 0)
	manager.rooms.refreshOverride = 200 * time.Millisecond
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not reach online")
	time.Sleep(600 * time.Millisecond)

	mu.Lock()
	count := len(*opened)
	host := (*opened)[0]
	mu.Unlock()
	if count != 1 {
		t.Fatalf("disabled refresh opened %d hosts, want 1", count)
	}
	if host.closed.Load() != 0 {
		t.Fatal("disabled refresh closed the room")
	}
	rooms := manager.Snapshot().Rooms
	if rooms[0].RoomRefreshSeconds != 0 || rooms[0].NextRoomRefreshAt != "" {
		t.Fatalf("disabled refresh status = %d/%q", rooms[0].RoomRefreshSeconds, rooms[0].NextRoomRefreshAt)
	}

	manager.Stop()
	waitForStop(t, manager)
}
