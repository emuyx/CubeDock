package engine

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/platform"
)

func TestLoadTokensBootstrapAndReload(t *testing.T) {
	dir := t.TempDir()
	store := platform.DesktopSecret{}
	bootstrap := core.FormatTokens([]string{"token-a", "token-b"})

	tokens, err := LoadTokens(dir, store, bootstrap)
	if err != nil {
		t.Fatalf("LoadTokens bootstrap: %v", err)
	}
	if want := []string{"token-a", "token-b"}; !reflect.DeepEqual(tokens, want) {
		t.Fatalf("LoadTokens = %v, want %v", tokens, want)
	}

	reloaded, err := LoadTokens(dir, store, "")
	if err != nil {
		t.Fatalf("LoadTokens reload: %v", err)
	}
	if !reflect.DeepEqual(reloaded, tokens) {
		t.Fatalf("reloaded tokens = %v, want %v", reloaded, tokens)
	}
}

func TestNewStartsAndStops(t *testing.T) {
	dir := t.TempDir()
	eng, err := New(Options{DataDir: dir, Config: config.Defaults()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if eng.Snapshot().Phase == "" {
		t.Fatal("Snapshot phase is empty")
	}
	if eng.Dir() != dir {
		t.Fatalf("Dir = %q, want %q", eng.Dir(), dir)
	}
	eng.Shutdown(2 * time.Second)
	if err := eng.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

type blockingAuth struct {
	started chan struct{}
	release chan struct{}
}

func (a blockingAuth) PrepareRoom(context.Context, netease.AuthMethod, uint8, string, bool) (auth.RoomInfo, error) {
	select {
	case a.started <- struct{}{}:
	default:
	}
	<-a.release
	return auth.RoomInfo{}, errors.New("released")
}

type stubPinger struct{}

func (stubPinger) PingUpstream(context.Context, config.Profile) (string, error) {
	return "1.21.130.0", nil
}

type noopLocker struct{}

func (noopLocker) Claim(string) (platform.Lease, error) { return noopLease{}, nil }

type noopLease struct{}

func (noopLease) Release() {}

// A room that refuses to finish authentication after Stop must not make Close
// block forever once Shutdown has already timed out.
func TestShutdownTimeoutBoundsClose(t *testing.T) {
	dir := t.TempDir()
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseBlock := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseBlock()

	manager, err := core.NewWithDependencies(dir, config.Defaults(), nil, nil, core.Dependencies{
		Locker: noopLocker{},
		Auth:   blockingAuth{started: started, release: release},
		Pinger: stubPinger{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddAccount("token-0", core.AccountMeta{Name: "A", AuthMethod: "interop"}); err != nil {
		t.Fatal(err)
	}
	if err := manager.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("room never reached authentication")
	}

	eng := &Engine{Manager: manager}
	shutdownStart := time.Now()
	eng.Shutdown(100 * time.Millisecond)
	if elapsed := time.Since(shutdownStart); elapsed > 2*time.Second {
		t.Fatalf("Shutdown took %s, want bounded", elapsed)
	}
	eng.stuckMu.Lock()
	stuck := append([]int(nil), eng.stuckRooms...)
	eng.stuckMu.Unlock()
	if !reflect.DeepEqual(stuck, []int{0}) {
		t.Fatalf("stuck rooms = %v, want [0]", stuck)
	}

	closeStart := time.Now()
	if err := eng.Close(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(closeStart); elapsed > 3*time.Second {
		t.Fatalf("Close blocked for %s after a timed-out Shutdown", elapsed)
	}

	// Release the blocked authentication and let the runtime exit before
	// TempDir cleanup.
	releaseBlock()
	done := make(chan struct{})
	go func() {
		manager.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("runtime did not exit after the blocker was released")
	}
}
