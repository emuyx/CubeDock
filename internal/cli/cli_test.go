package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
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
	startBody        map[string]any
	importBody       map[string]any
	loginBody        map[string]any
	login4399Body    map[string]any
	removeBody       map[string]any
	configBody       map[string]any
	discoverBody     map[string]any
	discoverResponse string
	accounts         []core.AccountStatus
	backupQuery      string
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
			Config: config.Config{
				WebPort:               18321,
				ReadyBroadcastSeconds: config.DefaultReadyBroadcastSeconds,
				Profiles:              []config.Profile{config.DefaultProfile()},
			},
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
		if state.accounts != nil {
			status.Accounts = state.accounts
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
	mux.HandleFunc("GET /api/backup", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		state.backupQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"format":2,"app":"CubeDock","accounts":[]}`))
	})
	mux.HandleFunc("POST /api/room/discover", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		state.discoverBody = body
		response := state.discoverResponse
		if response == "" {
			response = `{"kind":"related","endpoint":"/room-related","host":"https://discovery.example","version":43,"rooms":[{"hid":1,"rid":2,"name":"100001","slogan":"自由创造","cap":4,"cnt":1,"level":10,"tag_ids":[1,3],"need_password":true,"item_ids":["a"],"mod_id_list":[7]}]}`
		}
		_, _ = w.Write([]byte(response))
	})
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
	mux.HandleFunc("POST /api/session/4399-login", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		state.login4399Body = body
		if body["captcha"] != "1234" {
			_, _ = w.Write([]byte(`{"status":"need_captcha","message":"请输入图形验证码","captcha_id":"cap-1","captcha_image":"iVBORw0KGgo=","captcha_image_type":"image/png"}`))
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

func TestAccountsLogin4399Captcha(t *testing.T) {
	t.Setenv("CUBEDOCK_ADMIN_PASSWORD", "secret")
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	captchaPath := filepath.Join(t.TempDir(), "captcha.png")
	var out strings.Builder
	err := Run(
		[]string{"accounts", "login", "--method", "mobile_4399", "--email", "4399user",
			"--account-password-stdin", "--captcha-out", captchaPath, "--url", srv.URL},
		strings.NewReader("pw\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "验证码已保存") || !strings.Contains(out.String(), "cap-1") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
	image, err := os.ReadFile(captchaPath)
	if err != nil {
		t.Fatalf("read captcha: %v", err)
	}
	if string(image) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("unexpected captcha bytes: %q", image)
	}
	if state.login4399Body["username"] != "4399user" || state.login4399Body["password"] != "pw" {
		t.Fatalf("unexpected first login body: %#v", state.login4399Body)
	}

	out.Reset()
	err = Run(
		[]string{"accounts", "login", "--method", "mobile_4399", "--email", "4399user",
			"--account-password-stdin", "--captcha-id", "cap-1", "--captcha", "1234",
			"--url", srv.URL},
		strings.NewReader("pw\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run with captcha: %v", err)
	}
	if state.login4399Body["captcha_id"] != "cap-1" || state.login4399Body["captcha"] != "1234" {
		t.Fatalf("unexpected captcha body: %#v", state.login4399Body)
	}
}

func TestLogsFileTail(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "cubedock.log")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err := Run(
		[]string{"logs", "--log-file", path, "--limit", "2", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.String() != "two\nthree\n" {
		t.Fatalf("unexpected tail:\n%s", out.String())
	}
}

func TestLogsFileAutoFromDataDir(t *testing.T) {
	srv := testServer(t, nil)
	defer srv.Close()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logs", "cubedock.log"), []byte("auto-line\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err := Run(
		[]string{"logs", "--log-file", "auto", "--data-dir", dir, "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out.String(), "auto-line") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
}

func TestConfigGetSetField(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	var out strings.Builder
	run := func(args ...string) {
		t.Helper()
		out.Reset()
		full := append(append([]string{}, args...), "--url", srv.URL, "--password-stdin")
		if err := Run(full, strings.NewReader("secret\n"), &out, io.Discard); err != nil {
			t.Fatalf("Run %v: %v", args, err)
		}
	}

	run("config", "get", "web_port")
	if strings.TrimSpace(out.String()) != "18321" {
		t.Fatalf("unexpected web_port: %q", out.String())
	}
	run("config", "get", "profiles.default.room_name")
	if strings.TrimSpace(out.String()) != "来和我一起玩吧！" {
		t.Fatalf("unexpected room_name: %q", out.String())
	}

	run("config", "set", "profiles.default.max_players", "8")
	if state.configBody == nil {
		t.Fatal("config body missing")
	}
	if state.configBody["revision"].(float64) != 7 {
		t.Fatalf("unexpected revision: %#v", state.configBody)
	}
	cfg := state.configBody["config"].(map[string]any)
	profiles := cfg["profiles"].([]any)
	profile := profiles[0].(map[string]any)
	if profile["max_players"].(float64) != 8 {
		t.Fatalf("unexpected profile: %#v", profile)
	}
	run("config", "get", "lan_access")
	if strings.TrimSpace(out.String()) != "false" {
		t.Fatalf("unexpected lan_access: %q", out.String())
	}
	run("config", "set", "lan_access", "true")
	cfg = state.configBody["config"].(map[string]any)
	if cfg["lan_access"] != true {
		t.Fatalf("unexpected lan_access: %#v", cfg["lan_access"])
	}

	run("config", "get", "profiles.default.proxy_protocol_v2")
	if strings.TrimSpace(out.String()) != "false" {
		t.Fatalf("unexpected proxy_protocol_v2: %q", out.String())
	}
	run("config", "set", "profiles.default.proxy_protocol_v2", "true")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["proxy_protocol_v2"] != true {
		t.Fatalf("unexpected proxy_protocol_v2: %#v", profile)
	}

	run("config", "get", "profiles.default.player_auth")
	if strings.TrimSpace(out.String()) != "1" {
		t.Fatalf("unexpected player_auth: %q", out.String())
	}
	run("config", "set", "profiles.default.player_auth", "2")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["player_auth"].(float64) != 2 {
		t.Fatalf("unexpected player_auth: %#v", profile)
	}
	run("config", "get", "profiles.default.game_type")
	if strings.TrimSpace(out.String()) != "0" {
		t.Fatalf("unexpected game_type: %q", out.String())
	}
	run("config", "set", "profiles.default.game_type", "1")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["game_type"].(float64) != 1 {
		t.Fatalf("unexpected game_type: %#v", profile)
	}
	run("config", "get", "profiles.default.auto_transfer")
	if strings.TrimSpace(out.String()) != "true" {
		t.Fatalf("unexpected default auto_transfer: %q", out.String())
	}
	run("config", "set", "profiles.default.auto_transfer", "false")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["auto_transfer"] != false {
		t.Fatalf("unexpected auto_transfer: %#v", profile)
	}
	run("config", "set", "profiles.default.auto_transfer", "true")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["auto_transfer"] != true {
		t.Fatalf("unexpected auto_transfer: %#v", profile)
	}
	run("config", "get", "profiles.default.lobby_platform")
	if strings.TrimSpace(out.String()) != "0" {
		t.Fatalf("unexpected lobby_platform: %q", out.String())
	}
	run("config", "set", "profiles.default.lobby_platform", "2")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["lobby_platform"].(float64) != 2 {
		t.Fatalf("unexpected lobby_platform: %#v", profile)
	}
	run("config", "get", "profiles.default.privacy")
	if strings.TrimSpace(out.String()) != "0" {
		t.Fatalf("unexpected privacy: %q", out.String())
	}
	run("config", "set", "profiles.default.privacy", "2")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["privacy"].(float64) != 2 || profile["friends_only"] != true {
		t.Fatalf("unexpected privacy: %#v", profile)
	}
	run("config", "get", "profiles.default.allow_pc")
	if strings.TrimSpace(out.String()) != "true" {
		t.Fatalf("unexpected allow_pc: %q", out.String())
	}
	run("config", "set", "profiles.default.allow_pc", "false")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["disallow_pc"] != true {
		t.Fatalf("unexpected disallow_pc: %#v", profile)
	}
	run("config", "get", "profiles.default.ready_broadcast_seconds")
	if strings.TrimSpace(out.String()) != "0" {
		t.Fatalf("unexpected profile ready_broadcast_seconds: %q", out.String())
	}
	run("config", "set", "profiles.default.ready_broadcast_seconds", "5")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["ready_broadcast_seconds"].(float64) != 5 {
		t.Fatalf("unexpected profile ready_broadcast_seconds: %#v", profile)
	}
	run("config", "get", "profiles.default.room_refresh_minutes")
	if strings.TrimSpace(out.String()) != "0" {
		t.Fatalf("unexpected room_refresh_minutes: %q", out.String())
	}
	run("config", "set", "profiles.default.room_refresh_minutes", "30")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	if profile["room_refresh_minutes"].(float64) != 30 {
		t.Fatalf("unexpected room_refresh_minutes: %#v", profile)
	}

	run("config", "set", "keep_alive", "false")
	cfg = state.configBody["config"].(map[string]any)
	if cfg["keep_alive"] != false {
		t.Fatalf("unexpected keep_alive: %#v", cfg["keep_alive"])
	}

	run("config", "get", "ready_broadcast_seconds")
	if strings.TrimSpace(out.String()) != strconv.Itoa(config.DefaultReadyBroadcastSeconds) {
		t.Fatalf("unexpected ready_broadcast_seconds: %q", out.String())
	}
	run("config", "set", "ready_broadcast_seconds", "10")
	cfg = state.configBody["config"].(map[string]any)
	if cfg["ready_broadcast_seconds"].(float64) != 10 {
		t.Fatalf("unexpected ready_broadcast_seconds: %#v", cfg["ready_broadcast_seconds"])
	}

	run("config", "set", "profiles.default.room_tags", "1,3")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	tags := profile["room_tags"].([]any)
	if len(tags) != 2 || tags[0].(float64) != 1 || tags[1].(float64) != 3 {
		t.Fatalf("unexpected tags: %#v", tags)
	}

	run("config", "get", "profiles.default.item_ids")
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("unexpected item_ids: %q", out.String())
	}
	run("config", "set", "profiles.default.item_ids", "123456789,987654321")
	cfg = state.configBody["config"].(map[string]any)
	profiles = cfg["profiles"].([]any)
	profile = profiles[0].(map[string]any)
	ids := profile["item_ids"].([]any)
	if len(ids) != 2 || ids[0].(string) != "123456789" || ids[1].(string) != "987654321" {
		t.Fatalf("unexpected item_ids: %#v", ids)
	}
}

func TestConfigSetValidation(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	cases := [][]string{
		{"config", "set", "web_port", "19000"},
		{"config", "set", "nope", "1"},
		{"config", "set", "ready_broadcast_seconds", "0"},
		{"config", "set", "ready_broadcast_seconds", "301"},
		{"config", "set", "ready_broadcast_seconds", "-1"},
		{"config", "set", "profiles.default.max_players", "99"},
		{"config", "set", "profiles.default.player_auth", "3"},
		{"config", "set", "profiles.default.game_type", "3"},
		{"config", "set", "profiles.default.privacy", "3"},
		{"config", "set", "profiles.default.lobby_platform", "3"},
		{"config", "set", "profiles.default.ready_broadcast_seconds", "301"},
		{"config", "set", "profiles.default.room_refresh_minutes", "-1"},
		{"config", "set", "profiles.default.room_refresh_minutes", "1441"},
		{"config", "set", "profiles.default.room_password", "12345"},
		{"config", "set", "profiles.default.room_tags", "1,2,3"},
		{"config", "set", "profiles.default.item_ids", "abc"},
		{"config", "set", "profiles.default.item_ids", "0"},
		{"config", "set", "profiles.default.item_ids", "1,2,3,4,5,6,7,8,9"},
		{"config", "set", "profiles.missing.room_name", "x"},
	}
	for _, args := range cases {
		full := append(append([]string{}, args...), "--url", srv.URL, "--password-stdin")
		err := Run(full, strings.NewReader("secret\n"), io.Discard, io.Discard)
		if err == nil {
			t.Fatalf("%v: expected an error", args)
		}
	}
	if state.configBody != nil {
		t.Fatalf("invalid settings must not be saved: %#v", state.configBody)
	}
}

func TestRoomsDiscoverRelatedJSON(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"rooms", "discover", "--account", "player@example.com", "--limit", "5",
			"--json", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	body := state.discoverBody
	if body == nil || body["kind"] != "related" || body["index"].(float64) != 0 ||
		body["uid"] != "42" || body["email"] != "player@example.com" ||
		body["limit"].(float64) != 5 {
		t.Fatalf("unexpected body: %#v", body)
	}
	if _, ok := body["filter_label"]; ok {
		t.Fatalf("related request carried filter_label: %#v", body)
	}
	var result core.RoomDiscoveryResult
	if err := json.Unmarshal([]byte(out.String()), &result); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if result.Kind != "related" || len(result.Rooms) != 1 || result.Rooms[0].Name != "100001" {
		t.Fatalf("result = %+v", result)
	}
}

func TestRoomsDiscoverTextSummary(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"rooms", "discover", "--account", "1", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := state.discoverBody["limit"]; ok {
		t.Fatalf("default request should not send limit: %#v", state.discoverBody)
	}
	text := out.String()
	for _, want := range []string{
		"房间发现 related", "https://discovery.example", "协议 43", "1 个房间",
		"房间 100001「自由创造」 1/4 等级 10", "标签 1,3", "需密码", "组件 1 模组 1",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "hid") || strings.Contains(text, "members") {
		t.Fatalf("text summary leaked owner/member fields:\n%s", text)
	}
}

func TestRoomsDiscoverRecommendFilterLabel(t *testing.T) {
	state := &testState{discoverResponse: `{"kind":"recommend","endpoint":"/room-recommend","host":"https://discovery.example","version":43,"rooms":[]}`}
	srv := testServer(t, state)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"rooms", "discover", "--kind", "recommend", "--filter-label", "3",
			"--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if state.discoverBody["kind"] != "recommend" || state.discoverBody["filter_label"].(float64) != 3 {
		t.Fatalf("unexpected body: %#v", state.discoverBody)
	}
	if !strings.Contains(out.String(), "0 个房间") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
}

func TestRoomsDiscoverInfoPrintsPerformance(t *testing.T) {
	state := &testState{discoverResponse: `{"kind":"info","endpoint":"/single-room-info","host":"https://discovery.example","room":{"hid":42,"rid":12345,"name":"12345","slogan":"我的房间","cap":10,"cnt":1,"level":10,"perf_lv":3,"owner_ping":3,"platform":1,"version":48}}`}
	srv := testServer(t, state)
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"rooms", "discover", "--kind", "info", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if state.discoverBody["kind"] != "info" {
		t.Fatalf("unexpected body: %#v", state.discoverBody)
	}
	text := out.String()
	for _, want := range []string{"房间信息", "房间 12345「我的房间」 1/10 等级 10", "perf_lv=3", "platform=1"} {
		if !strings.Contains(text, want) {
			t.Fatalf("output lacks %q:\n%s", want, text)
		}
	}
}

func TestRoomsDiscoverArgumentErrors(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"rooms", "discover", "--kind", "bogus"}, "房间发现类型"},
		{[]string{"rooms", "discover", "--filter-label", "2"}, "--filter-label"},
		{[]string{"rooms", "discover", "extra"}, "用法"},
	}
	for _, tc := range cases {
		args := append(append([]string{}, tc.args...), "--url", srv.URL, "--password-stdin")
		err := Run(args, strings.NewReader("secret\n"), io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
	}
	if state.discoverBody != nil {
		t.Fatalf("invalid arguments still sent a discovery request: %#v", state.discoverBody)
	}
}

func TestRoomsDiscoverAccountSelection(t *testing.T) {
	state := &testState{accounts: []core.AccountStatus{
		{Index: 0, Email: "first@example.com", Name: "First", UID: "1"},
		{Index: 1, Email: "second@example.com", Name: "Second", UID: "2"},
	}}
	srv := testServer(t, state)
	defer srv.Close()

	err := Run(
		[]string{"rooms", "discover", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err == nil || !strings.Contains(err.Error(), "--account") {
		t.Fatalf("err = %v, want an ambiguity error", err)
	}
	if state.discoverBody != nil {
		t.Fatalf("ambiguous account still sent a discovery request: %#v", state.discoverBody)
	}

	err = Run(
		[]string{"rooms", "discover", "--account", "second@example.com", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if state.discoverBody["index"].(float64) != 1 || state.discoverBody["uid"] != "2" {
		t.Fatalf("unexpected body: %#v", state.discoverBody)
	}

	state.accounts = []core.AccountStatus{}
	err = Run(
		[]string{"rooms", "discover", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err == nil || !strings.Contains(err.Error(), "没有可用账号") {
		t.Fatalf("no-account err = %v", err)
	}
}

func TestBackupIncludePIIFlag(t *testing.T) {
	state := &testState{}
	srv := testServer(t, state)
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "backup.json")

	err := Run(
		[]string{"backup", "--out", out, "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if state.backupQuery != "" {
		t.Fatalf("default backup query = %q, want none", state.backupQuery)
	}

	err = Run(
		[]string{"backup", "--out", out, "--include-pii", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), io.Discard, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if state.backupQuery != "include_pii=true" {
		t.Fatalf("backup query = %q, want include_pii=true", state.backupQuery)
	}
}
