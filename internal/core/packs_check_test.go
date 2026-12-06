package core

import (
	"testing"

	"github.com/emuyx/cubedock/internal/limboruntime"
)

func TestCompareResourcePacksFindsMissingAndExtra(t *testing.T) {
	local := []ResourcePack{
		{UUID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", Version: "1.0.0"},
		{UUID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", Version: "1.0.0"},
		{UUID: ""},
	}
	upstream := []limboruntime.PackInfo{
		{UUID: "AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA", Version: "1.0.0"},
		{UUID: "cccccccc-cccc-cccc-cccc-cccccccccccc", Version: "2.0.0"},
	}
	missing, extra, warnings := compareResourcePacks(local, upstream)
	if len(missing) != 1 || missing[0].UUID != "cccccccc-cccc-cccc-cccc-cccccccccccc" {
		t.Fatalf("missing = %+v", missing)
	}
	if len(extra) != 1 || extra[0].UUID != "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb" {
		t.Fatalf("extra = %+v", extra)
	}
	if len(warnings) != 2 {
		t.Fatalf("warnings = %v", warnings)
	}
}

func TestCompareResourcePacksClean(t *testing.T) {
	local := []ResourcePack{{UUID: "a", Version: "1"}}
	upstream := []limboruntime.PackInfo{{UUID: "A", Version: "1"}}
	missing, extra, warnings := compareResourcePacks(local, upstream)
	if len(missing) != 0 || len(extra) != 0 || len(warnings) != 0 {
		t.Fatalf("missing=%v extra=%v warnings=%v", missing, extra, warnings)
	}
}
