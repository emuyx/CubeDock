package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emuyx/cubedock/internal/netease"
)

type fakeComponentAPI struct {
	mu         sync.Mutex
	owned      int
	search     int
	details    int
	developers int
	devItems   int
	claims     int
	err        error
}

func (f *fakeComponentAPI) setErr(err error) {
	f.mu.Lock()
	f.err = err
	f.mu.Unlock()
}

func (f *fakeComponentAPI) counts() (owned, search, claims int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owned, f.search, f.claims
}

func (f *fakeComponentAPI) OwnedComponents(context.Context) ([]netease.Component, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.owned++
	if f.err != nil {
		return nil, f.err
	}
	return []netease.Component{{ItemID: "1", Name: "owned"}}, nil
}

func (f *fakeComponentAPI) SearchComponents(_ context.Context, query netease.ComponentQuery) (netease.ComponentSearchResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.search++
	if f.err != nil {
		return netease.ComponentSearchResult{}, f.err
	}
	return netease.ComponentSearchResult{Components: []netease.Component{{ItemID: query.Keyword}}, Total: 1}, nil
}

func (f *fakeComponentAPI) ComponentDetails(_ context.Context, ids []string) ([]netease.Component, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.details++
	if f.err != nil {
		return nil, f.err
	}
	return []netease.Component{{ItemID: "detail"}}, nil
}

func (f *fakeComponentAPI) SearchDevelopers(context.Context, string, int, int) (netease.ComponentDeveloperResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.developers++
	if f.err != nil {
		return netease.ComponentDeveloperResult{}, f.err
	}
	return netease.ComponentDeveloperResult{Developers: []netease.Developer{{ID: "d1"}}, Total: 1}, nil
}

func (f *fakeComponentAPI) DeveloperComponents(context.Context, string, netease.ComponentQuery) (netease.ComponentSearchResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.devItems++
	if f.err != nil {
		return netease.ComponentSearchResult{}, f.err
	}
	return netease.ComponentSearchResult{Components: []netease.Component{{ItemID: "dev"}}, Total: 1}, nil
}

func (f *fakeComponentAPI) ClaimFreeComponent(_ context.Context, itemID string) (netease.ComponentClaim, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claims++
	if f.err != nil {
		return netease.ComponentClaim{}, f.err
	}
	return netease.ComponentClaim{ItemID: itemID, Confirmed: true}, nil
}

func newComponentCenterTestManager(t *testing.T, api componentAPI) *Manager {
	t.Helper()
	manager := newTestManager(t)
	manager.componentClientFactory = func(context.Context, int) (componentAPI, error) {
		return api, nil
	}
	oldRate, oldTTL := componentRateInterval, componentCacheTTL
	componentRateInterval = 0
	componentCacheTTL = 60 * time.Second
	t.Cleanup(func() {
		componentRateInterval = oldRate
		componentCacheTTL = oldTTL
	})
	return manager
}

func TestComponentCenterGateSerializesConcurrentRequests(t *testing.T) {
	oldRate := componentRateInterval
	componentRateInterval = 60 * time.Millisecond
	t.Cleanup(func() { componentRateInterval = oldRate })
	state := newComponentCenterState()
	var active, maxActive int32
	var wg sync.WaitGroup
	start := time.Now()
	for range []string{"a", "b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := state.withGate(context.Background(), "0", func() error {
				now := atomic.AddInt32(&active, 1)
				for {
					prev := atomic.LoadInt32(&maxActive)
					if now <= prev || atomic.CompareAndSwapInt32(&maxActive, prev, now) {
						break
					}
				}
				time.Sleep(20 * time.Millisecond)
				atomic.AddInt32(&active, -1)
				return nil
			})
			if err != nil {
				t.Errorf("withGate: %v", err)
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&maxActive); got != 1 {
		t.Fatalf("concurrent same-account requests overlapped: max active = %d", got)
	}
	if elapsed := time.Since(start); elapsed < 60*time.Millisecond {
		t.Fatalf("two gated requests took %v, want >= ~60ms pacing", elapsed)
	}
}

