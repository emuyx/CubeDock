package core

import (
	"os"
	"path/filepath"
	"testing"
)

type memorySecretStore struct {
	values map[string]string
}

func (s *memorySecretStore) Save(path, value string) error {
	if s.values == nil {
		s.values = make(map[string]string)
	}
	s.values[path] = value
	return nil
}

func (s *memorySecretStore) Load(path string) (string, error) {
	return s.values[path], nil
}

func (s *memorySecretStore) Description() string { return "memory" }

func TestAccountStoreUsesInjectedSecretStore(t *testing.T) {
	dir := t.TempDir()
	secrets := &memorySecretStore{}
	store := newAccountStore(dir, secrets)

	tokens := []string{"token-a", "token-b"}
	records := []accountRecord{
		{Email: "a@example.com", ProfileID: "default"},
		{Email: "b@example.com", ProfileID: "default"},
	}
	if err := store.PersistIdentity(tokens, records, nil); err != nil {
		t.Fatal(err)
	}
	if secrets.values[filepath.Join(dir, tokenFile)] == "" {
		t.Fatal("tokens were not written through the injected store")
	}
	if _, err := os.Stat(filepath.Join(dir, tokenFile)); !os.IsNotExist(err) {
		t.Fatal("token file was written directly to disk")
	}
	loaded, err := store.LoadAccounts(len(tokens), "default")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 || loaded[0].Email != "a@example.com" {
		t.Fatalf("loaded accounts = %+v", loaded)
	}

	if err := store.SavePasswords(map[string]string{"uid:1": "secret"}); err != nil {
		t.Fatal(err)
	}
	passwords, err := store.LoadPasswords()
	if err != nil {
		t.Fatal(err)
	}
	if passwords["uid:1"] != "secret" {
		t.Fatalf("passwords = %+v", passwords)
	}
}
