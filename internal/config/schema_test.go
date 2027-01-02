package config

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The schema must stay in sync with the Profile struct: every field key is a
// real json field, every group exists, and selects/numbers carry their
// options/bounds.
func TestProfileSchemaMatchesProfileStruct(t *testing.T) {
	tags := map[string]bool{}
	typ := reflect.TypeOf(Profile{})
	for i := 0; i < typ.NumField(); i++ {
		tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		if tag != "" && tag != "-" {
			tags[tag] = true
		}
	}
	schema := ProfileSchema()
	if schema.Version <= 0 || len(schema.Groups) == 0 || len(schema.Fields) == 0 {
		t.Fatalf("schema is empty: %+v", schema)
	}
	groups := map[string]bool{}
	for _, group := range schema.Groups {
		groups[group.Key] = true
	}
	seen := map[string]bool{}
	for _, field := range schema.Fields {
		if seen[field.Key] {
			t.Errorf("duplicate field %q", field.Key)
		}
		seen[field.Key] = true
		if !tags[field.Key] {
			t.Errorf("schema field %q is not a Profile json field", field.Key)
		}
		if !groups[field.Group] {
			t.Errorf("field %q uses unknown group %q", field.Key, field.Group)
		}
		if field.Label == "" {
			t.Errorf("field %q has no label", field.Key)
		}
		if field.Type == "select" && len(field.Options) == 0 {
			t.Errorf("select field %q has no options", field.Key)
		}
		if field.Numeric {
			if field.Type != "select" {
				t.Errorf("field %q is numeric but not a select", field.Key)
			}
			for _, option := range field.Options {
				if _, err := strconv.Atoi(option.Value); err != nil {
					t.Errorf("numeric select %q option %q is not an integer", field.Key, option.Value)
				}
			}
		}
		if field.Type == "number" && (field.Min == nil || field.Max == nil) {
			t.Errorf("number field %q lacks bounds", field.Key)
		}
		if field.Type == "tags" && len(field.Options) == 0 {
			t.Errorf("tags field %q has no options", field.Key)
		}
	}
	for _, key := range []string{
		"name", "connection_mode", "upstream", "room_name", "max_players", "min_level",
		"privacy", "room_tags", "item_ids", "limbo_upstream", "auto_transfer",
	} {
		if !seen[key] {
			t.Errorf("schema is missing editable field %q", key)
		}
	}
	for _, template := range schema.Templates {
		if template.Key == "" || template.Label == "" || len(template.Values) == 0 {
			t.Errorf("invalid template %+v", template)
		}
		for key := range template.Values {
			if !seen[key] {
				t.Errorf("template %q sets unknown field %q", template.Key, key)
			}
		}
	}
}

// validSchemaTestProfile is a fully valid profile used as the baseline for the
// schema cross-checks below.
func validSchemaTestProfile() Profile {
	return Profile{
		ID:              "default",
		Name:            "默认配置",
		ConnectionMode:  ConnectionProxy,
		Upstream:        "127.0.0.1:19132",
		LimboUpstream:   "127.0.0.1:19133",
		RoomName:        "来和我一起玩吧！",
		RoomGameVersion: "1.21.130.0",
		LobbyProtocolID: 43,
		MaxPlayers:      10,
		RetrySeconds:    10,
	}
}

// applyProfileField writes one raw JSON value into the baseline profile and
// runs Profile.Validate, so schema bounds are checked against the real
// validator without hand-listing the Go field mapping.
func applyProfileField(t *testing.T, base Profile, key string, value any) error {
	t.Helper()
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatalf("marshal baseline: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal baseline: %v", err)
	}
	fields[key] = value
	raw, err = json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal %s: %v", key, err)
	}
	var profile Profile
	if err := json.Unmarshal(raw, &profile); err != nil {
		return err // values outside the Go type range are rejected as well
	}
	return profile.Validate()
}

// TestProfileSchemaBoundsMatchValidate keeps the schema bounds (used by the
// console and the CLI) aligned with Profile.Validate (E5): every number field
// accepts its schema min/max and rejects min-1/max+1.
func TestProfileSchemaBoundsMatchValidate(t *testing.T) {
	base := validSchemaTestProfile()
	if err := base.Validate(); err != nil {
		t.Fatalf("baseline profile must be valid: %v", err)
	}
	for _, field := range ProfileSchema().Fields {
		if field.Type != "number" || field.Min == nil || field.Max == nil {
			continue
		}
		minimum, maximum := *field.Min, *field.Max
		for _, value := range []int{minimum, maximum} {
			if err := applyProfileField(t, base, field.Key, value); err != nil {
				t.Errorf("%s=%d (schema bound) rejected by Validate: %v", field.Key, value, err)
			}
		}
		for _, value := range []int{minimum - 1, maximum + 1} {
			if err := applyProfileField(t, base, field.Key, value); err == nil {
				t.Errorf("%s=%d outside schema bounds %d–%d was accepted", field.Key, value, minimum, maximum)
			}
		}
	}
}

// TestProfileSchemaRoomTagsMatchOfficialLabels locks the lobby tag labels to
// the official client wording (游戏内设置→多人游戏→世界标签, 2027-01-01 capture):
// the 7th tag is 对抗 (value 6), not 竞技.
func TestProfileSchemaRoomTagsMatchOfficialLabels(t *testing.T) {
	want := []string{"生存", "创造", "冒险", "模拟", "动作", "建筑", "对抗", "休闲"}
	fields := ProfileSchema().Fields
	var tags *FieldSchema
	for i := range fields {
		if fields[i].Key == "room_tags" {
			tags = &fields[i]
			break
		}
	}
	if tags == nil {
		t.Fatal("room_tags field missing from schema")
	}
	if len(tags.Options) != len(want) {
		t.Fatalf("room_tags has %d options, want %d", len(tags.Options), len(want))
	}
	for i, option := range tags.Options {
		if option.Value != strconv.Itoa(i) || option.Label != want[i] {
			t.Errorf("room_tags option %d = {%q, %q}, want {%q, %q}", i, option.Value, option.Label, strconv.Itoa(i), want[i])
		}
	}
}

// TestProfileSchemaSelectOptionsMatchValidate checks that every select option
// is accepted by Profile.Validate and that numeric selects really store
// numbers (a string value would fail to decode into the numeric Go field).
func TestProfileSchemaSelectOptionsMatchValidate(t *testing.T) {
	base := validSchemaTestProfile()
	for _, field := range ProfileSchema().Fields {
		if field.Type != "select" {
			continue
		}
		for _, option := range field.Options {
			value := any(option.Value)
			if field.Numeric {
				number, err := strconv.Atoi(option.Value)
				if err != nil {
					t.Errorf("%s: numeric option %q is not an integer", field.Key, option.Value)
					continue
				}
				value = number
			}
			if err := applyProfileField(t, base, field.Key, value); err != nil {
				t.Errorf("%s=%v (schema option %q) rejected by Validate: %v", field.Key, value, option.Value, err)
			}
		}
	}
}
