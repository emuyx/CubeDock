package core

import (
	"errors"
	"sync"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
)

func TestConfigStoreSetRevisionAndPersistence(t *testing.T) {
	dir := t.TempDir()
	store := newConfigStore(dir, config.Defaults())
	if revision := store.Revision(); revision != 0 {
		t.Fatalf("initial revision = %d, want 0", revision)
	}

	current, revision := store.Snapshot()
	if revision != 0 || current.WebPort != config.Defaults().WebPort {
		t.Fatalf("snapshot = %+v revision=%d", current, revision)
	}
	next := current.Clone()
	next.Debug = true
	if err := store.Set(next, &revision); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got := store.Revision(); got != 1 {
		t.Fatalf("revision = %d, want 1", got)
	}
	if !store.Config().Debug {
		t.Fatal("debug was not applied")
	}
	loaded, err := config.Load(store.path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if !loaded.Debug {
		t.Fatal("saved config does not contain debug")
	}

	stale := uint64(0)
	staleConfig := store.Config()
	staleConfig.Debug = false
	if err := store.Set(staleConfig, &stale); !errors.Is(err, ErrConfigChanged) {
		t.Fatalf("stale Set error = %v, want ErrConfigChanged", err)
	}
	if !store.Config().Debug {
		t.Fatal("stale Set changed the in-memory config")
	}
}

func TestConfigStoreUpdate(t *testing.T) {
	store := newConfigStore(t.TempDir(), config.Defaults())
	if err := store.Update(func(next *config.Config) {
		next.AutoStart = true
		next.KeepAliveMinutes = 45
	}, nil); err != nil {
		t.Fatalf("Update: %v", err)
	}
	current := store.Config()
	if !current.AutoStart || current.KeepAliveMinutes != 45 {
		t.Fatalf("unexpected config: %+v", current)
	}
	if got := store.Revision(); got != 1 {
		t.Fatalf("revision = %d, want 1", got)
	}
}

func TestConfigStoreReturnsCopies(t *testing.T) {
	store := newConfigStore(t.TempDir(), config.Defaults())
	current := store.Config()
	current.Profiles[0].RoomName = "mutated"
	if got := store.Config().Profiles[0].RoomName; got == "mutated" {
		t.Fatal("Config must return a defensive copy")
	}
}

func TestConfigStoreConcurrentReadWrite(t *testing.T) {
	store := newConfigStore(t.TempDir(), config.Defaults())
	var wait sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for iteration := 0; iteration < 50; iteration++ {
				_, _ = store.Snapshot()
				_ = store.Config()
				_ = store.Revision()
			}
		}()
	}
	wait.Add(1)
	go func() {
		defer wait.Done()
		for iteration := 0; iteration < 20; iteration++ {
			next := store.Config()
			next.Debug = !next.Debug
			if err := store.Set(next, nil); err != nil {
				t.Errorf("Set: %v", err)
				return
			}
		}
	}()
	wait.Wait()
}
