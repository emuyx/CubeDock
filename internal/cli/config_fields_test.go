package cli

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
)

func validCLITestProfile() config.Profile {
	return config.Profile{
		ID:              "default",
		Name:            "默认配置",
		ConnectionMode:  config.ConnectionProxy,
		Upstream:        "127.0.0.1:19132",
		LimboUpstream:   "127.0.0.1:19133",
		RoomName:        "来和我一起玩吧！",
		RoomGameVersion: "1.21.130.0",
		LobbyProtocolID: 43,
		MaxPlayers:      10,
		RetrySeconds:    10,
	}
}

// TestProfileFieldsMatchSchema keeps CLI config get/set in sync with the
// server schema (config.ProfileSchema): every schema field is readable and
// writable, number bounds match, select options are accepted and the schema
// maxima for tags/item_ids are enforced.
func TestProfileFieldsMatchSchema(t *testing.T) {
	for _, field := range config.ProfileSchema().Fields {
		profile := validCLITestProfile()
		if _, err := getProfileField(profile, field.Key); err != nil {
			t.Errorf("config get cannot read schema field %s: %v", field.Key, err)
		}
		switch field.Type {
		case "number":
			if field.Min == nil || field.Max == nil {
				t.Errorf("number field %s has no schema bounds", field.Key)
				continue
			}
			for _, value := range []int{*field.Min, *field.Max} {
				if err := setProfileField(&profile, field.Key, strconv.Itoa(value)); err != nil {
					t.Errorf("config set %s=%d (schema bound): %v", field.Key, value, err)
				}
			}
			for _, value := range []int{*field.Min - 1, *field.Max + 1} {
				if err := setProfileField(&profile, field.Key, strconv.Itoa(value)); err == nil {
					t.Errorf("config set %s=%d outside schema bounds was accepted", field.Key, value)
				}
			}
		case "select":
			largest := 0
			for _, option := range field.Options {
				if err := setProfileField(&profile, field.Key, option.Value); err != nil {
					t.Errorf("config set %s=%q (schema option): %v", field.Key, option.Value, err)
				}
				if number, err := strconv.Atoi(option.Value); err == nil && number > largest {
					largest = number
				}
			}
			if field.Numeric {
				if err := setProfileField(&profile, field.Key, strconv.Itoa(largest+1)); err == nil {
					t.Errorf("config set %s=%d above the schema options was accepted", field.Key, largest+1)
				}
			}
		case "switch":
			if err := setProfileField(&profile, field.Key, "true"); err != nil {
				t.Errorf("config set %s=true: %v", field.Key, err)
			}
		case "password":
			if err := setProfileField(&profile, field.Key, "123456"); err != nil {
				t.Errorf("config set %s: %v", field.Key, err)
			}
		case "tags":
			if field.Max == nil || len(field.Options) <= *field.Max {
				t.Errorf("tags field %s has no usable max/options", field.Key)
				continue
			}
			accepted := make([]string, 0, *field.Max)
			for _, option := range field.Options[:*field.Max] {
				accepted = append(accepted, option.Value)
			}
			if err := setProfileField(&profile, field.Key, strings.Join(accepted, " ")); err != nil {
				t.Errorf("config set %s with the schema max tags: %v", field.Key, err)
			}
			over := make([]string, 0, *field.Max+1)
			for _, option := range field.Options[:*field.Max+1] {
				over = append(over, option.Value)
			}
			if err := setProfileField(&profile, field.Key, strings.Join(over, " ")); err == nil {
				t.Errorf("config set %s with more than %d tags was accepted", field.Key, *field.Max)
			}
		case "item_ids":
			if field.Max == nil {
				t.Errorf("item_ids field %s has no schema max", field.Key)
				continue
			}
			accepted := make([]string, 0, *field.Max)
			for index := 1; index <= *field.Max; index++ {
				accepted = append(accepted, strconv.Itoa(index))
			}
			if err := setProfileField(&profile, field.Key, strings.Join(accepted, ",")); err != nil {
				t.Errorf("config set %s with the schema max ids: %v", field.Key, err)
			}
			over := append(append([]string{}, accepted...), strconv.Itoa(*field.Max+1))
			if err := setProfileField(&profile, field.Key, strings.Join(over, ",")); err == nil {
				t.Errorf("config set %s with more than %d ids was accepted", field.Key, *field.Max)
			}
		case "targets":
			if field.Max == nil {
				t.Errorf("targets field %s has no schema max", field.Key)
				continue
			}
			entries := make([]map[string]string, 0, *field.Max)
			for index := 0; index < *field.Max; index++ {
				entries = append(entries, map[string]string{
					"name":    "目标" + strconv.Itoa(index+1),
					"address": "127.0.0.1:" + strconv.Itoa(19200+index),
				})
			}
			raw, err := json.Marshal(entries)
			if err != nil {
				t.Fatal(err)
			}
			if err := setProfileField(&profile, field.Key, string(raw)); err != nil {
				t.Errorf("config set %s with the schema max targets: %v", field.Key, err)
			}
			over := append(entries, map[string]string{"name": "多一个", "address": "127.0.0.1:19300"})
			overRaw, err := json.Marshal(over)
			if err != nil {
				t.Fatal(err)
			}
			if err := setProfileField(&profile, field.Key, string(overRaw)); err == nil {
				t.Errorf("config set %s with more than %d targets was accepted", field.Key, *field.Max)
			}
		default: // text, textarea
			if err := setProfileField(&profile, field.Key, "x"); err != nil {
				t.Errorf("config set %s: %v", field.Key, err)
			}
		}
	}
}
