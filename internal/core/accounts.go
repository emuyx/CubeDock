package core

import (
	"fmt"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/platform"
)

// AccountStatus is the non-secret account metadata exposed to the console.
// The session token itself lives in the protected room-token file.
type AccountStatus struct {
	Index        int    `json:"index"`
	Email        string `json:"email"`
	Label        string `json:"label,omitempty"`
	Name         string `json:"name,omitempty"`
	UID          string `json:"uid,omitempty"`
	Level        int    `json:"level,omitempty"`
	AvatarURL    string `json:"avatar_url,omitempty"`
	Platform     string `json:"platform,omitempty"`    // legacy label
	AuthMethod   string `json:"auth_method,omitempty"` // interop / mobile_netease / mobile_4399
	ExpiresAt    string `json:"expires_at,omitempty"`  // access_token 到期时间
	ProfileError string `json:"profile_error,omitempty"`
	VerifiedAt   string `json:"verified_at,omitempty"`
	// SessionCheckedAt is the last successful credential health check; it can
	// postdate ExpiresAt when NetEase still accepts the stored session.
	SessionCheckedAt string `json:"session_checked_at,omitempty"`
	// SessionError is set when a live health check proved the session is no
	// longer accepted by NetEase (e.g. expired or logged in elsewhere).
	SessionError   string `json:"session_error,omitempty"`
	ProfileID      string `json:"profile_id,omitempty"`
	ProfileName    string `json:"profile_name,omitempty"`
	ConnectionMode string `json:"connection_mode,omitempty"`
	KeepOnline     bool   `json:"keep_online"`
}

type accountRecord struct {
	Email            string `json:"email,omitempty"`
	Label            string `json:"label,omitempty"`
	Name             string `json:"name,omitempty"`
	UID              string `json:"uid,omitempty"`
	Level            int    `json:"level,omitempty"`
	AvatarURL        string `json:"avatar_url,omitempty"`
	Platform         string `json:"platform,omitempty"`
	AuthMethod       string `json:"auth_method,omitempty"`
	ExpiresAt        string `json:"expires_at,omitempty"`
	ProfileError     string `json:"profile_error,omitempty"`
	VerifiedAt       string `json:"verified_at,omitempty"`
	SessionCheckedAt string `json:"session_checked_at,omitempty"`
	SessionError     string `json:"session_error,omitempty"`
	ProfileID        string `json:"profile_id,omitempty"`
	KeepOnline       *bool  `json:"keep_online,omitempty"`
}

// AccountMeta is supplied when a session is added or replaced.
type AccountMeta struct {
	Email        string
	Label        string
	Name         string
	UID          string
	Level        int
	AvatarURL    string
	Platform     string
	AuthMethod   string
	ExpiresAt    string
	ProfileError string
	Verified     string
	ProfileID    string
}

func (m *Manager) accountStatusesLocked() []AccountStatus {
	cfg := m.config.Config()
	keepOnlineDefault := cfg.KeepOnlineEnabled()
	out := make([]AccountStatus, len(m.accounts))
	for index, record := range m.accounts {
		status := AccountStatus{
			Index: index, Email: record.Email, Label: record.Label,
			Name: record.Name, UID: record.UID, Level: record.Level,
			AvatarURL: record.AvatarURL,
			Platform:  record.Platform, AuthMethod: record.AuthMethod,
			ExpiresAt:    record.ExpiresAt,
			ProfileError: record.ProfileError, VerifiedAt: record.VerifiedAt,
			SessionCheckedAt: record.SessionCheckedAt, SessionError: record.SessionError,
			ProfileID:  record.ProfileID,
			KeepOnline: m.accountKeepOnlineWithDefaultLocked(index, keepOnlineDefault),
		}
		if status.ProfileID == "" {
			status.ProfileID = cfg.DefaultProfileID()
		}
		if profile, ok := cfg.Profile(status.ProfileID); ok {
			status.ProfileName = profile.Name
			status.ConnectionMode = profile.ConnectionMode
		}
		out[index] = status
	}
	return out
}

// AccountProfiles resolves the profile selected by every account. It is used
// by the one-shot `-check` command, which runs before the Manager exists.
func AccountProfiles(dir string, cfg config.Config, tokenCount int, secrets platform.SecretStore) ([]config.Profile, error) {
	records, err := newAccountStore(dir, secrets).LoadAccounts(tokenCount, cfg.DefaultProfileID())
	if err != nil {
		return nil, err
	}
	profiles := make([]config.Profile, len(records))
	for index, record := range records {
		id := record.ProfileID
		if id == "" {
			id = cfg.DefaultProfileID()
		}
		profile, ok := cfg.Profile(id)
		if !ok {
			return nil, fmt.Errorf("房间 %d 选择的配置方案 %q 不存在", index+1, id)
		}
		profiles[index] = profile
	}
	return profiles, nil
}

func (m *Manager) accountKeepOnlineLocked(index int) bool {
	return m.accountKeepOnlineWithDefaultLocked(index, m.config.Config().KeepOnlineEnabled())
}

func (m *Manager) accountKeepOnlineWithDefaultLocked(index int, fallback bool) bool {
	if index >= 0 && index < len(m.accounts) && m.accounts[index].KeepOnline != nil {
		return *m.accounts[index].KeepOnline
	}
	return fallback
}

// AccountKeepOnline reports whether the account's chat/presence connection
// should stay up.
func (m *Manager) AccountKeepOnline(index int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.accountKeepOnlineLocked(index)
}

// SetAccountKeepOnline toggles the account's chat/presence connection. It is
// allowed while rooms are running; the room's chat loop picks it up within a
// couple of seconds.
func (m *Manager) SetAccountKeepOnline(index int, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.accounts) {
		return fmt.Errorf("账号序号无效")
	}
	next := append([]accountRecord(nil), m.accounts...)
	toggle := enabled
	next[index].KeepOnline = &toggle
	if err := m.store.SaveAccounts(next); err != nil {
		return err
	}
	m.accounts = next
	return nil
}

// Accounts returns a copy of the console-visible account list.
func (m *Manager) Accounts() []AccountStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.accountStatusesLocked()
}
