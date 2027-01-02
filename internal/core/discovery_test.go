package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/discovery"
)

type discoveryProviderFunc func(context.Context) (*discovery.Client, error)

func (f discoveryProviderFunc) DiscoveryClient(ctx context.Context) (*discovery.Client, error) {
	return f(ctx)
}

// newTestDiscoveryProvider points room discovery at a local stub serving a
// minimal version map, so diagnostics never reach the network.
func newTestDiscoveryProvider(t *testing.T) RoomDiscoveryProvider {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == discovery.PathVersionMap {
			_, _ = io.WriteString(w, `{"pc":43,"pe":[{"version":"3.10","value":43}]}`)
			return
		}
		http.Error(w, "unexpected", http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	return discoveryProviderFunc(func(context.Context) (*discovery.Client, error) {
		return &discovery.Client{BaseURL: server.URL}, nil
	})
}

// useDiscoveryServer routes the manager's discovery client to a test handler.
func useDiscoveryServer(t *testing.T, manager *Manager, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	manager.deps.Discovery = discoveryProviderFunc(func(context.Context) (*discovery.Client, error) {
		return &discovery.Client{BaseURL: server.URL}, nil
	})
	return server
}

func addDiscoveryAccount(t *testing.T, manager *Manager, uid string) {
	t.Helper()
	if _, err := manager.AddAccount("token-discovery", AccountMeta{
		Email: "discovery@example.com", Name: "Discovery", UID: uid,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDiscoverRoomsRelated(t *testing.T) {
	manager := newTestManager(t)
	addDiscoveryAccount(t, manager, "123456789")
	var gotBody map[string]any
	useDiscoveryServer(t, manager, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != discovery.PathRelatedRooms {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":0,"list":[
			{"hid":1,"rid":2,"name":"100001","slogan":"A","cap":4,"cnt":1},
			{"hid":3,"rid":4,"name":"100002","slogan":"B","cap":2,"cnt":2},
			{"hid":5,"rid":6,"name":"100003","slogan":"C","cap":8,"cnt":3}]}`)
	})

	result, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{
		Kind: DiscoveryKindRelated, Limit: 2,
	})
	if err != nil {
		t.Fatalf("DiscoverRooms: %v", err)
	}
	if result.Kind != DiscoveryKindRelated || result.Endpoint != discovery.PathRelatedRooms ||
		result.ProtocolVersion != 43 || result.Host == "" {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Rooms) != 2 || result.Rooms[0].Name != "100001" || result.Rooms[1].Name != "100002" {
		t.Fatalf("rooms = %+v", result.Rooms)
	}
	if gotBody["version"] != float64(43) || gotBody["uid"] != float64(123456789) ||
		gotBody["total"] != float64(2) {
		t.Fatalf("request body = %v", gotBody)
	}

	// List results always serialise a rooms array, even when empty.
	raw, err := json.Marshal(RoomDiscoveryResult{
		Kind: DiscoveryKindRelated, Endpoint: discovery.PathRelatedRooms,
		Host: "https://example.invalid", ProtocolVersion: 43,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"rooms":[]`) {
		t.Fatalf("empty list JSON = %s", raw)
	}
}

func TestDiscoverRoomsRecommend(t *testing.T) {
	manager := newTestManager(t)
	addDiscoveryAccount(t, manager, "42")
	var gotBody map[string]any
	useDiscoveryServer(t, manager, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != discovery.PathRecommend {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":0,"list":[{"hid":9,"rid":10,"name":"200001","slogan":"R"}]}`)
	})

	if _, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{Kind: DiscoveryKindRecommend}); err != nil {
		t.Fatalf("DiscoverRooms: %v", err)
	}
	if gotBody["filter_label"] != float64(-1) || gotBody["is_new_session"] != float64(1) {
		t.Fatalf("default recommend body = %v", gotBody)
	}
	label := 3
	result, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{
		Kind: DiscoveryKindRecommend, FilterLabel: &label,
	})
	if err != nil {
		t.Fatalf("DiscoverRooms: %v", err)
	}
	if gotBody["filter_label"] != float64(3) || len(result.Rooms) != 1 {
		t.Fatalf("filtered recommend body = %v, result = %+v", gotBody, result)
	}
}

func TestDiscoverRoomsRejectsInvalidRequests(t *testing.T) {
	manager := newTestManager(t)
	server := useDiscoveryServer(t, manager, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid request reached the discovery host")
	})
	_ = server

	badLabel := 8
	cases := []struct {
		name    string
		index   int
		request RoomDiscoveryRequest
		want    string
	}{
		{"kind", 0, RoomDiscoveryRequest{Kind: "bogus"}, "房间发现类型"},
		{"filter label", 0, RoomDiscoveryRequest{Kind: DiscoveryKindRecommend, FilterLabel: &badLabel}, "filter_label"},
		{"account range", 5, RoomDiscoveryRequest{Kind: DiscoveryKindRelated}, "账号序号"},
	}
	for _, tc := range cases {
		_, err := manager.DiscoverRooms(context.Background(), tc.index, tc.request)
		if !errors.Is(err, ErrRoomDiscoveryRequest) || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want ErrRoomDiscoveryRequest containing %q", tc.name, err, tc.want)
		}
	}

	addDiscoveryAccount(t, manager, "")
	_, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{Kind: DiscoveryKindRelated})
	if !errors.Is(err, ErrRoomDiscoveryRequest) || !strings.Contains(err.Error(), "UID") {
		t.Fatalf("missing UID err = %v", err)
	}
}

