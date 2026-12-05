package core

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/netease"
)

type memberLookupFunc func(context.Context, []string) (map[string]netease.PublicProfile, error)

// memberDirectory owns the room member profile cache and the background lookup
// throttle. It is independent from Manager's room/config state.
type memberDirectory struct {
	mu       sync.Mutex
	lookups  map[int]memberLookupFunc
	profiles map[int]map[uint32]netease.PublicProfile
	seq      map[int]uint64
	at       map[int]time.Time
	busy     map[int]bool
}

func newMemberDirectory() *memberDirectory {
	return &memberDirectory{
		lookups:  make(map[int]memberLookupFunc),
		profiles: make(map[int]map[uint32]netease.PublicProfile),
		seq:      make(map[int]uint64),
		at:       make(map[int]time.Time),
		busy:     make(map[int]bool),
	}
}

// SetLookup attaches the room-owner's authenticated user lookup to one room.
// It is refreshed whenever the room re-authenticates.
func (d *memberDirectory) SetLookup(index int, lookup memberLookupFunc) {
	d.mu.Lock()
	d.seq[index]++
	d.lookups[index] = lookup
	d.profiles[index] = make(map[uint32]netease.PublicProfile)
	d.at[index] = time.Time{}
	d.busy[index] = false
	d.mu.Unlock()
}

// Clear releases one room's cache and lookup.
func (d *memberDirectory) Clear(index int) {
	d.mu.Lock()
	delete(d.lookups, index)
	delete(d.profiles, index)
	delete(d.seq, index)
	delete(d.at, index)
	delete(d.busy, index)
	d.mu.Unlock()
}

// Snapshot returns cached profiles and schedules one background batch lookup
// for IDs that are still missing. The lookup is throttled so the two-second UI
// polling does not hammer the social endpoint.
func (d *memberDirectory) Snapshot(index int, ids []uint32) (map[uint32]netease.PublicProfile, []string, memberLookupFunc, uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	profiles := d.profiles[index]
	cached := make(map[uint32]netease.PublicProfile, len(ids))
	missing := make([]string, 0, len(ids))
	seen := make(map[uint32]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if profile, ok := profiles[id]; ok && profile.Name != "" {
			cached[id] = profile
			continue
		}
		missing = append(missing, strconv.FormatUint(uint64(id), 10))
	}
	lookup := d.lookups[index]
	if lookup == nil || len(missing) == 0 || d.busy[index] ||
		time.Since(d.at[index]) < 15*time.Second {
		return cached, nil, nil, 0
	}
	d.busy[index] = true
	return cached, missing, lookup, d.seq[index]
}

// Fetch resolves one batch and merges it into the room cache. A newer
// SetLookup/Clear for the same room invalidates the result.
func (d *memberDirectory) Fetch(index int, seq uint64, lookup memberLookupFunc, uids []string, trace func(string)) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	profiles, err := lookup(ctx, uids)

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.seq[index] != seq {
		return
	}
	d.at[index] = time.Now()
	d.busy[index] = false
	if err != nil {
		if trace != nil {
			trace("查询房间成员昵称失败: " + err.Error())
		}
		return
	}
	cached := d.profiles[index]
	if cached == nil {
		cached = make(map[uint32]netease.PublicProfile)
		d.profiles[index] = cached
	}
	for uid, profile := range profiles {
		if profile.Name == "" {
			continue
		}
		parsed, parseErr := strconv.ParseUint(uid, 10, 32)
		if parseErr != nil {
			continue
		}
		if profile.UID == "" {
			profile.UID = uid
		}
		cached[uint32(parsed)] = profile
	}
}
