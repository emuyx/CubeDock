package core

import (
	"path/filepath"
	"sync"

	"github.com/emuyx/cubedock/internal/config"
)

// configStore owns the active configuration, its revision and the config.json
// write path. It is a leaf lock: Manager may read or commit while holding mu,
// but the store never calls back into the Manager. Separating it keeps status
// snapshots and room sync from depending on the manager state lock for config
// cloning.
type configStore struct {
	mu       sync.RWMutex
	path     string
	cfg      config.Config
	revision uint64
}

func newConfigStore(dir string, initial config.Config) *configStore {
	return &configStore{
		path: filepath.Join(dir, "config.json"),
		cfg:  initial.Clone(),
	}
}

// Snapshot returns a defensive copy and the revision it belongs to.
func (s *configStore) Snapshot() (config.Config, uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Clone(), s.revision
}

// Config returns a defensive copy of the current configuration.
func (s *configStore) Config() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Clone()
}

// Revision returns the current configuration revision.
func (s *configStore) Revision() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

// Set persists next after checking the optional expected revision. The caller
// owns validation and cross-domain checks; the store handles the revision CAS,
// the crash-safe file write and the in-memory swap.
func (s *configStore) Set(next config.Config, expected *uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if expected != nil && *expected != s.revision {
		return ErrConfigChanged
	}
	if err := config.Save(s.path, next); err != nil {
		return err
	}
	s.cfg = next.Clone()
	s.revision++
	return nil
}

// Update mutates a clone, persists it and bumps the revision. It is used for
// toggles that do not need full validation, such as debug logging.
func (s *configStore) Update(mutate func(*config.Config), expected *uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if expected != nil && *expected != s.revision {
		return ErrConfigChanged
	}
	next := s.cfg.Clone()
	mutate(&next)
	if err := config.Save(s.path, next); err != nil {
		return err
	}
	s.cfg = next
	s.revision++
	return nil
}
