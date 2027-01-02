package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/discovery"
)

// Room discovery request kinds.
const (
	DiscoveryKindRelated   = "related"   // 本地联机列表 /room-related
	DiscoveryKindRecommend = "recommend" // 本地推荐 /room-recommend
	DiscoveryKindInfo      = "info"      // 单房间信息 /single-room-info
)

const (
	discoveryDefaultLimit   = 20
	discoveryMinFilterLabel = -1
	discoveryMaxFilterLabel = 7
)

var (
	// discoveryRateInterval paces outgoing discovery requests per account.
	discoveryRateInterval = time.Second
	// discoveryBaseURLTTL caches the host resolved from the public G79
	// release document.
	discoveryBaseURLTTL = 10 * time.Minute
)

// ErrRoomDiscoveryRequest marks an invalid or unavailable room discovery
// request (unknown kind, bad filter label, account without a UID, or no
// running room for info) as opposed to an upstream request failure.
var ErrRoomDiscoveryRequest = errors.New("房间发现请求无效")

func discoveryRequestError(format string, args ...any) error {
	return fmt.Errorf("%w：%s", ErrRoomDiscoveryRequest, fmt.Sprintf(format, args...))
}

// RoomDiscoveryRequest selects one read-only room discovery query.
type RoomDiscoveryRequest struct {
	// Kind is related, recommend or info.
	Kind string `json:"kind"`
	// Limit caps the returned cards; 0 uses the default (20), at most 60.
	Limit int `json:"limit,omitempty"`
	// FilterLabel selects a world tag for recommend: -1 (all, default) or 0–7.
	FilterLabel *int `json:"filter_label,omitempty"`
}

// RoomDiscoveryResult is the structured read-only discovery response. It may
// contain other players' room data: callers must not log it, persist it, or
// export it in diagnostics bundles or backups.
type RoomDiscoveryResult struct {
	Kind            string               `json:"kind"`
	Endpoint        string               `json:"endpoint"`
	Host            string               `json:"host"`
	ProtocolVersion int                  `json:"version,omitempty"`
	Rooms           []discovery.RoomCard `json:"rooms,omitempty"`
	Room            *discovery.RoomCard  `json:"room,omitempty"`
}

// MarshalJSON always emits a rooms array for list kinds and a room object for
// info, so JSON consumers get a stable shape even for empty results.
func (r RoomDiscoveryResult) MarshalJSON() ([]byte, error) {
	if r.Kind == DiscoveryKindInfo {
		return json.Marshal(struct {
			Kind     string              `json:"kind"`
			Endpoint string              `json:"endpoint"`
			Host     string              `json:"host"`
			Room     *discovery.RoomCard `json:"room,omitempty"`
		}{Kind: r.Kind, Endpoint: r.Endpoint, Host: r.Host, Room: r.Room})
	}
	rooms := r.Rooms
	if rooms == nil {
		rooms = []discovery.RoomCard{}
	}
	return json.Marshal(struct {
		Kind     string               `json:"kind"`
		Endpoint string               `json:"endpoint"`
		Host     string               `json:"host"`
		Version  int                  `json:"version"`
		Rooms    []discovery.RoomCard `json:"rooms"`
	}{Kind: r.Kind, Endpoint: r.Endpoint, Host: r.Host, Version: r.ProtocolVersion, Rooms: rooms})
}

// roomDiscoveryState caches the discovery host and paces outgoing discovery
// requests per account.
type roomDiscoveryState struct {
	mu        sync.Mutex
	baseURL   string
	baseURLAt time.Time
	gates     map[int]*discoveryGate
}

type discoveryGate struct {
	mu   sync.Mutex
	last time.Time
}

func newRoomDiscoveryState() *roomDiscoveryState {
	return &roomDiscoveryState{gates: make(map[int]*discoveryGate)}
}

func (s *roomDiscoveryState) gate(index int) *discoveryGate {
	s.mu.Lock()
	defer s.mu.Unlock()
	gate := s.gates[index]
	if gate == nil {
		gate = &discoveryGate{}
		s.gates[index] = gate
	}
	return gate
}

