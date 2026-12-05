package core

import (
	"context"
	"testing"

	"github.com/emuyx/cubedock/internal/netease"
)

func TestMemberDirectoryCachesProfiles(t *testing.T) {
	directory := newMemberDirectory()
	directory.SetLookup(0, func(context.Context, []string) (map[string]netease.PublicProfile, error) {
		return map[string]netease.PublicProfile{
			"123": {UID: "123", Name: "Alice"},
		}, nil
	})

	profiles, missing, lookup, seq := directory.Snapshot(0, []uint32{123})
	if len(profiles) != 0 || len(missing) != 1 || missing[0] != "123" || lookup == nil {
		t.Fatalf("first snapshot = profiles %v missing %v", profiles, missing)
	}
	directory.Fetch(0, seq, lookup, missing, nil)

	profiles, missing, _, _ = directory.Snapshot(0, []uint32{123})
	if profiles[123].Name != "Alice" || len(missing) != 0 {
		t.Fatalf("cached snapshot = profiles %v missing %v", profiles, missing)
	}
}

func TestMemberDirectoryClearInvalidatesLookup(t *testing.T) {
	directory := newMemberDirectory()
	directory.SetLookup(0, func(context.Context, []string) (map[string]netease.PublicProfile, error) {
		return map[string]netease.PublicProfile{"123": {Name: "Alice"}}, nil
	})
	_, missing, lookup, seq := directory.Snapshot(0, []uint32{123})
	directory.Clear(0)
	directory.Fetch(0, seq, lookup, missing, nil)

	if profiles, _, lookup, _ := directory.Snapshot(0, []uint32{123}); lookup != nil || len(profiles) != 0 {
		t.Fatalf("cache survived Clear: profiles %v lookup %v", profiles, lookup != nil)
	}
}
