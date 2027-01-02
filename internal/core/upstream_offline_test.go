package core

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
)

// When the backend Minecraft server stops answering pings, the room enters
// upstream_offline with the upstream stage and hint (warning event), and the
// guidance is cleared once the server answers again.
func TestUpstreamOfflineStageHintAndRecovery(t *testing.T) {
	oldInterval := upstreamPingInterval
	upstreamPingInterval = 20 * time.Millisecond
	t.Cleanup(func() { upstreamPingInterval = oldInterval })

	manager, _, _ := newRefreshTestManager(t, 0)
	var offline atomic.Bool
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		if offline.Load() {
			return "", errors.New("dial tcp: connection refused")
		}
		return "1.21.130.0", nil
	})
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not reach online")

	offline.Store(true)
	waitFor(t, 5*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "upstream_offline"
	}, "room did not enter upstream_offline")
	room := manager.Snapshot().Rooms[0]
	if room.ErrorStage != ErrorStageUpstream {
		t.Fatalf("error stage = %q, want %q", room.ErrorStage, ErrorStageUpstream)
	}
	if room.ErrorHint != roomErrorHints[ErrorStageUpstream] {
		t.Fatalf("error hint = %q", room.ErrorHint)
	}
	if room.LastError == "" || room.UpstreamOnline {
		t.Fatalf("offline status = %+v", room)
	}
	found := false
	for _, event := range manager.Snapshot().Events {
		if event.Message == "上游服务器不可达，等待恢复" {
			found = true
			if event.Level != EventLevelWarn {
				t.Fatalf("offline event level = %q, want warn", event.Level)
			}
		}
	}
	if !found {
		t.Fatal("missing upstream offline event")
	}

	offline.Store(false)
	waitFor(t, 5*time.Second, func() bool {
		rooms := manager.Snapshot().Rooms
		return len(rooms) == 1 && rooms[0].Phase == "online"
	}, "room did not recover to online")
	room = manager.Snapshot().Rooms[0]
	if room.ErrorStage != "" || room.ErrorHint != "" || room.LastError != "" {
		t.Fatalf("recovery left offline guidance: %+v", room)
	}

	manager.Stop()
	waitForStop(t, manager)
}