// withGate runs fn after at least discoveryRateInterval has passed since the
// previous discovery request for the same account. The gate is held for the
// duration of fn so concurrent requests for one account are serialized.
func (g *discoveryGate) withGate(ctx context.Context, fn func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.last.IsZero() {
		if delay := discoveryRateInterval - time.Since(g.last); delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	g.last = time.Now()
	return fn()
}

// discoveryClient returns the room discovery client for one request. Tests
// can substitute Dependencies.Discovery; otherwise the host is resolved from
// the public G79 release document (TransferServerNewHttpUrl, falling back to
// TransferServerHttpUrl) and cached briefly.
func (m *Manager) discoveryClient(ctx context.Context) (*discovery.Client, error) {
	if m.deps.Discovery != nil {
		return m.deps.Discovery.DiscoveryClient(ctx)
	}
	base, err := m.discoveryBaseURL(ctx)
	if err != nil {
		return nil, err
	}
	return &discovery.Client{BaseURL: base}, nil
}

func (m *Manager) discoveryBaseURL(ctx context.Context) (string, error) {
	state := m.discovery
	state.mu.Lock()
	if state.baseURL != "" && time.Since(state.baseURLAt) < discoveryBaseURLTTL {
		base := state.baseURL
		state.mu.Unlock()
		return base, nil
	}
	state.mu.Unlock()
	base, err := discovery.ResolveBaseURL(ctx, nil, "")
	if err != nil {
		return "", err
	}
	state.mu.Lock()
	state.baseURL, state.baseURLAt = base, time.Now()
	state.mu.Unlock()
	return base, nil
}

// DiscoverRooms runs one read-only room discovery request for the account at
// index. Results may contain other players' room data: they are returned to
// the caller only and are never logged, recorded as events, or written to
// diagnostics bundles or backups. Requests carry only the account's own UID
// and are paced to at most one per account per discoveryRateInterval.
func (m *Manager) DiscoverRooms(ctx context.Context, index int, request RoomDiscoveryRequest) (RoomDiscoveryResult, error) {
	kind := strings.TrimSpace(request.Kind)
	switch kind {
	case DiscoveryKindRelated, DiscoveryKindRecommend, DiscoveryKindInfo:
	default:
		return RoomDiscoveryResult{}, discoveryRequestError("未知的房间发现类型 %q（可选 related|recommend|info）", request.Kind)
	}
	limit := request.Limit
	if limit <= 0 {
		limit = discoveryDefaultLimit
	}
	if limit > discovery.MaxTotal {
		limit = discovery.MaxTotal
	}
	filterLabel := discoveryMinFilterLabel
	if request.FilterLabel != nil {
		filterLabel = *request.FilterLabel
	}
	if kind == DiscoveryKindRecommend && (filterLabel < discoveryMinFilterLabel || filterLabel > discoveryMaxFilterLabel) {
		return RoomDiscoveryResult{}, discoveryRequestError("filter_label 需为 -1 或 0–7，得到 %d", filterLabel)
	}

	m.mu.Lock()
	m.syncRoomsLocked()
	if index < 0 || index >= len(m.accounts) {
		m.mu.Unlock()
		return RoomDiscoveryResult{}, discoveryRequestError("账号序号超出范围")
	}
	record := m.accounts[index]
	roomID := uint32(0)
	if index < len(m.status.Rooms) {
		roomID = m.status.Rooms[index].RoomID
	}
	cfg := m.config.Config()
	m.mu.Unlock()

	uid, ok := parseDiscoveryUID(record.UID)
	if !ok {
		return RoomDiscoveryResult{}, discoveryRequestError("账号 %d 还没有有效的 UID，请先刷新资料或重新登录", index+1)
	}
	if kind == DiscoveryKindInfo && roomID == 0 {
		return RoomDiscoveryResult{}, discoveryRequestError("账号 %d 当前没有运行中的房间，无法回读房间信息", index+1)
	}
	version := discoveryProtocolVersion(cfg, record.ProfileID)
	result := RoomDiscoveryResult{Kind: kind, ProtocolVersion: version}
	err := m.discovery.gate(index).withGate(ctx, func() error {
		client, err := m.discoveryClient(ctx)
		if err != nil {
			return err
		}
		result.Host = client.BaseURL
		switch kind {
		case DiscoveryKindRelated:
			result.Endpoint = discovery.PathRelatedRooms
			rooms, err := client.RelatedRooms(ctx, uid, version, limit)
			if err != nil {
				return err
			}
			result.Rooms = capDiscoveryRooms(rooms, limit)
		case DiscoveryKindRecommend:
			result.Endpoint = discovery.PathRecommend
			rooms, err := client.Recommend(ctx, discovery.RecommendRequest{
				UID: uid, Version: version, IsNewSession: true, FilterLabel: filterLabel,
			})
			if err != nil {
				return err
			}
			result.Rooms = capDiscoveryRooms(rooms, limit)
		case DiscoveryKindInfo:
			result.Endpoint = discovery.PathSingleRoomInfo
			card, err := client.RoomInfo(ctx, uid, uint64(roomID))
			if err != nil {
				return err
			}
			result.Room = card
		}
		return nil
	})
	if err != nil {
		return RoomDiscoveryResult{}, err
	}
	return result, nil
}

func parseDiscoveryUID(value string) (uint64, bool) {
	uid, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil || uid == 0 {
		return 0, false
	}
	return uid, true
}

// discoveryProtocolVersion returns the TanLobby protocol ID sent as the
// discovery `version` parameter: the account's profile lobby_protocol_id
// (default 43), falling back to the verified default.
func discoveryProtocolVersion(cfg config.Config, profileID string) int {
	profile, ok := cfg.Profile(profileID)
	if !ok {
		profile, ok = cfg.Profile(cfg.DefaultProfileID())
	}
	if ok && profile.LobbyProtocolID > 0 {
		return int(profile.LobbyProtocolID)
	}
	return discovery.DefaultProtocolVersion
}

func capDiscoveryRooms(rooms []discovery.RoomCard, limit int) []discovery.RoomCard {
	if len(rooms) > limit {
		return rooms[:limit]
	}
	return rooms
}
