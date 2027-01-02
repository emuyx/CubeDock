package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
)

func newDiagnosticsTestManager(t *testing.T) *core.Manager {
	t.Helper()
	manager, err := core.NewWithDependencies(t.TempDir(), config.Defaults(), nil, nil, core.Dependencies{
		Discovery: newTestDiscoveryProvider(t),
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Profiles[0].Upstream = "127.0.0.1:1"
	cfg.Profiles[0].LimboPacksDir = t.TempDir()
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	return manager
}

func TestSaveConfigRevisionConflict(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	snapshot := manager.Snapshot()
	save := func(revision uint64) *httptest.ResponseRecorder {
		payload, err := json.Marshal(map[string]any{
			"config": snapshot.Config, "revision": revision,
		})
		if err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		handler.saveConfig(recorder, httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewReader(payload)))
		return recorder
	}
	if recorder := save(snapshot.ConfigRevision - 1); recorder.Code != http.StatusConflict {
		t.Fatalf("stale revision status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder := save(snapshot.ConfigRevision); recorder.Code != http.StatusOK {
		t.Fatalf("current revision status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestRoomActionRejectsStaleAccountIdentity(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	if _, err := manager.AddAccount("token-a", core.AccountMeta{
		Name: "Alice", Email: "a@example.com", UID: "1", AuthMethod: "interop", Platform: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	called := false
	action := func(int) error { called = true; return nil }

	stale := httptest.NewRequest(http.MethodPost, "/api/room/start",
		strings.NewReader(`{"index":0,"uid":"2","email":"b@example.com"}`))
	staleRecorder := httptest.NewRecorder()
	handler.roomAction(staleRecorder, stale, action)
	if staleRecorder.Code != http.StatusConflict || called {
		t.Fatalf("stale identity status = %d, called = %v", staleRecorder.Code, called)
	}

	fresh := httptest.NewRequest(http.MethodPost, "/api/room/start",
		strings.NewReader(`{"index":0,"uid":"1","email":"a@example.com"}`))
	freshRecorder := httptest.NewRecorder()
	handler.roomAction(freshRecorder, fresh, action)
	if freshRecorder.Code != http.StatusOK || !called {
		t.Fatalf("fresh identity status = %d, called = %v", freshRecorder.Code, called)
	}
}

func TestDiagnosticsEndpoint(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	recorder := httptest.NewRecorder()
	handler.diagnostics(recorder, httptest.NewRequest(http.MethodGet, "/api/diagnostics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		GeneratedAt string `json:"generated_at"`
		Runtime     struct {
			Version string `json:"version"`
			DataDir string `json:"data_dir"`
		} `json:"runtime"`
		Summary map[string]int `json:"summary"`
		Checks  []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.GeneratedAt == "" || response.Runtime.Version == "" || response.Runtime.DataDir != manager.Dir() {
		t.Fatalf("runtime = %+v", response.Runtime)
	}
	if len(response.Checks) == 0 || len(response.Summary) == 0 {
		t.Fatalf("checks = %+v summary = %+v", response.Checks, response.Summary)
	}
	seen := map[string]bool{}
	for _, check := range response.Checks {
		seen[check.ID] = true
		if check.Status == "" {
			t.Fatalf("check without status: %+v", check)
		}
	}
	for _, id := range []string{"config", "upstream", "discovery", "packs", "accounts", "locks", "webui", "logs"} {
		if !seen[id] {
			t.Fatalf("missing check %q", id)
		}
	}
	if strings.Contains(recorder.Body.String(), "sauth") || strings.Contains(recorder.Body.String(), "token-") {
		t.Fatal("diagnostics response contains credential material")
	}
}

func TestBackupEndpointExcludesSecrets(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	cfg := config.Defaults()
	cfg.Profiles[0].Upstream = "127.0.0.1:1"
	cfg.Profiles[0].LimboPacksDir = manager.Dir() + "/packs"
	cfg.Profiles[0].RoomPassword = "room-secret"
	second := config.DefaultProfile()
	second.ID = "second"
	second.Name = "第二方案"
	second.Upstream = "127.0.0.1:19134"
	second.RoomPassword = "second-secret"
	cfg.Profiles = append(cfg.Profiles, second)
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddAccount("token-secret-1", core.AccountMeta{
		Email: "user@example.com", Name: "User", Platform: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{Version: "test"})

	recorder := httptest.NewRecorder()
	handler.backup(recorder, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if disposition := recorder.Header().Get("Content-Disposition"); !strings.Contains(disposition, "attachment") {
		t.Fatalf("Content-Disposition = %q", disposition)
	}
	var payload backupFile
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Format != 2 || payload.Version != "test" || len(payload.Accounts) != 1 {
		t.Fatalf("payload = %+v", payload)
	}
	for _, profile := range payload.Config.Profiles {
		if profile.RoomPassword != "" {
			t.Fatalf("room password exported by default: %+v", profile)
		}
	}
	if strings.Contains(recorder.Body.String(), "token-secret-1") {
		t.Fatal("backup contains the account token")
	}

	recorder = httptest.NewRecorder()
	handler.backup(recorder, httptest.NewRequest(http.MethodGet, "/api/backup?include_password=true", nil))
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Config.Profiles[0].RoomPassword != "room-secret" ||
		payload.Config.Profiles[1].RoomPassword != "second-secret" {
		t.Fatal("room passwords were not included when requested")
	}
}

func TestBackupRedactsAccountPIIByDefault(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	if _, err := manager.AddAccount("token-secret-1", core.AccountMeta{
		Email: "user@example.com", Name: "User", UID: "123456789",
		Label: "私人备注", AvatarURL: "https://example.com/a.png", Platform: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{Version: "test"})

	recorder := httptest.NewRecorder()
	handler.backup(recorder, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var payload backupFile
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Accounts) != 1 {
		t.Fatalf("accounts = %+v", payload.Accounts)
	}
	account := payload.Accounts[0]
	if account.Email != "***@***" || account.Label != "" || account.UID != maskBundleID("123456789") ||
		account.AvatarURL != "" {
		t.Fatalf("default backup exposed account PII: %+v", account)
	}
	if account.Name != "User" {
		t.Fatalf("account name unexpectedly changed: %+v", account)
	}
	for _, secret := range []string{"user@example.com", "123456789", "example.com/a.png", "私人备注"} {
		if strings.Contains(recorder.Body.String(), secret) {
			t.Fatalf("default backup contains %q", secret)
		}
	}

	recorder = httptest.NewRecorder()
	handler.backup(recorder, httptest.NewRequest(http.MethodGet, "/api/backup?include_pii=true", nil))
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Accounts) != 1 || payload.Accounts[0].Email != "user@example.com" ||
		payload.Accounts[0].UID != "123456789" || payload.Accounts[0].Label != "私人备注" ||
		payload.Accounts[0].AvatarURL != "https://example.com/a.png" {
		t.Fatalf("include_pii backup = %+v", payload.Accounts)
	}
}

func TestRestoreLegacyFormatMigrates(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	legacy := map[string]any{
		"upstream": "127.0.0.1:19133", "room_name": "旧备份",
		"web_port": 18321, "retry_seconds": 10, "lobby_protocol_id": 43,
		"room_game_version": "1.21.130.0",
	}
	body, _ := json.Marshal(map[string]any{"config": legacy})
	request := httptest.NewRequest(http.MethodPost, "/api/restore", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.restore(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.OK || len(response.Warnings) == 0 || !strings.Contains(strings.Join(response.Warnings, " "), "旧版") {
		t.Fatalf("response = %+v", response)
	}
	snapshot := manager.Snapshot()
	if len(snapshot.Config.Profiles) != 1 ||
		snapshot.Config.Profiles[0].ID != config.DefaultProfileID ||
		snapshot.Config.Profiles[0].RoomName != "旧备份" {
		t.Fatalf("restored config = %+v", snapshot.Config)
	}
}

func TestAssignProfileEndpoint(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	cfg := manager.Snapshot().Config
	second := config.DefaultProfile()
	second.ID = "second"
	second.Name = "第二方案"
	second.Upstream = "127.0.0.1:19134"
	cfg.Profiles = append(cfg.Profiles, second)
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddAccount("token-assign", core.AccountMeta{Email: "assign@example.com"}); err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	body, _ := json.Marshal(map[string]any{"index": 0, "profile_id": "second"})
	request := httptest.NewRequest(http.MethodPost, "/api/account/assign-profile", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.assignProfile(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	accounts := manager.Accounts()
	if len(accounts) != 1 || accounts[0].ProfileID != "second" || accounts[0].ProfileName != "第二方案" {
		t.Fatalf("account after assign = %+v", accounts)
	}
}

func TestRestoreEndpointAppliesConfigAndKeepsPort(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	currentPort := manager.Snapshot().Config.WebPort

	restored := config.Defaults()
	restored.Profiles[0].Upstream = "127.0.0.1:19133"
	restored.WebPort = 19999
	restored.Profiles[0].RoomName = "恢复后的房间"
	body, err := json.Marshal(map[string]any{"config": restored})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/restore", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.restore(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		OK       bool     `json:"ok"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.OK || len(response.Warnings) == 0 {
		t.Fatalf("response = %+v", response)
	}
	snapshot := manager.Snapshot()
	if snapshot.Config.Profiles[0].Upstream != restored.Profiles[0].Upstream ||
		snapshot.Config.Profiles[0].RoomName != restored.Profiles[0].RoomName {
		t.Fatalf("config after restore = %+v", snapshot.Config)
	}
	if snapshot.Config.WebPort != currentPort {
		t.Fatalf("web port changed to %d", snapshot.Config.WebPort)
	}
}

func TestRestoreRejectsInvalidConfig(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	invalid := config.Defaults()
	invalid.Profiles[0].ConnectionMode = "bogus"
	body, err := json.Marshal(map[string]any{"config": invalid})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/restore", strings.NewReader(string(body)))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.restore(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestAdminDiagnosticHintMatchesRecoveryPath(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	admin, err := LoadAdmin(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, admin, RuntimeInfo{})
	for _, check := range handler.consoleChecks() {
		if check.ID != "admin" {
			continue
		}
		if check.Status != core.DiagnosticFail {
			t.Fatalf("admin check status = %q, want fail", check.Status)
		}
		if strings.Contains(check.Hint, "reset-admin-password") {
			t.Fatalf("hint still references the removed CLI flag: %q", check.Hint)
		}
		if !strings.Contains(check.Hint, "admin.json") {
			t.Fatalf("hint does not describe the supported recovery path: %q", check.Hint)
		}
		return
	}
	t.Fatal("admin diagnostic check is missing")
}

func TestDiagnosticsRequiresAdminSession(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	admin, err := LoadAdmin(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.CompleteSetup("admin", "correct-horse"); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(manager, admin, RuntimeInfo{Version: "test"})
	request := httptest.NewRequest(http.MethodGet, "/api/diagnostics", nil)
	request.Host = "127.0.0.1:18321"
	request.RemoteAddr = "127.0.0.1:4000"
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestDiagnosticsBundleRedactsSecrets(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	cfg := manager.Config()
	cfg.Profiles[0].RoomPassword = "room-secret-value"
	if err := manager.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddAccount("token-secret-value", core.AccountMeta{
		Name: "Alice", Email: "a@example.com", UID: "123456789", AuthMethod: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	recorder := httptest.NewRecorder()
	handler.diagnosticsBundle(recorder, httptest.NewRequest(http.MethodGet, "/api/diagnostics/bundle", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/zip" {
		t.Fatalf("content type = %q", contentType)
	}
	reader, err := zip.NewReader(bytes.NewReader(recorder.Body.Bytes()), int64(recorder.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string]string{}
	for _, file := range reader.File {
		entry, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(entry)
		_ = entry.Close()
		if err != nil {
			t.Fatal(err)
		}
		contents[file.Name] = string(data)
	}
	for _, name := range []string{
		"README.txt", "summary.json", "config.json", "status.json",
		"diagnostics.json", "cubedock.log.tail",
	} {
		if _, ok := contents[name]; !ok {
			t.Fatalf("bundle is missing %s", name)
		}
	}
	for name, data := range contents {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		if !json.Valid([]byte(data)) {
			t.Fatalf("%s is not valid JSON after redaction", name)
		}
	}
	for _, secret := range []string{
		"a@example.com", "room-secret-value", "token-secret-value", "123456789",
	} {
		for name, data := range contents {
			if strings.Contains(data, secret) {
				t.Fatalf("%s leaked %q", name, secret)
			}
		}
	}
}

func TestReadRecentLogIncludesBackups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cubedock.log")
	if err := os.WriteFile(path+".1", []byte("older-line\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("newer-line\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := readRecentLog(path, 100)
	if err != nil {
		t.Fatal(err)
	}
	older := strings.Index(got, "older-line")
	newer := strings.Index(got, "newer-line")
	if older < 0 || newer < 0 || older > newer {
		t.Fatalf("recent log order/content = %q", got)
	}
}

func TestAutoFriendEndpointRejectsStaleIdentity(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	if _, err := manager.AddAccount("token-a", core.AccountMeta{
		Name: "Alice", Email: "a@example.com", UID: "1", AuthMethod: "interop", Platform: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	stale := httptest.NewRequest(http.MethodPost, "/api/room/auto-friend",
		strings.NewReader(`{"index":0,"uid":"2","email":"b@example.com","enabled":true}`))
	recorder := httptest.NewRecorder()
	handler.setAutoFriend(recorder, stale)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("stale identity status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	fresh := httptest.NewRequest(http.MethodPost, "/api/room/auto-friend",
		strings.NewReader(`{"index":0,"uid":"1","email":"a@example.com","enabled":true}`))
	recorder = httptest.NewRecorder()
	handler.setAutoFriend(recorder, fresh)
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "房间未运行") {
		t.Fatalf("not-running status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

// S2: player-history.json (player IPs and device digests) never appears in the
// diagnostic bundle or the backup export, even when the file exists.
func TestPlayerHistoryExcludedFromBundleAndBackup(t *testing.T) {
	manager := newDiagnosticsTestManager(t)
	history := `{"version":1,"players":[{"uid":"987654321","name":"HistoryGhost","addresses":["198.51.100.77"],"device_hash":"histoghost123","first_seen":"2027-01-01T00:00:00Z","last_seen":"2027-01-02T00:00:00Z"}]}`
	if err := os.WriteFile(filepath.Join(manager.Dir(), "player-history.json"), []byte(history), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})

	recorder := httptest.NewRecorder()
	handler.diagnosticsBundle(recorder, httptest.NewRequest(http.MethodGet, "/api/diagnostics/bundle", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("bundle status = %d", recorder.Code)
	}
	reader, err := zip.NewReader(bytes.NewReader(recorder.Body.Bytes()), int64(recorder.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if strings.Contains(file.Name, "player-history") {
			t.Fatalf("bundle contains %s", file.Name)
		}
		entry, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(entry)
		_ = entry.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"HistoryGhost", "198.51.100.77", "histoghost123"} {
			if strings.Contains(string(data), secret) {
				t.Fatalf("bundle file %s leaked %q", file.Name, secret)
			}
		}
	}

	recorder = httptest.NewRecorder()
	handler.backup(recorder, httptest.NewRequest(http.MethodGet, "/api/backup", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("backup status = %d", recorder.Code)
	}
	for _, secret := range []string{"HistoryGhost", "198.51.100.77", "histoghost123"} {
		if strings.Contains(recorder.Body.String(), secret) {
			t.Fatalf("backup leaked %q", secret)
		}
	}
}
