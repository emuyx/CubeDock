package core

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/session"
)

// installDefaultRoomDeps wires the manager seams shared by the room-core
// review regression tests: session locks in a temp dir, a reachable upstream
// ping, a successful authorization and the provided room host factory.
func installDefaultRoomDeps(t *testing.T, manager *Manager, info auth.RoomInfo, open func() (RoomHost, error)) {
	t.Helper()
	lockDir := t.TempDir()
	manager.deps.Locker = lockerFunc(func(token string) (leaseHandle, error) {
		return session.ClaimIn(lockDir, token)
	})
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	manager.deps.Auth = roomAuthenticatorFunc(func(context.Context, netease.AuthMethod, uint8, string, bool) (auth.RoomInfo, error) {
		return info, nil
	})
	manager.deps.Rooms = roomOpenerFunc(func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error) {
		return open()
	})
}

func hasRoomEvent(manager *Manager, want string) bool {
	for _, event := range manager.Snapshot().Events {
		if event.Message == want {
			return true
		}
	}
	return false
}

// acceptSettingsHost is a room host whose Accept returns connections fed by
// the test, and which supports online settings updates.
type acceptSettingsHost struct {
	*recordingSettingsHost
	accepts chan net.Conn
}

func (h *acceptSettingsHost) Accept() (net.Conn, error) {
	select {
	case conn := <-h.accepts:
		return conn, nil
	case <-h.done:
		return nil, net.ErrClosed
	}
}

// L1: after an online settings change the accept loop enforces the new max
// players immediately instead of the count captured when the room opened.
func TestOnlineMaxPlayersChangeAppliesToNewConnections(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].AutoAcceptFriends = false
	cfg.Profiles[0].MaxPlayers = 2
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	addTestAccounts(t, manager, 1)
	host := &acceptSettingsHost{
		recordingSettingsHost: &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(4242)},
		accepts:               make(chan net.Conn),
	}
	installDefaultRoomDeps(t, manager, auth.RoomInfo{UserID: 1, PlayerName: "bot", ProtocolID: 43}, func() (RoomHost, error) {
		return host, nil
	})
	if err := manager.StartAccount(0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not reach online")

	profile := cfg.Profiles[0]
	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName:     profile.RoomName,
		RoomPassword: profile.RoomPassword,
		MinLevel:     profile.MinLevel,
		MaxPlayers:   4,
	}); err != nil {
		t.Fatal(err)
	}

	// With the new limit (4) three guests are full; the old limit (2) would
	// report "最多 1 位玩家".
	manager.updateRoom(0, func(status *RoomStatus) { status.Players = 3 })
	client, server := net.Pipe()
	host.accepts <- server
	waitFor(t, 5*time.Second, func() bool {
		return hasRoomEvent(manager, "房间已满（最多 3 位玩家），拒绝了一个新连接")
	}, "accept loop did not use the updated max players")
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := client.Read(make([]byte, 1)); err == nil {
		t.Fatal("full-room connection was not closed")
	}
	_ = client.Close()

	// Two guests now fit: the connection passes the capacity check and only
	// fails later on the unexpected connection type.
	manager.updateRoom(0, func(status *RoomStatus) { status.Players = 2 })
	client, server = net.Pipe()
	host.accepts <- server
	waitFor(t, 5*time.Second, func() bool {
		return hasRoomEvent(manager, "收到非预期的连接类型，已关闭")
	}, "updated capacity did not admit the next connection")
	_ = client.Close()
	waitFor(t, 5*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Players == 2
	}, "player count was not restored after the rejected connection")

	manager.Stop()
	waitForStop(t, manager)
}

// L3: stopping a room clears the transfer-node diagnostics of the last run.
func TestFinishRuntimeClearsTransferNodeFields(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].AutoAcceptFriends = false
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	addTestAccounts(t, manager, 1)
	host := newFakeRoomHost(4243)
	installDefaultRoomDeps(t, manager, auth.RoomInfo{
		UserID: 1, PlayerName: "bot", ProtocolID: 43,
		TransferNodeID: 42, TransferNodeType: "dockerB", TransferNodeStatus: 2,
	}, func() (RoomHost, error) { return host, nil })
	if err := manager.StartAccount(0); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not reach online")
	online := manager.Snapshot().Rooms[0]
	if online.TransferNodeID != 42 || online.TransferNodeType != "dockerB" ||
		online.TransferNodeStatus != 2 || online.ReadyBroadcastSeconds == 0 {
		t.Fatalf("online node fields = %+v", online)
	}

	manager.Stop()
	waitForStop(t, manager)
	stopped := manager.Snapshot().Rooms[0]
	if stopped.TransferNodeID != 0 || stopped.TransferNodeType != "" ||
		stopped.TransferNodeStatus != 0 || stopped.ReadyBroadcastSeconds != 0 {
		t.Fatalf("transfer node fields left after stop: %+v", stopped)
	}
}

// L4: the retry backoff doubles per failure, is jittered within ±20% and
// never exceeds the 90s cap.
func TestRetryBackoffAppliesBoundedJitter(t *testing.T) {
	cases := []struct {
		name     string
		retry    int
		failures int
		fraction float64
		want     time.Duration
	}{
		{name: "first failure lowest jitter", retry: 5, failures: 1, fraction: 0, want: 4 * time.Second},
		{name: "first failure highest jitter", retry: 5, failures: 1, fraction: 1, want: 6 * time.Second},
		{name: "second failure doubles", retry: 5, failures: 2, fraction: 0.5, want: 10 * time.Second},
		{name: "cap before jitter", retry: 5, failures: 20, fraction: 0, want: 72 * time.Second},
		{name: "jitter never exceeds cap", retry: 5, failures: 20, fraction: 1, want: 90 * time.Second},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := retryBackoff(testCase.retry, testCase.failures, testCase.fraction)
			if got != testCase.want {
				t.Fatalf("retryBackoff(%d, %d, %v) = %s, want %s",
					testCase.retry, testCase.failures, testCase.fraction, got, testCase.want)
			}
		})
	}
	// The jitter must actually spread rooms that fail together.
	if retryBackoff(5, 1, 0.1) == retryBackoff(5, 1, 0.9) {
		t.Fatal("retryBackoff ignores the jitter fraction")
	}
	for _, fraction := range []float64{0, 0.25, 0.5, 0.75, 1} {
		if got := retryBackoff(5, 10, fraction); got < 72*time.Second || got > 90*time.Second {
			t.Fatalf("retryBackoff capped delay = %s for fraction %v, want within [72s, 90s]", got, fraction)
		}
	}
}

// L6: rolling back a partially started set of rooms waits against one shared
// deadline instead of one timeout per room.
func TestStartRollbackWaitsAgainstOneSharedDeadline(t *testing.T) {
	manager := newTestManager(t)
	supervisor := manager.rooms
	for index := 0; index < 3; index++ {
		supervisor.runtimes[index] = &roomRuntime{index: index, done: make(chan struct{})}
	}
	started := time.Now()
	supervisor.waitRollback([]int{0, 1, 2}, 200*time.Millisecond)
	elapsed := time.Since(started)
	if elapsed < 180*time.Millisecond {
		t.Fatalf("waitRollback returned after %s, before the shared deadline", elapsed)
	}
	if elapsed > 450*time.Millisecond {
		t.Fatalf("waitRollback took %s for 3 rooms; want one ~200ms shared budget, not 3×200ms", elapsed)
	}
}
