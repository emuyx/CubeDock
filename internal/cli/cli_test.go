package cli

import (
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

func TestHandled(t *testing.T) {
	if !Handled([]string{"status"}) {
		t.Fatal("status should be handled")
	}
	if Handled([]string{"-headless"}) {
		t.Fatal("daemon flags must not be handled by the CLI")
	}
	if Handled(nil) {
		t.Fatal("empty args must not be handled")
	}
}

type testState struct {
	startBody  map[string]any
	importBody map[string]any
	loginBody  map[string]any
	removeBody map[string]any
	configBody map[string]any
}

func testServer(t *testing.T, state *testState) *httptest.Server {
	t.Helper()
	if state == nil {
		state = &testState{}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "bad origin", http.StatusForbidden)
			return
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if body["username"] != "admin" || body["password"] != "secret" {
			http.Error(w, "bad credentials", http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok", Path: "/"})
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "ok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		status := core.Status{
			Phase:          "online",
			Players:        2,
			ConfigRevision: 7,
			Config:         config.Config{WebPort: 18321},
			Accounts: []core.AccountStatus{{
				Index: 0, Email: "player@example.com", Name: "Player", UID: "42",
			}},
			Rooms: []core.RoomStatus{{
				Phase: "online", RoomID: 12345, Players: 2, Account: "Player",
			}},
			Events: []core.Event{
				{Seq: 1, Time: "12:00:00", Source: "系统", Message: "启动"},
				{Seq: 2, Time: "12:00:01", Source: "房间", Message: "已在线", Room: 1},
			},
		}
		_ = json.NewEncoder(w).Encode(status)
	})
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "ok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("POST /api/room/start", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		state.startBody = body
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("POST /api/session/import", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		state.importBody = body
		_, _ = w.Write([]byte(`{"ok":true,"index":0}`))
	})
	mux.HandleFunc("POST /api/session/interop-login", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		state.loginBody = body
		if body["password"] == "verify" {
			_, _ = w.Write([]byte(`{"status":"need_verify","message":"请完成验证","verify_url":"https://verify.example/"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("POST /api/config", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if body["revision"].(float64) != 7 {
			http.Error(w, "revision changed", http.StatusConflict)
			return
		}
		state.configBody = body
		_, _ = w.Write([]byte(`{"ok":true,"config_revision":8}`))
	})
	mux.HandleFunc("POST /api/account/remove", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		state.removeBody = body
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	return httptest.NewServer(mux)
}

func TestStatus(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"status", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "阶段: online") || !strings.Contains(text, "账号: 1") ||
		!strings.Contains(text, "房间 12345") {
		t.Fatalf("unexpected output:\n%s", text)
	}
}

func TestAccountsList(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"accounts", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "Player") || !strings.Contains(out.String(), "player@example.com") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
}

func TestAccountsImport(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "sauth.json")
	if err := os.WriteFile(path, []byte(`{"sessionid":"x"}`), 0600); err != nil {
		t.Fatal(err)
	}
	err := Run(
		[]string{"accounts", "import", "--file", path, "--method", "mobile_netease",
			"--email", "new@example.com", "--replace", "2", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	body := state.importBody
	if body == nil {
		t.Fatal("import body missing")
	}
	if body["auth_method"] != "mobile_netease" || body["email"] != "new@example.com" ||
		body["index"].(float64) != 1 || !strings.Contains(body["sauth"].(string), "sessionid") {
		t.Fatalf("unexpected body: %#v", body)
	}
}

func TestAccountsLoginNeedVerify(t *testing.T) {
	t.Setenv("CUBEDOCK_ADMIN_PASSWORD", "secret")
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"accounts", "login", "--method", "interop", "--email", "player@example.com",
			"--account-password-stdin", "--url", srv.URL},
		strings.NewReader("verify\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "需要安全验证") || !strings.Contains(out.String(), "verify.example") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
	if state.loginBody["password"] != "verify" {
		t.Fatalf("unexpected login body: %#v", state.loginBody)
	}
}

func TestAccountsRemoveUsesIdentity(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	err := Run(
		[]string{"accounts", "remove", "player@example.com", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	body := state.removeBody
	if body == nil || body["index"].(float64) != 0 || body["uid"] != "42" || body["email"] != "player@example.com" {
		t.Fatalf("unexpected body: %#v", body)
	}
}

func TestConfigApplyUsesRevision(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"web_port":19000,"auto_start":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	err := Run(
		[]string{"config", "apply", "--file", path, "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	body := state.configBody
	if body == nil {
		t.Fatal("config body missing")
	}
	if body["revision"].(float64) != 7 {
		t.Fatalf("unexpected revision: %#v", body)
	}
	cfg, ok := body["config"].(map[string]any)
	if !ok || cfg["web_port"].(float64) != 19000 || cfg["auto_start"] != true {
		t.Fatalf("unexpected config: %#v", body["config"])
	}
}

func TestConfigExport(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"config", "export", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), `"web_port": 18321`) {
		t.Fatalf("unexpected export:\n%s", out.String())
	}
}

func TestConfig(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"config", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "profiles") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
}

func TestLogsRoomFilter(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"logs", "--room", "1", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "已在线") || strings.Contains(text, "启动") {
		t.Fatalf("unexpected filtered logs:\n%s", text)
	}
}

func TestLogsJSON(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"logs", "--json", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var events []core.Event
	if err := json.Unmarshal([]byte(out.String()), &events); err != nil {
		t.Fatalf("json logs: %v\n%s", err, out.String())
	}
	if len(events) != 2 || events[1].Seq != 2 {
		t.Fatalf("unexpected events: %#v", events)
	}
}

func TestRoomsStartUsesIdentity(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"rooms", "start", "player@example.com", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	body := state.startBody
	if body == nil {
		t.Fatal("room start body missing")
	}
	if body["index"].(float64) != 0 || body["uid"] != "42" || body["email"] != "player@example.com" {
		t.Fatalf("unexpected body: %#v", body)
	}
	if !strings.Contains(out.String(), "已启动账号 Player") {
		t.Fatalf("unexpected output: %s", out.String())
	}
}
