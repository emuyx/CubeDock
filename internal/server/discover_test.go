package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/discovery"
)

type discoveryStubFunc func(context.Context) (*discovery.Client, error)

func (f discoveryStubFunc) DiscoveryClient(ctx context.Context) (*discovery.Client, error) {
	return f(ctx)
}

// newTestDiscoveryProvider points room discovery at a local stub serving a
// minimal version map, so diagnostics never reach the network.
func newTestDiscoveryProvider(t *testing.T) core.RoomDiscoveryProvider {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == discovery.PathVersionMap {
			_, _ = io.WriteString(w, `{"pc":43,"pe":[{"version":"3.10","value":43}]}`)
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	return discoveryStubFunc(func(context.Context) (*discovery.Client, error) {
		return &discovery.Client{BaseURL: server.URL}, nil
	})
}

// newDiscoverTestManager builds a manager whose discovery client talks to a
// test handler instead of NetEase.
func newDiscoverTestManager(t *testing.T, handler http.HandlerFunc) *core.Manager {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	manager, err := core.NewWithDependencies(t.TempDir(), config.Defaults(), nil, nil, core.Dependencies{
		Discovery: discoveryStubFunc(func(context.Context) (*discovery.Client, error) {
			return &discovery.Client{BaseURL: server.URL}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AddAccount("token-a", core.AccountMeta{
		Name: "Alice", Email: "a@example.com", UID: "123456789", AuthMethod: "interop",
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	return manager
}

func TestRoomDiscoverEndpoint(t *testing.T) {
	var gotBody map[string]any
	manager := newDiscoverTestManager(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != discovery.PathRelatedRooms {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":0,"list":[{"hid":1,"rid":2,"name":"100001","slogan":"A","cap":4,"cnt":1}]}`)
	})
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	request := httptest.NewRequest(http.MethodPost, "/api/room/discover",
		strings.NewReader(`{"index":0,"uid":"123456789","email":"a@example.com","kind":"related","limit":3}`))
	recorder := httptest.NewRecorder()
	handler.roomDiscover(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var result core.RoomDiscoveryResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Kind != core.DiscoveryKindRelated || result.Endpoint != discovery.PathRelatedRooms ||
		len(result.Rooms) != 1 || result.Rooms[0].Name != "100001" {
		t.Fatalf("result = %+v", result)
	}
	if gotBody["version"] != float64(43) || gotBody["total"] != float64(3) ||
		gotBody["uid"] != float64(123456789) {
		t.Fatalf("discovery request body = %v", gotBody)
	}
}

func TestRoomDiscoverRecommendFilterLabel(t *testing.T) {
	var gotBody map[string]any
	manager := newDiscoverTestManager(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":0,"list":[]}`)
	})
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	request := httptest.NewRequest(http.MethodPost, "/api/room/discover",
		strings.NewReader(`{"index":0,"uid":"123456789","kind":"recommend","filter_label":3}`))
	recorder := httptest.NewRecorder()
	handler.roomDiscover(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if gotBody["filter_label"] != float64(3) || gotBody["is_new_session"] != float64(1) {
		t.Fatalf("discovery request body = %v", gotBody)
	}
	if !strings.Contains(recorder.Body.String(), `"rooms":[]`) {
		t.Fatalf("empty recommend body lacks rooms array: %s", recorder.Body.String())
	}
}

func TestRoomDiscoverRejectsStaleIdentity(t *testing.T) {
	manager := newDiscoverTestManager(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("stale identity reached discovery")
	})
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})
	request := httptest.NewRequest(http.MethodPost, "/api/room/discover",
		strings.NewReader(`{"index":0,"uid":"999","kind":"related"}`))
	recorder := httptest.NewRecorder()
	handler.roomDiscover(recorder, request)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestRoomDiscoverErrorStatuses(t *testing.T) {
	manager := newDiscoverTestManager(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":7,"message":"参数错误！"}`)
	})
	handler := newConsoleHandler(manager, nil, RuntimeInfo{})

	badKind := httptest.NewRequest(http.MethodPost, "/api/room/discover",
		strings.NewReader(`{"index":0,"uid":"123456789","kind":"bogus"}`))
	recorder := httptest.NewRecorder()
	handler.roomDiscover(recorder, badKind)
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "房间发现类型") {
		t.Fatalf("bad kind status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	upstream := httptest.NewRequest(http.MethodPost, "/api/room/discover",
		strings.NewReader(`{"index":0,"uid":"123456789","kind":"related"}`))
	recorder = httptest.NewRecorder()
	handler.roomDiscover(recorder, upstream)
	if recorder.Code != http.StatusBadGateway || !strings.Contains(recorder.Body.String(), "7") {
		t.Fatalf("upstream error status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	invalid := httptest.NewRequest(http.MethodPost, "/api/room/discover",
		strings.NewReader(`{"index":0,"unknown":true}`))
	recorder = httptest.NewRecorder()
	handler.roomDiscover(recorder, invalid)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("invalid body status = %d", recorder.Code)
	}
}

func TestRoomDiscoverRequiresAdminSession(t *testing.T) {
	manager := newDiscoverTestManager(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("unauthenticated request reached discovery")
	})
	admin, err := LoadAdmin(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.CompleteSetup("admin", "correct-horse"); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(manager, admin, RuntimeInfo{Version: "test"})
	request := httptest.NewRequest(http.MethodPost, "/api/room/discover",
		strings.NewReader(`{"index":0,"kind":"related"}`))
	request.Host = "127.0.0.1:18321"
	request.RemoteAddr = "127.0.0.1:4000"
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://127.0.0.1:18321")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}