func TestDiscoverRoomsInfoReadsRunningRoom(t *testing.T) {
	manager := newTestManager(t)
	addDiscoveryAccount(t, manager, "555")
	manager.mu.Lock()
	manager.syncRoomsLocked()
	manager.status.Rooms[0].RoomID = 777
	manager.mu.Unlock()

	var gotBody map[string]any
	useDiscoveryServer(t, manager, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != discovery.PathSingleRoomInfo {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"code":0,"info":{"name":"777","cap":10,"cnt":1,"level":10,"perf_lv":3,"owner_ping":3,"platform":1,"version":48,"members":null}}`)
	})

	result, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{Kind: DiscoveryKindInfo})
	if err != nil {
		t.Fatalf("DiscoverRooms: %v", err)
	}
	if gotBody["hid"] != float64(555) || gotBody["rid"] != float64(777) {
		t.Fatalf("request body = %v", gotBody)
	}
	room := result.Room
	if room == nil || room.HID != 555 || room.RID != 777 || room.Cap != 10 ||
		room.PerfLv != 3 || room.Platform != 1 || room.Version != 48 {
		t.Fatalf("room = %+v", room)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"room":{`) {
		t.Fatalf("info JSON = %s", raw)
	}
}

func TestDiscoverRoomsInfoRequiresRunningRoom(t *testing.T) {
	manager := newTestManager(t)
	addDiscoveryAccount(t, manager, "555")
	useDiscoveryServer(t, manager, func(w http.ResponseWriter, r *http.Request) {
		t.Error("info request reached the discovery host without a running room")
	})
	_, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{Kind: DiscoveryKindInfo})
	if !errors.Is(err, ErrRoomDiscoveryRequest) || !strings.Contains(err.Error(), "运行中的房间") {
		t.Fatalf("err = %v", err)
	}
}

func TestDiscoverRoomsRateLimitedPerAccount(t *testing.T) {
	previous := discoveryRateInterval
	discoveryRateInterval = 80 * time.Millisecond
	t.Cleanup(func() { discoveryRateInterval = previous })

	manager := newTestManager(t)
	addDiscoveryAccount(t, manager, "42")
	var mu sync.Mutex
	var arrivals []time.Time
	useDiscoveryServer(t, manager, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		arrivals = append(arrivals, time.Now())
		mu.Unlock()
		_, _ = io.WriteString(w, `{"code":0,"list":[]}`)
	})

	for attempt := 0; attempt < 2; attempt++ {
		if _, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{Kind: DiscoveryKindRelated}); err != nil {
			t.Fatalf("DiscoverRooms %d: %v", attempt, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(arrivals) != 2 {
		t.Fatalf("arrivals = %d", len(arrivals))
	}
	if gap := arrivals[1].Sub(arrivals[0]); gap < 60*time.Millisecond {
		t.Fatalf("requests were not paced: gap = %v", gap)
	}
}

func TestDiscoverRoomsReturnsUpstreamErrorWithoutEvents(t *testing.T) {
	manager := newTestManager(t)
	addDiscoveryAccount(t, manager, "42")
	useDiscoveryServer(t, manager, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":7,"message":"参数错误！"}`)
	})

	_, beforeSeq := manager.EventsSince(0)
	_, err := manager.DiscoverRooms(context.Background(), 0, RoomDiscoveryRequest{Kind: DiscoveryKindRelated})
	var apiError *discovery.APIError
	if !errors.As(err, &apiError) || apiError.Code != 7 {
		t.Fatalf("err = %v, want *discovery.APIError code 7", err)
	}
	if errors.Is(err, ErrRoomDiscoveryRequest) {
		t.Fatal("upstream error was misclassified as a request error")
	}
	events, afterSeq := manager.EventsSince(0)
	if afterSeq != beforeSeq || len(events) != 0 {
		t.Fatalf("discovery recorded events: seq %d -> %d, events = %+v", beforeSeq, afterSeq, events)
	}
}

func TestDiscoveryBaseURLCache(t *testing.T) {
	manager := newTestManager(t)
	manager.discovery.baseURL = "https://cached.example"
	manager.discovery.baseURLAt = time.Now()
	base, err := manager.discoveryBaseURL(context.Background())
	if err != nil || base != "https://cached.example" {
		t.Fatalf("cached base URL = %q, %v", base, err)
	}
}

func TestDiagnoseDiscoveryCheck(t *testing.T) {
	manager := newTestManager(t)
	manager.deps.Pinger = pingerFunc(func(context.Context, config.Profile) (string, error) {
		return "1.21.130.0", nil
	})
	checks := diagnosticsByID(manager.Diagnose(context.Background(), ""))
	check := checks["discovery"]
	if check.Status != DiagnosticOK || check.Label != "房间发现端点" ||
		!strings.Contains(check.Detail, "PC 协议 43") || !strings.Contains(check.Detail, "PE 3.10 → 43") {
		t.Fatalf("discovery check = %+v", check)
	}

	manager.deps.Discovery = discoveryProviderFunc(func(context.Context) (*discovery.Client, error) {
		return nil, errors.New("release document unavailable")
	})
	checks = diagnosticsByID(manager.Diagnose(context.Background(), ""))
	check = checks["discovery"]
	if check.Status != DiagnosticFail || !strings.Contains(check.Detail, "release document unavailable") ||
		!strings.Contains(check.Hint, "不影响开房") {
		t.Fatalf("failing discovery check = %+v", check)
	}
}
