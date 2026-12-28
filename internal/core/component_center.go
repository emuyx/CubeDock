package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/netease"
)

// Component-center read caching and request pacing. The NetEase component
// APIs are private client endpoints; caching repeated lookups for 60 seconds
// and spacing outgoing requests to one per second per account keeps the
// console responsive without hammering them.
var (
	componentCacheTTL     = 60 * time.Second
	componentRateInterval = time.Second
)

const componentCacheMaxEntries = 256

// componentAPI is the subset of *netease.Client used by the component center.
// It is an interface so tests can substitute a fake client.
type componentAPI interface {
	OwnedComponents(ctx context.Context) ([]netease.Component, error)
	SearchComponents(ctx context.Context, query netease.ComponentQuery) (netease.ComponentSearchResult, error)
	ComponentDetails(ctx context.Context, itemIDs []string) ([]netease.Component, error)
	SearchDevelopers(ctx context.Context, keyword string, offset, length int) (netease.ComponentDeveloperResult, error)
	DeveloperComponents(ctx context.Context, developerID string, query netease.ComponentQuery) (netease.ComponentSearchResult, error)
	ClaimFreeComponent(ctx context.Context, itemID string) (netease.ComponentClaim, error)
}

type componentCacheEntry struct {
	value   any
	expires time.Time
}

type componentGate struct {
	mu   sync.Mutex
	last time.Time
}

type componentCenterState struct {
	mu      sync.Mutex
	entries map[string]componentCacheEntry
	gates   map[string]*componentGate
}

func newComponentCenterState() *componentCenterState {
	return &componentCenterState{
		entries: make(map[string]componentCacheEntry),
		gates:   make(map[string]*componentGate),
	}
}

func (s *componentCenterState) get(key string, now time.Time) (any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[key]
	if !ok {
		return nil, false
	}
	if !entry.expires.After(now) {
		delete(s.entries, key)
		return nil, false
	}
	return entry.value, true
}

func (s *componentCenterState) put(key string, value any, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.entries) >= componentCacheMaxEntries {
		for k, entry := range s.entries {
			if !entry.expires.After(now) {
				delete(s.entries, k)
			}
		}
		if len(s.entries) >= componentCacheMaxEntries {
			for k := range s.entries {
				delete(s.entries, k)
				break
			}
		}
	}
	s.entries[key] = componentCacheEntry{value: value, expires: now.Add(componentCacheTTL)}
}

func (s *componentCenterState) invalidatePrefix(prefix string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.entries {
		if strings.HasPrefix(key, prefix) {
			delete(s.entries, key)
		}
	}
}

func (s *componentCenterState) gateFor(account string) *componentGate {
	s.mu.Lock()
	defer s.mu.Unlock()
	gate := s.gates[account]
	if gate == nil {
		gate = &componentGate{}
		s.gates[account] = gate
	}
	return gate
}

