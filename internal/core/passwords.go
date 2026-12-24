package core

import "fmt"

const accountPasswordFile = "account-passwords.dat"

// passwordKeys lists the lookup keys for one account: the stable NetEase UID
// first, then email for accounts imported before their UID was resolved.
func passwordKeys(record accountRecord) []string {
	keys := make([]string, 0, 2)
	if record.UID != "" {
		keys = append(keys, "uid:"+record.UID)
	}
	if record.Email != "" {
		keys = append(keys, "email:"+record.Email)
	}
	return keys
}

// passwordKey prefers the stable NetEase UID. Email is the fallback for
// accounts imported before their UID was resolved.
func passwordKey(record accountRecord) string {
	keys := passwordKeys(record)
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func (m *Manager) loadPasswordsLocked() (map[string]string, error) {
	return m.store.LoadPasswords()
}

func (m *Manager) savePasswordsLocked(stored map[string]string) error {
	return m.store.SavePasswords(stored)
}

// SaveAccountPassword stores or clears the optional local password for one
// account. The file is DPAPI-protected on Windows and 0600 elsewhere.
func (m *Manager) SaveAccountPassword(index int, password string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.accounts) {
		return fmt.Errorf("账号序号无效")
	}
	keys := passwordKeys(m.accounts[index])
	if len(keys) == 0 {
		return fmt.Errorf("该账号没有 UID 或邮箱，无法保存密码")
	}
	stored, err := m.loadPasswordsLocked()
	if err != nil {
		return err
	}
	if password == "" {
		for _, key := range keys {
			delete(stored, key)
		}
	} else {
		stored[keys[0]] = password
		// Drop a stale entry stored under the other key for the same account
		// (for example email before the UID was resolved).
		for _, key := range keys[1:] {
			delete(stored, key)
		}
	}
	return m.savePasswordsLocked(stored)
}

// AccountPassword returns the locally stored password for one account. It
// checks the UID key and falls back to the email key so a password saved before
// the UID was resolved still works after the UID is filled in.
func (m *Manager) AccountPassword(index int) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.accounts) {
		return "", false, fmt.Errorf("账号序号无效")
	}
	keys := passwordKeys(m.accounts[index])
	if len(keys) == 0 {
		return "", false, nil
	}
	stored, err := m.loadPasswordsLocked()
	if err != nil {
		return "", false, err
	}
	for _, key := range keys {
		if password, ok := stored[key]; ok {
			return password, true, nil
		}
	}
	return "", false, nil
}

func (m *Manager) deleteAccountPasswordLocked(record accountRecord) {
	keys := passwordKeys(record)
	if len(keys) == 0 {
		return
	}
	stored, err := m.loadPasswordsLocked()
	if err != nil || len(stored) == 0 {
		return
	}
	changed := false
	for _, key := range keys {
		if _, ok := stored[key]; ok {
			delete(stored, key)
			changed = true
		}
	}
	if changed {
		_ = m.savePasswordsLocked(stored)
	}
}
