package core

import "fmt"

const accountPasswordFile = "account-passwords.dat"

// passwordKey prefers the stable NetEase UID. Email is the fallback for
// accounts imported before their UID was resolved.
func passwordKey(record accountRecord) string {
	if record.UID != "" {
		return "uid:" + record.UID
	}
	if record.Email != "" {
		return "email:" + record.Email
	}
	return ""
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
	key := passwordKey(m.accounts[index])
	if key == "" {
		return fmt.Errorf("该账号没有 UID 或邮箱，无法保存密码")
	}
	stored, err := m.loadPasswordsLocked()
	if err != nil {
		return err
	}
	if password == "" {
		delete(stored, key)
	} else {
		stored[key] = password
	}
	return m.savePasswordsLocked(stored)
}

// AccountPassword returns the locally stored password for one account.
func (m *Manager) AccountPassword(index int) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.accounts) {
		return "", false, fmt.Errorf("账号序号无效")
	}
	key := passwordKey(m.accounts[index])
	if key == "" {
		return "", false, nil
	}
	stored, err := m.loadPasswordsLocked()
	if err != nil {
		return "", false, err
	}
	password, ok := stored[key]
	return password, ok, nil
}

func (m *Manager) deleteAccountPasswordLocked(record accountRecord) {
	key := passwordKey(record)
	if key == "" {
		return
	}
	stored, err := m.loadPasswordsLocked()
	if err != nil || len(stored) == 0 {
		return
	}
	if _, ok := stored[key]; !ok {
		return
	}
	delete(stored, key)
	_ = m.savePasswordsLocked(stored)
}
