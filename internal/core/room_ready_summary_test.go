package core

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/room"
	"github.com/emuyx/cubedock/internal/session"
)

type readyCountingHost struct {
	*fakeRoomHost
	readyCalls atomic.Int32
}

func (h *readyCountingHost) BroadcastReadyInfo() (room.ReadyInfo, error) {
	h.readyCalls.Add(1)
	return room.ReadyInfo{
		ServerAddress: "127.0.0.1|19132", NetherNetID: "12345", WebRTCCompressEnabled: true,
	}, nil
}

func TestPeriodicReadyBroadcastLogsSummaries(t *testing.T) {
	manager := newTestManager(t)
	cfg := manager.Config()
	cfg.Debug = true
	cfg.Profiles[0].ReadyBroadcastSeconds = 1
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	addTestAccounts(t, manager, 1)
	lockDir := t.TempDir()
	manager.deps.Locker = lockerFunc(func(token string) (leaseHandle, error) {
		return session.ClaimIn(lockDir, token)
	})
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	manager.deps.Auth = roomAuthenticatorFunc(func(_ context.Context, _ netease.AuthMethod, _ uint8, _ string, _ bool) (auth.RoomInfo, error) {
		return auth.RoomInfo{UserID: 1, PlayerName: "bot", ProtocolID: 43}, nil
	})
	host := &readyCountingHost{fakeRoomHost: newFakeRoomHost(900002)}
	manager.deps.Rooms = roomOpenerFunc(func(context.Context, config.Profile, auth.RoomInfo, func(string)) (RoomHost, error) {
		return host, nil
	})
	oldInterval := readyBroadcastSummaryInterval
	readyBroadcastSummaryInterval = 250 * time.Millisecond
	defer func() { readyBroadcastSummaryInterval = oldInterval }()

	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not reach online")
	waitFor(t, 10*time.Second, func() bool {
		if host.readyCalls.Load() < 2 {
			return false
		}
		for _, event := range manager.Snapshot().Events {
			if strings.Contains(event.Message, "周期 SAY_READY：过去") && strings.Contains(event.Message, "发送 ") {
				return true
			}
		}
		return false
	}, "no aggregated SAY_READY summary was logged")
	for _, event := range manager.Snapshot().Events {
		if strings.Contains(event.Message, "周期 SAY_READY：address=") ||
			strings.Contains(event.Message, "发送 SAY_READY：") {
			t.Fatalf("per-broadcast SAY_READY log leaked: %q", event.Message)
		}
	}
	manager.Stop()
	waitForStop(t, manager)
}
