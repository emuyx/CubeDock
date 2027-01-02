package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// parseNewProfileDefaults extracts the object literal returned by newProfile()
// in webui-src/src/configForm.jsx. Template-literal values (generated ids,
// names and ports) are reported as "<template>".
func parseNewProfileDefaults(t *testing.T, source string) map[string]any {
	t.Helper()
	start := strings.Index(source, "export function newProfile(")
	if start < 0 {
		t.Fatal("newProfile() not found in configForm.jsx")
	}
	rest := source[start:]
	returnAt := strings.Index(rest, "return {")
	if returnAt < 0 {
		t.Fatal("return object not found in newProfile()")
	}
	body := rest[returnAt+len("return {"):]
	end := strings.Index(body, "\n  };")
	if end < 0 {
		t.Fatal("end of newProfile() object not found")
	}
	fields := make(map[string]any)
	for _, rawLine := range strings.Split(body[:end], "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(rawLine), ","))
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			t.Fatalf("unexpected line in newProfile(): %q", line)
		}
		fields[strings.TrimSpace(key)] = parseJSValue(t, strings.TrimSpace(value))
	}
	return fields
}

func parseJSValue(t *testing.T, value string) any {
	t.Helper()
	switch {
	case strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'"):
		return strings.TrimSuffix(strings.TrimPrefix(value, "'"), "'")
	case value == "true":
		return true
	case value == "false":
		return false
	case value == "[]":
		return []any{}
	case strings.HasPrefix(value, "`") && strings.HasSuffix(value, "`"):
		return "<template>"
	default:
		number, err := strconv.ParseFloat(value, 64)
		if err != nil {
			t.Fatalf("unsupported JS literal %q", value)
		}
		return number
	}
}

func jsonEquivalent(a, b any) bool {
	rawA, errA := json.Marshal(a)
	rawB, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(rawA) == string(rawB)
}

// E5: the profile defaults the console uses for a new profile (newProfile in
// webui-src/src/configForm.jsx) must stay in sync with config.DefaultProfile
// and its Effective* fallbacks. Generated values (id, name, limbo_upstream)
// are skipped; everything else is compared.
func TestFrontendNewProfileDefaultsMatchGo(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "webui-src", "src", "configForm.jsx"))
	if err != nil {
		t.Skipf("webui-src not available: %v", err)
	}
	fields := parseNewProfileDefaults(t, string(source))
	profile := DefaultProfile()
	want := map[string]any{
		"connection_mode":         profile.ConnectionMode,
		"upstream":                profile.Upstream,
		"proxy_protocol_v2":       profile.ProxyProtocolV2,
		"limbo_packs_dir":         profile.LimboPacksDir,
		"limbo_auto_pull_packs":   profile.LimboAutoPullPacks,
		"auto_transfer":           profile.EffectiveAutoTransfer(),
		"limbo_form_title":        profile.LimboFormTitle,
		"limbo_form_content":      profile.LimboFormContent,
		"limbo_form_button":       profile.LimboFormButton,
		"lobby_protocol_id":       float64(profile.LobbyProtocolID),
		"lobby_platform":          float64(profile.LobbyPlatform),
		"room_name":               profile.RoomName,
		"room_game_version":       profile.RoomGameVersion,
		"room_password":           profile.RoomPassword,
		"item_ids":                []any{},
		"max_players":             float64(profile.MaxPlayers),
		"privacy":                 float64(profile.EffectivePrivacy()),
		"friends_only":            profile.FriendsOnly,
		"disallow_pc":             profile.DisallowPC,
		"auto_accept_friends":     profile.AutoAcceptFriends,
		"allow_pvp":               profile.AllowPvP,
		"player_auth":             float64(profile.EffectivePlayerAuth()),
		"game_type":               float64(profile.GameType),
		"ready_broadcast_seconds": float64(profile.ReadyBroadcastSeconds),
		"room_refresh_minutes":    float64(profile.RoomRefreshMinutes),
		"retry_seconds":           float64(profile.RetrySeconds),
	}
	dynamic := map[string]bool{"id": true, "name": true, "limbo_upstream": true}
	for key, got := range fields {
		if dynamic[key] {
			continue
		}
		expected, ok := want[key]
		if !ok {
			t.Errorf("frontend newProfile() field %q has no Go counterpart", key)
			continue
		}
		if !jsonEquivalent(got, expected) {
			t.Errorf("field %q: frontend %#v != Go %#v", key, got, expected)
		}
		delete(want, key)
	}
	for key := range want {
		t.Errorf("Go default %q missing from frontend newProfile()", key)
	}
	if limbo, ok := fields["limbo_upstream"].(string); !ok || limbo != "<template>" {
		t.Errorf("limbo_upstream should be generated from the port template, got %#v", fields["limbo_upstream"])
	}
}
