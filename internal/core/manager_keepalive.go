package core

import "time"

// keepAliveLoop periodically runs live credential health checks for idle
// accounts (accounts whose room is not active). Accounts with a running room
// are skipped inside checkIdleAccounts; their room loop authenticates and
// renews the session itself.
func (m *Manager) keepAliveLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	last := time.Now()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-m.exit:
			return
		case now := <-ticker.C:
			m.mu.Lock()
			cfg := m.config.Config()
			m.mu.Unlock()
			if !cfg.KeepAlive {
				continue
			}
			minutes := cfg.KeepAliveMinutes
			if minutes < 5 {
				minutes = 30
			}
			if now.Sub(last) < time.Duration(minutes)*time.Minute {
				continue
			}
			last = now
			m.keepAliveIdleAccounts()
		}
	}
}

// keepAliveIdleAccounts runs one pass of the idle-account health check. It is
// kept as a small wrapper for tests and callers; the work is shared with the
// startup health check in checkIdleAccounts.
func (m *Manager) keepAliveIdleAccounts() {
	m.checkIdleAccounts(m.ctx)
}
