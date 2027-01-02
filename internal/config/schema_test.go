package config

import (
	"reflect"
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
