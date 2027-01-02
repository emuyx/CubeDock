package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// S3: transfer menu targets round-trip through JSON (omitempty when empty),
// normalize trims strings and caps the list.
func TestTransferTargetsRoundTripAndNormalize(t *testing.T) {
	cfg := Defaults()
	profile := cfg.Profiles[0]
	profile.ConnectionMode = ConnectionTransfer
	profile.TransferTargets = []TransferTarget{
		{Name: "  生存服 ", Address: " 203.0.113.5:19140 ", Note: " 主推 "},
		{Name: "创造服", Address: "203.0.113.6:19141"},
	}
	if err := profile.Validate(); err != nil {
		t.Fatal(err)
	}
	if !profile.Normalize(0) {
		t.Fatal("Normalize did not report trimmed targets")
	}
	if profile.TransferTargets[0].Name != "生存服" || profile.TransferTargets[0].Address != "203.0.113.5:19140" ||
		profile.TransferTargets[0].Note != "主推" {
		t.Fatalf("normalized targets = %+v", profile.TransferTargets)
	}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"transfer_targets":[{"name":"生存服","address":"203.0.113.5:19140","note":"主推"},{"name":"创造服","address":"203.0.113.6:19141"}]`) {
		t.Fatalf("marshaled profile = %s", raw)
	}

	// Empty targets are omitted (backup format 2 stays compatible).
	empty := DefaultProfile()
	raw, err = json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "transfer_targets") {
		t.Fatalf("empty transfer_targets not omitted: %s", raw)
	}

	// Normalize caps the list at MaxTransferTargets.
	tooMany := make([]TransferTarget, 0, MaxTransferTargets+2)
	for index := 0; index < MaxTransferTargets+2; index++ {
		tooMany = append(tooMany, TransferTarget{Name: "目标", Address: "127.0.0.1:19132"})
	}
	profile.TransferTargets = tooMany
	profile.Normalize(0)
	if len(profile.TransferTargets) != MaxTransferTargets {
		t.Fatalf("capped targets = %d, want %d", len(profile.TransferTargets), MaxTransferTargets)
	}
}

// S3: validation rejects empty names, long notes, bad addresses and too many
// targets (shared by Profile.Validate and the CLI config set path).
func TestTransferTargetsValidation(t *testing.T) {
	tooMany := make([]TransferTarget, 0, MaxTransferTargets+1)
	for index := 0; index < MaxTransferTargets+1; index++ {
		tooMany = append(tooMany, TransferTarget{Name: "目标", Address: "127.0.0.1:19132"})
	}
	cases := []struct {
		name    string
		targets []TransferTarget
		wantErr bool
	}{
		{name: "empty", targets: nil},
		{name: "valid", targets: []TransferTarget{
			{Name: "主服", Address: "127.0.0.1:19132"},
			{Name: "副服", Address: "203.0.113.5:19140", Note: "备用"},
		}},
		{name: "empty name", targets: []TransferTarget{{Name: " ", Address: "127.0.0.1:19132"}}, wantErr: true},
		{name: "long name", targets: []TransferTarget{{Name: strings.Repeat("名", 25), Address: "127.0.0.1:19132"}}, wantErr: true},
		{name: "long note", targets: []TransferTarget{{Name: "主服", Address: "127.0.0.1:19132", Note: strings.Repeat("注", 65)}}, wantErr: true},
		{name: "bad address", targets: []TransferTarget{{Name: "主服", Address: "not-an-address"}}, wantErr: true},
		{name: "bad port", targets: []TransferTarget{{Name: "主服", Address: "127.0.0.1:0"}}, wantErr: true},
		{name: "too many", targets: tooMany, wantErr: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			profile := validSchemaTestProfile()
			profile.TransferTargets = test.targets
			err := profile.Validate()
			if (err != nil) != test.wantErr {
				t.Fatalf("Validate error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
