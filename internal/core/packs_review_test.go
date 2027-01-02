package core

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/limboruntime"
)

func hasEventContaining(manager *Manager, fragment string) bool {
	for _, event := range manager.Snapshot().Events {
		if strings.Contains(event.Message, fragment) {
			return true
		}
	}
	return false
}

func newPackReviewManager(t *testing.T) (*Manager, config.Profile) {
	t.Helper()
	manager := newTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].ConnectionMode = config.ConnectionTransfer
	cfg.Profiles[0].LimboAutoPullPacks = true
	cfg.Profiles[0].AutoAcceptFriends = false
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	return manager, manager.config.Config().Profiles[0]
}

// T1: an automatic pack pull inherits a deadline, so a hung backend cannot
// stall prepareProfile (and its prep lock) until the user stops the room.
func TestPrepareProfileAutoPullHasDeadline(t *testing.T) {
	oldPull := packPullTimeout
	packPullTimeout = 50 * time.Millisecond
	t.Cleanup(func() { packPullTimeout = oldPull })

	manager, profile := newPackReviewManager(t)
	deadlineSeen := false
	manager.deps.Packs = packPullerFunc(func(ctx context.Context, _ config.Profile, _, _ string) (string, error) {
		_, deadlineSeen = ctx.Deadline()
		<-ctx.Done()
		return "", ctx.Err()
	})
	start := time.Now()
	if err := manager.rooms.prepareProfile(context.Background(), profile); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("prepareProfile blocked %s; the pull has no deadline", elapsed)
	}
	if !deadlineSeen {
		t.Fatal("automatic pull context had no deadline")
	}
	if !hasEventContaining(manager, "自动拉取后端资源包失败") {
		t.Fatalf("missing pull failure event: %+v", manager.Snapshot().Events)
	}
}

// T3/E2: an incomplete probe never triggers a pull or refreshes the recheck
// window; it only records a warning. The probe goes through the injected
// PackProber instead of calling limbo directly.
func TestPrepareProfileSkipsIncompleteProbe(t *testing.T) {
	manager, profile := newPackReviewManager(t)
	oldChecked := time.Now().Add(-2 * packRecheckInterval)
	manager.mu.Lock()
	manager.preparedPacks[profile.ID] = true
	manager.packCheckedAt[profile.ID] = oldChecked
	manager.mu.Unlock()

	pullCalled := false
	manager.deps.Packs = packPullerFunc(func(context.Context, config.Profile, string, string) (string, error) {
		pullCalled = true
		return "", nil
	})
	probed := false
	manager.deps.PackProber = packProberFunc(func(context.Context, config.Profile, string, string) (limboruntime.PackList, error) {
		probed = true
		return limboruntime.PackList{
			Infos:    []limboruntime.PackInfo{{UUID: "cccccccc-cccc-cccc-cccc-cccccccccccc", Version: "1.0.0"}},
			Complete: false,
		}, nil
	})

	if err := manager.rooms.prepareProfile(context.Background(), profile); err != nil {
		t.Fatal(err)
	}
	if !probed {
		t.Fatal("prepareProfile did not use the injected PackProber")
	}
	if pullCalled {
		t.Fatal("an incomplete probe triggered a pack pull")
	}
	if !hasEventContaining(manager, "探测后端资源包未完成") {
		t.Fatalf("missing incomplete-probe warning: %+v", manager.Snapshot().Events)
	}
	manager.mu.Lock()
	checkedAt := manager.packCheckedAt[profile.ID]
	manager.mu.Unlock()
	if !checkedAt.Equal(oldChecked) {
		t.Fatalf("incomplete probe refreshed packCheckedAt to %s, want %s", checkedAt, oldChecked)
	}
}

// E2/T3: a complete probe reporting a missing pack triggers the pull through
// the injected puller and refreshes the recheck window.
func TestPrepareProfileRepullsOnCompleteMissingProbe(t *testing.T) {
	manager, profile := newPackReviewManager(t)
	manager.mu.Lock()
	manager.preparedPacks[profile.ID] = true
	manager.packCheckedAt[profile.ID] = time.Now().Add(-2 * packRecheckInterval)
	manager.mu.Unlock()

	var pulled atomic.Int32
	manager.deps.Packs = packPullerFunc(func(context.Context, config.Profile, string, string) (string, error) {
		pulled.Add(1)
		return `{"pulled":1}`, nil
	})
	manager.deps.PackProber = packProberFunc(func(context.Context, config.Profile, string, string) (limboruntime.PackList, error) {
		return limboruntime.PackList{
			Infos:    []limboruntime.PackInfo{{UUID: "cccccccc-cccc-cccc-cccc-cccccccccccc", Version: "2.0.0"}},
			Complete: true,
		}, nil
	})

	if err := manager.rooms.prepareProfile(context.Background(), profile); err != nil {
		t.Fatal(err)
	}
	if pulled.Load() != 1 {
		t.Fatalf("pull calls = %d, want 1", pulled.Load())
	}
	if !hasEventContaining(manager, "检测到后端资源包变化") {
		t.Fatalf("missing pack-change event: %+v", manager.Snapshot().Events)
	}
	manager.mu.Lock()
	checkedAt := manager.packCheckedAt[profile.ID]
	manager.mu.Unlock()
	if time.Since(checkedAt) > time.Minute {
		t.Fatal("successful pull did not refresh packCheckedAt")
	}
}

// T3: the manual pack check rejects an incomplete probe instead of reporting
// a bogus zero-missing result.
func TestCheckResourcePacksRejectsIncompleteProbe(t *testing.T) {
	manager, _ := newPackReviewManager(t)
	manager.deps.PackProber = packProberFunc(func(context.Context, config.Profile, string, string) (limboruntime.PackList, error) {
		return limboruntime.PackList{
			Infos:    []limboruntime.PackInfo{{UUID: "cccccccc-cccc-cccc-cccc-cccccccccccc", Version: "1.0.0"}},
			Complete: false,
		}, nil
	})
	result, err := manager.CheckResourcePacks(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "未完成") {
		t.Fatalf("err = %v, want an incomplete-probe error", err)
	}
	if len(result.Upstream) != 1 {
		t.Fatalf("partial upstream list was not reported: %+v", result)
	}
	if len(result.Missing) != 0 || len(result.Extra) != 0 {
		t.Fatalf("partial probe produced a comparison: %+v", result)
	}
}
