package core

import (
	"context"
	"testing"

	"github.com/emuyx/cubedock/internal/netease"
)

func TestMemberNameLookupCachesProfiles(t *testing.T) {
	manager := newTestManager(t)
	manager.setMemberLookup(0, func(context.Context, []string) (map[string]netease.PublicProfile, error) {
		return map[string]netease.PublicProfile{
			"123": {UID: "123", Name: "Alice"},
		}, nil
	})

	profiles, missing, lookup, seq := manager.memberProfileSnapshot(0, []uint32{123})
	if len(profiles) != 0 || len(missing) != 1 || missing[0] != "123" || lookup == nil {
		t.Fatalf("first snapshot = profiles %v missing %v", profiles, missing)
	}
	manager.fetchMemberProfiles(0, seq, lookup, missing)

	profiles, missing, _, _ = manager.memberProfileSnapshot(0, []uint32{123})
	if profiles[123].Name != "Alice" || len(missing) != 0 {
		t.Fatalf("cached snapshot = profiles %v missing %v", profiles, missing)
	}
}