func TestComponentCenterCachesReadsAndExpires(t *testing.T) {
	componentRateInterval = 0
	componentCacheTTL = time.Hour
	api := &fakeComponentAPI{}
	manager := newComponentCenterTestManager(t, api)
	componentCacheTTL = 80 * time.Millisecond
	ctx := context.Background()

	q1 := netease.ComponentQuery{Keyword: "材质", Length: 20}
	if _, err := manager.ComponentSearch(ctx, 0, q1); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ComponentSearch(ctx, 0, q1); err != nil {
		t.Fatal(err)
	}
	if _, search, _ := api.counts(); search != 1 {
		t.Fatalf("search calls = %d, want 1 (cached)", search)
	}
	if _, err := manager.ComponentSearch(ctx, 0, netease.ComponentQuery{Keyword: "玩法", Length: 20}); err != nil {
		t.Fatal(err)
	}
	if _, search, _ := api.counts(); search != 2 {
		t.Fatalf("search calls = %d, want 2 (new query)", search)
	}
	time.Sleep(120 * time.Millisecond)
	if _, err := manager.ComponentSearch(ctx, 0, q1); err != nil {
		t.Fatal(err)
	}
	if _, search, _ := api.counts(); search != 3 {
		t.Fatalf("search calls = %d, want 3 (cache expired)", search)
	}
}

func TestComponentCenterRateLimitsPerAccount(t *testing.T) {
	componentRateInterval = 80 * time.Millisecond
	componentCacheTTL = time.Hour
	api := &fakeComponentAPI{}
	manager := newComponentCenterTestManager(t, api)
	componentRateInterval = 80 * time.Millisecond
	ctx := context.Background()

	start := time.Now()
	if _, err := manager.ComponentSearch(ctx, 0, netease.ComponentQuery{Keyword: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.ComponentSearch(ctx, 0, netease.ComponentQuery{Keyword: "b"}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 60*time.Millisecond {
		t.Fatalf("two same-account requests took %v, want >= ~80ms", elapsed)
	}

	// A cached response does not wait for the rate gate.
	start = time.Now()
	if _, err := manager.ComponentSearch(ctx, 0, netease.ComponentQuery{Keyword: "a"}); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 40*time.Millisecond {
		t.Fatalf("cached response took %v", elapsed)
	}
}

func TestComponentCenterClaimInvalidatesCache(t *testing.T) {
	api := &fakeComponentAPI{}
	manager := newComponentCenterTestManager(t, api)
	ctx := context.Background()

	if _, err := manager.AccountComponents(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if owned, _, _ := api.counts(); owned != 1 {
		t.Fatalf("owned calls = %d, want 1", owned)
	}
	if _, err := manager.ClaimComponent(ctx, 0, "4692104640081306708"); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.AccountComponents(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if owned, _, claims := api.counts(); owned != 2 || claims != 1 {
		t.Fatalf("owned=%d claims=%d, want owned=2 claims=1", owned, claims)
	}
}

func TestComponentCenterDoesNotCacheErrors(t *testing.T) {
	api := &fakeComponentAPI{err: errors.New("netease down")}
	manager := newComponentCenterTestManager(t, api)
	ctx := context.Background()

	if _, err := manager.ComponentSearch(ctx, 0, netease.ComponentQuery{Keyword: "x"}); err == nil {
		t.Fatal("expected error")
	}
	if _, err := manager.ComponentSearch(ctx, 0, netease.ComponentQuery{Keyword: "x"}); err == nil {
		t.Fatal("expected error")
	}
	if _, search, _ := api.counts(); search != 2 {
		t.Fatalf("errors must not be cached: search calls = %d", search)
	}
	api.setErr(nil)
	if _, err := manager.ComponentSearch(ctx, 0, netease.ComponentQuery{Keyword: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, search, _ := api.counts(); search != 3 {
		t.Fatalf("search calls after recovery = %d, want 3", search)
	}
}
