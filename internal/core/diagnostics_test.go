package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/session"
)

func diagnosticsByID(checks []DiagnosticCheck) map[string]DiagnosticCheck {
	out := make(map[string]DiagnosticCheck, len(checks))
	for _, check := range checks {
		out[check.ID] = check
	}
	return out
}

func TestDiagnoseHealthyStoppedManager(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].LimboPacksDir = t.TempDir()
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	addTestAccounts(t, manager, 2)
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	lockDir := t.TempDir()
	manager.deps.Locker = lockerFunc(func(token string) (leaseHandle, error) {
		return session.ClaimIn(lockDir, token)
	})

	checks := diagnosticsByID(manager.Diagnose(context.Background(), ""))
	want := map[string]string{
		"config": DiagnosticOK, "data_dir": DiagnosticOK, "upstream": DiagnosticOK,
		"limbo": DiagnosticSkip, "packs": DiagnosticSkip, "accounts": DiagnosticOK,
		"mode": DiagnosticOK, "locks": DiagnosticOK,
	}
	for id, status := range want {
		if checks[id].Status != status {
			t.Fatalf("%s status = %q, want %q (%+v)", id, checks[id].Status, status, checks[id])
		}
	}
	for _, check := range checks {
		if check.Status == "" || check.Label == "" {
			t.Fatalf("incomplete check: %+v", check)
		}
	}
}

func TestDiagnoseReportsFailuresWithoutSideEffects(t *testing.T) {
	manager := newTestManager(t)
	limbo := filepath.Join(t.TempDir(), "limbo")
	if err := os.WriteFile(limbo, []byte("demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	packs := filepath.Join(t.TempDir(), "missing-packs")
	cfg := config.Defaults()
	cfg.LimboPath = limbo
	cfg.Profiles[0].ConnectionMode = config.ConnectionTransfer
	cfg.Profiles[0].LimboPacksDir = packs
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "", errors.New("connection refused")
	})

	checks := diagnosticsByID(manager.Diagnose(context.Background(), ""))
	if checks["upstream"].Status != DiagnosticSkip {
		t.Fatalf("upstream = %+v", checks["upstream"])
	}
	if checks["packs"].Status != DiagnosticWarn {
		t.Fatalf("packs = %+v", checks["packs"])
	}
	if checks["accounts"].Status != DiagnosticWarn {
		t.Fatalf("accounts = %+v", checks["accounts"])
	}
	if checks["locks"].Status != DiagnosticSkip {
		t.Fatalf("locks = %+v", checks["locks"])
	}
	if _, err := os.Stat(packs); !os.IsNotExist(err) {
		t.Fatal("diagnostics created the resource pack directory")
	}
}

func TestDiagnoseTransferStoppedSkipsLimboPing(t *testing.T) {
	manager := newTestManager(t)
	limbo := filepath.Join(t.TempDir(), "limbo")
	if err := os.WriteFile(limbo, []byte("demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Profiles[0].ConnectionMode = config.ConnectionTransfer
	cfg.LimboPath = limbo
	cfg.Profiles[0].LimboPacksDir = t.TempDir()
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "", errors.New("transfer diagnostics pinged the stopped intermediary")
	})

	checks := diagnosticsByID(manager.Diagnose(context.Background(), ""))
	if checks["upstream"].Status != DiagnosticSkip {
		t.Fatalf("upstream = %+v", checks["upstream"])
	}
	if checks["limbo"].Status != DiagnosticOK {
		t.Fatalf("limbo = %+v", checks["limbo"])
	}
}

func TestDiagnoseSkipsLocksWhileRunning(t *testing.T) {
	manager := newTestManager(t)
	addTestAccounts(t, manager, 1)
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	manager.mu.Lock()
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: config.DefaultProfile(), done: make(chan struct{})}
	manager.mu.Unlock()
	defer func() {
		manager.mu.Lock()
		delete(manager.rooms.runtimes, 0)
		manager.mu.Unlock()
	}()
	manager.deps.Locker = lockerFunc(func(string) (leaseHandle, error) {
		t.Fatal("diagnostics claimed a session lock while running")
		return nil, nil
	})

	checks := diagnosticsByID(manager.Diagnose(context.Background(), ""))
	if checks["locks"].Status != DiagnosticSkip {
		t.Fatalf("locks = %+v", checks["locks"])
	}
}

func TestDiagnoseReportsBusyAndBrokenLocks(t *testing.T) {
	manager := newTestManager(t)
	addTestAccounts(t, manager, 2)
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	manager.deps.Locker = lockerFunc(func(token string) (leaseHandle, error) {
		if token == "token-00" {
			return nil, session.ErrTokenBusy
		}
		return nil, errors.New("lock directory unavailable")
	})

	checks := diagnosticsByID(manager.Diagnose(context.Background(), ""))
	if checks["locks"].Status != DiagnosticFail {
		t.Fatalf("locks = %+v", checks["locks"])
	}
}

// Multiple profiles must be pinged concurrently: a serial loop would never
// start the second ping while the first one is waiting on the barrier.
func TestDiagnosticUpstreamPingsProfilesConcurrently(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	first := cfg.Profiles[0]
	second := config.DefaultProfile()
	second.ID = "second"
	second.Name = "第二方案"
	second.Upstream = "127.0.0.1:19134"
	second.LimboUpstream = "127.0.0.1:19135"
	cfg.Profiles = append(cfg.Profiles, second)
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}

	started := make(chan string, 2)
	release := make(chan struct{})
	var once sync.Once
	releaseAll := func() { once.Do(func() { close(release) }) }
	defer releaseAll()
	manager.deps.Pinger = pingerFunc(func(ctx context.Context, profile config.Profile) (string, error) {
		started <- profile.Name
		select {
		case <-release:
			if profile.Name == second.Name {
				return "v-second", nil
			}
			return "v-first", nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})

	done := make(chan []DiagnosticCheck, 1)
	go func() { done <- manager.Diagnose(context.Background(), "") }()
	for count := 0; count < 2; count++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d ping(s) started before timeout; pings are not concurrent", count)
		}
	}
	releaseAll()

	var checks []DiagnosticCheck
	select {
	case checks = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("diagnose did not finish")
	}
	upstream := diagnosticsByID(checks)["upstream"]
	if upstream.Status != DiagnosticOK {
		t.Fatalf("upstream = %+v", upstream)
	}
	firstPos := strings.Index(upstream.Detail, first.Name)
	secondPos := strings.Index(upstream.Detail, second.Name)
	if firstPos < 0 || secondPos < 0 || firstPos > secondPos {
		t.Fatalf("details are not in profile order: %q", upstream.Detail)
	}
}