// withGate runs fn after at least componentRateInterval has passed since the
// previous request for the same account. The gate is held for the duration of
// fn so concurrent requests for one account are serialized.
func (s *componentCenterState) withGate(ctx context.Context, account string, fn func() error) error {
	gate := s.gateFor(account)
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if !gate.last.IsZero() {
		if delay := componentRateInterval - time.Since(gate.last); delay > 0 {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	gate.last = time.Now()
	return fn()
}

// componentClient resolves the account's PE/social session for component-center
// requests. Read-only metadata is public, but NetEase still requires a signed
// account request.
func (m *Manager) componentClient(ctx context.Context, index int) (*netease.Client, error) {
	admin, err := m.socialAdminFor(ctx, index)
	if err != nil {
		return nil, err
	}
	client, ok := admin.(*netease.Client)
	if !ok {
		return nil, fmt.Errorf("当前账号客户端不支持组件中心")
	}
	return client, nil
}

func (m *Manager) componentAPIFor(ctx context.Context, index int) (componentAPI, error) {
	if m.componentClientFactory != nil {
		return m.componentClientFactory(ctx, index)
	}
	return m.componentClient(ctx, index)
}

// componentOwnerKey identifies one account session for cache isolation and
// rate limiting without storing the raw session token in map keys.
func (m *Manager) componentOwnerKey(index int) string {
	m.mu.Lock()
	token := ""
	if index >= 0 && index < len(m.tokens) {
		token = strings.TrimSpace(m.tokens[index])
	}
	m.mu.Unlock()
	sum := sha256.Sum256([]byte(token))
	return fmt.Sprintf("%d:%s", index, hex.EncodeToString(sum[:8]))
}

func (m *Manager) componentState() *componentCenterState {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.componentCenter == nil {
		m.componentCenter = newComponentCenterState()
	}
	return m.componentCenter
}

// componentRead serves one read-only component-center call through the cache
// and per-account rate gate. Only successful results are cached.
func componentRead[T any](m *Manager, ctx context.Context, index int, op string, args any, load func(componentAPI) (T, error)) (T, error) {
	var zero T
	state := m.componentState()
	owner := m.componentOwnerKey(index)
	key := owner + "|" + op
	if args != nil {
		if raw, err := json.Marshal(args); err == nil {
			key += "|" + string(raw)
		}
	}
	if value, ok := state.get(key, time.Now()); ok {
		if typed, ok := value.(T); ok {
			return typed, nil
		}
	}
	var value T
	err := state.withGate(ctx, strconv.Itoa(index), func() error {
		if cached, ok := state.get(key, time.Now()); ok {
			if typed, ok := cached.(T); ok {
				value = typed
				return nil
			}
		}
		client, err := m.componentAPIFor(ctx, index)
		if err != nil {
			return err
		}
		loaded, err := load(client)
		if err != nil {
			return err
		}
		value = loaded
		state.put(key, value, time.Now())
		return nil
	})
	if err != nil {
		return zero, err
	}
	return value, nil
}

// AccountComponents lists the components owned by one account. The list is a
// convenience/"favorites" source for the room component picker; room components
// do not require ownership.
func (m *Manager) AccountComponents(ctx context.Context, index int) ([]netease.Component, error) {
	return componentRead(m, ctx, index, "owned", nil, func(client componentAPI) ([]netease.Component, error) {
		return client.OwnedComponents(ctx)
	})
}

// ComponentSearch performs a read-only component-center search.
func (m *Manager) ComponentSearch(ctx context.Context, index int, query netease.ComponentQuery) (netease.ComponentSearchResult, error) {
	return componentRead(m, ctx, index, "search", query, func(client componentAPI) (netease.ComponentSearchResult, error) {
		return client.SearchComponents(ctx, query)
	})
}

// ComponentDetails resolves names/metadata for item ids configured on a room
// profile. Ownership is not required.
func (m *Manager) ComponentDetails(ctx context.Context, index int, itemIDs []string) ([]netease.Component, error) {
	return componentRead(m, ctx, index, "details", itemIDs, func(client componentAPI) ([]netease.Component, error) {
		return client.ComponentDetails(ctx, itemIDs)
	})
}

// ComponentDevelopers searches component-center developers.
func (m *Manager) ComponentDevelopers(ctx context.Context, index int, keyword string, offset, length int) (netease.ComponentDeveloperResult, error) {
	args := struct {
		Keyword string
		Offset  int
		Length  int
	}{Keyword: keyword, Offset: offset, Length: length}
	return componentRead(m, ctx, index, "developers", args, func(client componentAPI) (netease.ComponentDeveloperResult, error) {
		return client.SearchDevelopers(ctx, keyword, offset, length)
	})
}

// DeveloperComponents lists one developer's components.
func (m *Manager) DeveloperComponents(ctx context.Context, index int, developerID string, query netease.ComponentQuery) (netease.ComponentSearchResult, error) {
	args := struct {
		DeveloperID string
		Query       netease.ComponentQuery
	}{DeveloperID: developerID, Query: query}
	return componentRead(m, ctx, index, "developer-items", args, func(client componentAPI) (netease.ComponentSearchResult, error) {
		return client.DeveloperComponents(ctx, developerID, query)
	})
}

// ClaimComponent claims a free component for the account. Paid items are
// rejected by the client before any purchase request is sent. A successful
// claim invalidates the account's cached component lists.
func (m *Manager) ClaimComponent(ctx context.Context, index int, itemID string) (netease.ComponentClaim, error) {
	state := m.componentState()
	owner := m.componentOwnerKey(index)
	var claim netease.ComponentClaim
	err := state.withGate(ctx, strconv.Itoa(index), func() error {
		client, err := m.componentAPIFor(ctx, index)
		if err != nil {
			return err
		}
		claim, err = client.ClaimFreeComponent(ctx, itemID)
		return err
	})
	if err != nil {
		return claim, err
	}
	state.invalidatePrefix(owner)
	return claim, nil
}
