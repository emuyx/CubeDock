package core

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/emuyx/cubedock/internal/config"
)

type limboLease struct {
	supervisor *roomSupervisor
	profileID  string
	once       sync.Once
}

// Release gives up one room's use of the profile's limbo process.
func (l *limboLease) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() { l.supervisor.releaseLimbo(l.profileID) })
}

// ensureLimboProcess starts the profile's limbo if it is not running. It does
// not change the reference count; callers that own a room use acquireLimbo.
func (s *roomSupervisor) ensureLimboProcess(profile config.Profile) error {
	s.manager.mu.Lock()
	group := s.limbos[profile.ID]
	if group != nil && group.process != nil {
		s.manager.mu.Unlock()
		return nil
	}
	s.manager.mu.Unlock()

	s.limboMu.Lock()
	gen := s.limboGen
	s.manager.mu.Lock()
	group = s.limbos[profile.ID]
	if group != nil && group.process != nil {
		s.manager.mu.Unlock()
		s.limboMu.Unlock()
		return nil
	}
	if group == nil {
		group = &limboGroup{wait: make(chan struct{})}
		s.limbos[profile.ID] = group
	}
	group.starting = true
	group.err = nil
	group.wait = make(chan struct{})
	s.manager.mu.Unlock()
	s.limboMu.Unlock()

	// StartLimbo can take several seconds; do not hold limboMu while it runs,
	// so Stop()/stopAllLimbos are never blocked behind a start.
	process, err := s.manager.deps.Limbo.StartLimbo(s.manager.dir, profile, s.manager.logger, func(line string) {
		s.recordLimboLine(profile.Name, line)
	})

	s.limboMu.Lock()
	stopped := s.limboGen != gen
	s.limboMu.Unlock()

	s.manager.mu.Lock()
	group.starting = false
	if err != nil {
		group.err = err
		close(group.wait)
		s.manager.mu.Unlock()
		return err
	}
	if stopped {
		group.err = errors.New("limbo 启动期间房间已全部停止")
		close(group.wait)
		s.manager.mu.Unlock()
		process.Stop()
		return group.err
	}
	group.process = process
	close(group.wait)
	s.manager.mu.Unlock()
	go s.watchLimbo(profile.ID, group, process)
	return nil
}

// reloadLimboPacks swaps the pack list for new connections. Existing limbo
// clients keep their current stage; no process restart is needed.
func (s *roomSupervisor) reloadLimboPacks(profileID, dir string) error {
	s.manager.mu.Lock()
	group := s.limbos[profileID]
	var process LimboHandle
	if group != nil {
		process = group.process
	}
	s.manager.mu.Unlock()
	if process == nil {
		return nil
	}
	reloader, ok := process.(interface {
		ReloadPacks(dir string) (int, error)
	})
	if !ok {
		return fmt.Errorf("当前 limbo 不支持热重载")
	}
	_, err := reloader.ReloadPacks(dir)
	return err
}

func (s *roomSupervisor) watchLimbo(profileID string, group *limboGroup, process LimboHandle) {
	<-process.Done()
	s.manager.mu.Lock()
	if group.process == process {
		group.process = nil
	}
	s.manager.mu.Unlock()
}

// acquireLimbo registers one room's use of a profile's limbo process, starting
// the process when needed.
func (s *roomSupervisor) acquireLimbo(profile config.Profile) (*limboLease, error) {
	for {
		s.manager.mu.Lock()
		group := s.limbos[profile.ID]
		if group != nil && group.starting {
			wait := group.wait
			s.manager.mu.Unlock()
			<-wait
			continue
		}
		if group != nil && group.process != nil {
			group.refs++
			s.manager.mu.Unlock()
			return &limboLease{supervisor: s, profileID: profile.ID}, nil
		}
		if group != nil && group.err != nil {
			// Retry a previous automatic start failure instead of pinning
			// the profile to a stale error forever.
			group.err = nil
			s.manager.mu.Unlock()
			if err := s.ensureLimboProcess(profile); err != nil {
				return nil, err
			}
			continue
		}
		s.manager.mu.Unlock()
		if err := s.ensureLimboProcess(profile); err != nil {
			return nil, err
		}
	}
}

func (s *roomSupervisor) releaseLimbo(profileID string) {
	s.manager.mu.Lock()
	group := s.limbos[profileID]
	if group == nil {
		s.manager.mu.Unlock()
		return
	}
	if group.refs > 0 {
		group.refs--
	}
	var process LimboHandle
	if group.refs == 0 && !group.starting {
		process = group.process
		delete(s.limbos, profileID)
	}
	s.manager.mu.Unlock()
	if process != nil {
		process.Stop()
	}
}

// stopAllLimbos kills every helper, used when all rooms are stopped or the
// process exits.
func (s *roomSupervisor) stopAllLimbos() {
	s.limboMu.Lock()
	s.limboGen++
	s.manager.mu.Lock()
	groups := s.limbos
	s.limbos = make(map[string]*limboGroup)
	s.manager.mu.Unlock()
	for _, group := range groups {
		if group.process != nil {
			group.process.Stop()
		}
	}
	s.limboMu.Unlock()
}

// recordLimboLine surfaces important limbo diagnostics in the console without
// forwarding the routine per-connection logs.
func (s *roomSupervisor) recordLimboLine(profileName, line string) {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "login"), strings.Contains(lower, "encryption"),
		strings.Contains(lower, "failed"), strings.Contains(lower, "panic"),
		strings.Contains(lower, "accept:"), strings.Contains(lower, "start game:"):
		level := EventLevelInfo
		if strings.Contains(lower, "failed") || strings.Contains(lower, "panic") {
			level = EventLevelWarn
		}
		s.manager.record(level, "limbo", line, 0, profileName)
	}
}
