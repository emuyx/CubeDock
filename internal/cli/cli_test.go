package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

func testServer(t *testing.T, onStart func(map[string]any)) *httptest.Server {
	t.Helper()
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
			Phase:   "online",
			Players: 2,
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
	mux.HandleFunc("POST /api/room/start", func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie("session"); err != nil || cookie.Value != "ok" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if onStart != nil {
			onStart(body)
		}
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
	var body map[string]any
	srv := testServer(t, func(got map[string]any) { body = got })
	defer srv.Close()

	var out strings.Builder
	err := Run(
		[]string{"rooms", "start", "player@example.com", "--url", srv.URL, "--password-stdin"},
		strings.NewReader("secret\n"), &out, io.Discard,
	)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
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
