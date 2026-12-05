package core

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/emuyx/cubedock/internal/fileutil"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/platform"
)

// accountStore owns the account metadata, protected token file and local
// password file. It is the single place that talks to platform.SecretStore.
type accountStore struct {
	dir     string
	secrets platform.SecretStore
}

func newAccountStore(dir string, secrets platform.SecretStore) *accountStore {
	if secrets == nil {
		secrets = platform.DesktopSecret{}
	}
	return &accountStore{dir: dir, secrets: secrets}
}

func (s *accountStore) Secrets() platform.SecretStore { return s.secrets }

func (s *accountStore) accountPath() string {
	return filepath.Join(s.dir, accountFile)
}

func (s *accountStore) tokenPath() string {
	return filepath.Join(s.dir, tokenFile)
}

func (s *accountStore) passwordPath() string {
	return filepath.Join(s.dir, accountPasswordFile)
}

// LoadAccounts reads and normalises account metadata against the token count.
func (s *accountStore) LoadAccounts(tokenCount int, defaultProfileID string) ([]accountRecord, error) {
	var records []accountRecord
	changed := false
	raw, err := os.ReadFile(s.accountPath())
	switch {
	case err == nil:
		if json.Unmarshal(raw, &records) != nil {
			records = nil
			changed = true
		}
	case os.IsNotExist(err):
		changed = true
	default:
		return nil, err
	}
	for index := range records {
		if records[index].ProfileID == "" {
			records[index].ProfileID = defaultProfileID
			changed = true
		}
		if records[index].AuthMethod == "" {
			records[index].AuthMethod = string(netease.AuthInterop)
			changed = true
		}
	}
	for len(records) < tokenCount {
		records = append(records, accountRecord{Label: "未命名", ProfileID: defaultProfileID})
		changed = true
	}
	if len(records) > tokenCount {
		records = records[:tokenCount]
		changed = true
	}
	if changed {
		if err := s.SaveAccounts(records); err != nil {
			return nil, err
		}
	}
	return records, nil
}

func (s *accountStore) SaveAccounts(records []accountRecord) error {
	raw, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	return fileutil.Replace(s.accountPath(), append(raw, '\n'), 0600)
}

func (s *accountStore) SaveTokens(tokens []string) error {
	if len(tokens) == 0 {
		if err := os.Remove(s.tokenPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return s.secrets.Save(s.tokenPath(), FormatTokens(tokens))
}

// PersistIdentity writes the protected token list and account metadata, and
// restores the previous token file if the second write fails.
func (s *accountStore) PersistIdentity(tokens []string, accounts []accountRecord, previousTokens []string) error {
	if err := s.SaveTokens(tokens); err != nil {
		return err
	}
	if err := s.SaveAccounts(accounts); err != nil {
		_ = s.SaveTokens(previousTokens)
		return fmt.Errorf("保存账号信息失败: %w", err)
	}
	return nil
}

func (s *accountStore) LoadPasswords() (map[string]string, error) {
	raw, err := s.secrets.Load(s.passwordPath())
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return map[string]string{}, nil
	}
	var stored map[string]string
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, fmt.Errorf("读取本地保存密码失败: %w", err)
	}
	if stored == nil {
		stored = map[string]string{}
	}
	return stored, nil
}

func (s *accountStore) SavePasswords(stored map[string]string) error {
	raw, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return err
	}
	return s.secrets.Save(s.passwordPath(), string(append(raw, '\n')))
}
