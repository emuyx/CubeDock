package core

import (
	"log"
	"sync"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
)

type blockingLimboRunner struct {
	started chan config.Profile
	release chan struct{}
	mu      sync.Mutex
	stops   int
}

func (b *blockingLimboRunner) start(_ string, profile config.Profile, _ *log.Logger, _ func(string)) (LimboHandle, error) {
	b.started <- profile
	<-b.release
	done := make(chan struct{})
	var once sync.Once
	return &limboProcess{done: done, cleanup: func() {
		once.Do(func() {
			b.mu.Lock()
			b.stops++
			b.mu.Unlock()
			close(done)
		})
	}}, nil
}

func (b *blockingLimboRunner) stopCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.stops
}

func TestStopAllLimbosDoesNotWaitForStart(t *testing.T) {
	manager := newTestManager(t)
	cfg := config.Defaults()
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	runner := &blockingLimboRunner{started: make(chan config.Profile, 1), release: make(chan struct{})}
	manager.deps.Limbo = limboRunnerFunc(runner.start)

	startDone := make(chan error, 1)
	go func() {
		startDone <- manager.rooms.ensureLimboProcess(cfg.Profiles[0])
	}()
	<-runner.started

	stopReturned := make(chan struct{})
	go func() {
		manager.rooms.stopAllLimbos()
		close(stopReturned)
	}()
	select {
	case <-stopReturned:
	case <-time.After(time.Second):
		t.Fatal("stopAllLimbos blocked behind limbo start")
	}

	close(runner.release)
	if err := <-startDone; err == nil {
		t.Fatal("expected limbo start to be discarded after stopAllLimbos")
	}
	if got := runner.stopCount(); got != 1 {
		t.Fatalf("started limbo was not stopped: stops = %d", got)
	}
}
