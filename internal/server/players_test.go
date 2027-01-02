package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
)

func TestPlayersEndpointEmpty(t *testing.T) {
	handler := newConsoleTestHandler(t)
	recorder := httptest.NewRecorder()
	handler.players(recorder, httptest.NewRequest(http.MethodGet, "/api/players", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var players []any
	if err := json.Unmarshal(recorder.Body.Bytes(), &players); err != nil {
		t.Fatal(err)
	}
	if len(players) != 0 {
		t.Fatalf("players = %+v", players)
	}
}

func TestPlayerActionsRejectBadInput(t *testing.T) {
	handler := newConsoleTestHandler(t)
	tests := []struct {
		name string
		body string
		call func(http.ResponseWriter, *http.Request)
	}{
		{"kick missing target", `{}`, handler.kickPlayer},
		{"kick unknown target", `{"target":"p99"}`, handler.kickPlayer},
		{"kick unknown field", `{"target":"p1","extra":1}`, handler.kickPlayer},
		{"transfer bad address", `{"target":"p1","address":"bad"}`, handler.transferPlayer},
		{"transfer missing address", `{"target":"p1"}`, handler.transferPlayer},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/player", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			test.call(recorder, request)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

// S2: the player-directory endpoint serves the loaded history (filtered by
// query) and the clear endpoint empties it.
func TestPlayerDirectoryEndpoint(t *testing.T) {
	dir := t.TempDir()
	history := `{"version":1,"players":[{"uid":"123","name":"Alice","former_names":["Old"],"addresses":["203.0.113.5"],"device_os":"Android","first_seen":"2027-01-01T00:00:00Z","last_seen":"2027-01-02T00:00:00Z"}]}`
	if err := os.WriteFile(filepath.Join(dir, "player-history.json"), []byte(history), 0o600); err != nil {
		t.Fatal(err)
	}
	manager, err := core.New(dir, config.Defaults(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})

	recorder := httptest.NewRecorder()
	handler.playerDirectory(recorder, httptest.NewRequest(http.MethodGet, "/api/player-directory?query=old", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Players []core.PlayerHistoryEntry `json:"players"`
		Enabled bool                      `json:"enabled"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Enabled || len(payload.Players) != 1 || payload.Players[0].UID != "123" ||
		payload.Players[0].Name != "Alice" {
		t.Fatalf("payload = %+v", payload)
	}

	recorder = httptest.NewRecorder()
	handler.clearPlayerDirectory(recorder, httptest.NewRequest(http.MethodPost, "/api/player-directory/clear", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("clear status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if entries := manager.PlayerDirectory(""); len(entries) != 0 {
		t.Fatalf("directory not cleared: %+v", entries)
	}
}
