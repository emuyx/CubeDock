package core

import (
	"context"
	"strconv"
	"time"

	"github.com/emuyx/cubedock/internal/netease"
)

// setMemberLookup attaches the room-owner's authenticated user lookup to one
// room. It is refreshed whenever the room re-authenticates.
func (m *Manager) setMemberLookup(index int, lookup func(context.Context, []string) (map[string]netease.PublicProfile, error)) {
	m.mu.Lock()
	m.memberLookupSeq[index]++
	m.memberLookup[index] = lookup
	m.memberProfiles[index] = make(map[uint32]netease.PublicProfile)
	m.memberLookupAt[index] = time.Time{}
	m.memberLookupBusy[index] = false
	m.mu.Unlock()
}

func (m *Manager) clearMemberLookup(index int) {
	m.mu.Lock()
	delete(m.memberLookup, index)
	delete(m.memberProfiles, index)
	delete(m.memberLookupSeq, index)
	delete(m.memberLookupAt, index)
	delete(m.memberLookupBusy, index)
	m.mu.Unlock()
}

// memberProfileSnapshot returns cached profiles and schedules one background
// batch lookup for IDs that are still missing. The lookup is throttled so the
// two-second UI polling does not hammer the social endpoint.
func (m *Manager) memberProfileSnapshot(index int, ids []uint32) (map[uint32]netease.PublicProfile, []string, func(context.Context, []string) (map[string]netease.PublicProfile, error), uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	profiles := m.memberProfiles[index]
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
	lookup := m.memberLookup[index]
	if lookup == nil || len(missing) == 0 || m.memberLookupBusy[index] ||
		time.Since(m.memberLookupAt[index]) < 15*time.Second {
		return cached, nil, nil, 0
	}
	m.memberLookupBusy[index] = true
	return cached, missing, lookup, m.memberLookupSeq[index]
}

func (m *Manager) fetchMemberProfiles(index int, seq uint64, lookup func(context.Context, []string) (map[string]netease.PublicProfile, error), uids []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	profiles, err := lookup(ctx, uids)

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.memberLookupSeq[index] != seq {
		return
	}
	m.memberLookupAt[index] = time.Now()
	m.memberLookupBusy[index] = false
	if err != nil {
		m.trace("玩家资料", "查询房间成员昵称失败: "+err.Error())
		return
	}
	cached := m.memberProfiles[index]
	if cached == nil {
		cached = make(map[uint32]netease.PublicProfile)
		m.memberProfiles[index] = cached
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
