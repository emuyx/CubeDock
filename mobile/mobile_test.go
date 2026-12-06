package mobile

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type memorySecretStore struct {
	mu    sync.Mutex
	data  map[string]string
	loads int
}

func (m *memorySecretStore) Save(path, value string) error {
	m.mu.Lock()
	m.data[path] = value
	m.mu.Unlock()
	return nil
}

func (m *memorySecretStore) Load(path string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loads++
	return m.data[path], nil
}

func (m *memorySecretStore) Description() string { return "memory" }

func TestStartWithSecretStore(t *testing.T) {
	dir := t.TempDir()
	store := &memorySecretStore{
		data: map[string]string{
			filepath.Join(dir, "room-tokens.dat"): `["token-a"]`,
		},
	}
	if err := StartWithSecretStore(dir, "", "", "test", store); err != nil {
		t.Fatalf("StartWithSecretStore: %v", err)
	}
	t.Cleanup(func() { _ = Stop() })
	if store.loads == 0 {
		t.Fatal("credential store was not used")
	}
	if status := StatusJSON(); !strings.Contains(status, `"token_count":1`) {
		t.Fatalf("token loaded through store not visible: %s", status)
	}
}

func TestStartServesConsoleAndStops(t *testing.T) {
	dir := t.TempDir()
	if err := Start(dir, filepath.Join(dir, "logs"), "", "test"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = Stop() })

	port := Port()
	if port <= 0 {
		t.Fatal("Port = 0 after Start")
	}
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/setup/status", port))
	if err != nil {
		t.Fatalf("GET setup status: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("setup status = %d", response.StatusCode)
	}

	var status map[string]any
	if err := json.Unmarshal([]byte(StatusJSON()), &status); err != nil {
		t.Fatalf("StatusJSON: %v", err)
	}
	if _, ok := status["phase"]; !ok {
		t.Fatalf("StatusJSON missing phase: %s", StatusJSON())
	}

	if err := Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if Port() != 0 {
		t.Fatalf("Port = %d after Stop", Port())
	}
	if stopped := StatusJSON(); !strings.Contains(stopped, `"running":false`) {
		t.Fatalf("StatusJSON after stop = %s", stopped)
	}
}

func TestCallRejectsUnknownAction(t *testing.T) {
	dir := t.TempDir()
	if err := Start(dir, "", "", "test"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = Stop() })
	if _, err := Call("nope", ""); err == nil {
		t.Fatal("unknown action accepted")
	}
	// Give the shutdown goroutine a moment before the temp directory is removed.
	time.Sleep(10 * time.Millisecond)
}
