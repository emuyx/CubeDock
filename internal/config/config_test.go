package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadCreatesDefaultsAndPersistsChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, Defaults()) {
		t.Fatalf("defaults = %+v", loaded)
	}
	loaded.Profiles[0].RoomName = "CubeDock test"
	if err = Save(path, loaded); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil || again.Profiles[0].RoomName != "CubeDock test" {
		t.Fatalf("reload = %+v, %v", again, err)
	}
}

func TestLoadMigratesLegacyFlatConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	legacy := map[string]any{
		"auth_server": "https://legacy.example", "auth_mode": "embedded",
		"netease_engine_version": "3.9.15.297907", "max_players": 40,
		"lobby_protocol_id": 0, "upstream": "127.0.0.1:19132",
		"room_name": "test", "room_game_version": "1.21.120.0",
		"web_port": 18321, "retry_seconds": 10,
	}
	raw, _ := json.Marshal(legacy)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Profiles) != 1 {
		t.Fatalf("profiles = %+v", loaded.Profiles)
	}
	profile := loaded.Profiles[0]
	if profile.ID != DefaultProfileID || profile.Name != DefaultProfileName {
		t.Fatalf("migrated profile = %+v", profile)
	}
	if profile.MaxPlayers != 10 || profile.LobbyProtocolID != 43 ||
		profile.RoomGameVersion != "1.21.130.0" || profile.ConnectionMode != ConnectionProxy {
		t.Fatalf("legacy values not normalised: %+v", profile)
	}
	if profile.LimboPacksDir == "" {
		t.Fatal("legacy pack directory was not preserved")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"auth_server", "auth_mode", "netease_engine_version"} {
		if strings.Contains(string(after), removed) {
			t.Fatalf("removed field %q survived rewrite", removed)
		}
	}
	if !strings.Contains(string(after), `"profiles"`) {
		t.Fatalf("rewritten config is not profiles-shaped: %s", after)
	}
}

func TestLoadMigratesLegacyProfileValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	raw, _ := json.Marshal(map[string]any{
		"upstream": "127.0.0.1:19132", "room_name": "test",
		"lobby_protocol_id": 42, "room_game_version": "1.21.120.0",
		"web_port": 18321, "retry_seconds": 10,
	})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	profile := loaded.Profiles[0]
	if profile.LobbyProtocolID != 43 || profile.RoomGameVersion != "1.21.130.0" {
		t.Fatalf("profile migration = %+v", profile)
	}
}

func TestLoadMigratesProfileValuesInNewShape(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	profile := DefaultProfile()
	profile.LobbyProtocolID = 42
	profile.RoomGameVersion = "1.21.120.0"
	raw, _ := json.Marshal(Config{Profiles: []Profile{profile}, WebPort: 18321})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Profiles[0].LobbyProtocolID != 43 || loaded.Profiles[0].RoomGameVersion != "1.21.130.0" {
		t.Fatalf("profile migration = %+v", loaded.Profiles[0])
	}
}

func TestConnectionModes(t *testing.T) {
	cfg := Defaults()
	if cfg.Profiles[0].ConnectionMode != ConnectionProxy {
		t.Fatalf("default mode = %q", cfg.Profiles[0].ConnectionMode)
	}
	cfg.Profiles[0].ConnectionMode = ConnectionTransfer
	if err := cfg.Validate(); err != nil {
		t.Fatalf("transfer mode rejected: %v", err)
	}
	cfg.Profiles[0].LimboUpstream = "bad"
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid limbo address accepted")
	}
	cfg.Profiles[0].LimboUpstream = "127.0.0.1:19133"
	cfg.Profiles[0].ConnectionMode = "unknown"
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown connection mode accepted")
	}
	cfg.Profiles[0].ConnectionMode = ""
	cfg.Normalize()
	if cfg.Profiles[0].ConnectionMode != ConnectionProxy {
		t.Fatalf("empty mode normalized to %q", cfg.Profiles[0].ConnectionMode)
	}
}

func TestValidateRejectsUnsafeValues(t *testing.T) {
	for name, change := range map[string]func(*Profile){
		"connection mode": func(p *Profile) { p.ConnectionMode = "unknown" },
		"upstream":        func(p *Profile) { p.Upstream = "localhost" },
		"room name":       func(p *Profile) { p.RoomName = "" },
		"game version":    func(p *Profile) { p.RoomGameVersion = "1.21" },
		"max players":     func(p *Profile) { p.MaxPlayers = 1 },
		"retry interval":  func(p *Profile) { p.RetrySeconds = 1 },
		"form title":      func(p *Profile) { p.LimboFormTitle = strings.Repeat("x", 65) },
		"form content":    func(p *Profile) { p.LimboFormContent = strings.Repeat("x", 2001) },
		"form button":     func(p *Profile) { p.LimboFormButton = strings.Repeat("x", 65) },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := Defaults()
			change(&cfg.Profiles[0])
			if err := cfg.Validate(); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
	cfg := Defaults()
	cfg.WebPort = 80
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid web port accepted")
	}
}

func TestReadyBroadcastSecondsDefaultsAndValidation(t *testing.T) {
	cfg := Defaults()
	if cfg.ReadyBroadcastSeconds != DefaultReadyBroadcastSeconds {
		t.Fatalf("default = %d, want %d", cfg.ReadyBroadcastSeconds, DefaultReadyBroadcastSeconds)
	}
	for _, seconds := range []int{1, 2, 10, 300} {
		cfg.ReadyBroadcastSeconds = seconds
		if err := cfg.Validate(); err != nil {
			t.Fatalf("ready_broadcast_seconds=%d rejected: %v", seconds, err)
		}
	}
	for _, seconds := range []int{0, -1, 301} {
		cfg.ReadyBroadcastSeconds = seconds
		if err := cfg.Validate(); err == nil {
			t.Fatalf("ready_broadcast_seconds=%d accepted", seconds)
		}
	}

	cfg.ReadyBroadcastSeconds = 0
	if !cfg.Normalize() || cfg.ReadyBroadcastSeconds != DefaultReadyBroadcastSeconds {
		t.Fatalf("zero was not normalised: %+v", cfg.ReadyBroadcastSeconds)
	}
	cfg.ReadyBroadcastSeconds = 999
	if !cfg.Normalize() || cfg.ReadyBroadcastSeconds != 300 {
		t.Fatalf("oversize was not clamped: %+v", cfg.ReadyBroadcastSeconds)
	}
}

func TestRoomRefreshMinutesDefaultsAndValidation(t *testing.T) {
	profile := DefaultProfile()
	if profile.RoomRefreshMinutes != 0 {
		t.Fatalf("default room refresh = %d, want 0", profile.RoomRefreshMinutes)
	}
	for _, minutes := range []int{0, 1, 30, 1440} {
		profile.RoomRefreshMinutes = minutes
		if err := profile.Validate(); err != nil {
			t.Fatalf("room_refresh_minutes=%d rejected: %v", minutes, err)
		}
	}
	for _, minutes := range []int{-1, 1441} {
		profile.RoomRefreshMinutes = minutes
		if err := profile.Validate(); err == nil {
			t.Fatalf("room_refresh_minutes=%d accepted", minutes)
		}
	}

	profile.RoomRefreshMinutes = -5
	profile.Normalize(0)
	if profile.RoomRefreshMinutes != 0 {
		t.Fatalf("negative refresh normalised to %d", profile.RoomRefreshMinutes)
	}
	profile.RoomRefreshMinutes = 2000
	profile.Normalize(0)
	if profile.RoomRefreshMinutes != 1440 {
		t.Fatalf("oversize refresh normalised to %d", profile.RoomRefreshMinutes)
	}
}

func TestValidateRejectsDuplicateProfiles(t *testing.T) {
	second := DefaultProfile()
	second.ID = "second"
	second.Name = "第二方案"
	second.Upstream = "127.0.0.1:19134"
	second.LimboUpstream = "127.0.0.1:19135"

	for name, change := range map[string]func(*Config){
		"id":   func(c *Config) { c.Profiles[1].ID = c.Profiles[0].ID },
		"name": func(c *Config) { c.Profiles[1].Name = c.Profiles[0].Name },
		"limbo port": func(c *Config) {
			c.Profiles[0].ConnectionMode = ConnectionTransfer
			c.Profiles[1].ConnectionMode = ConnectionTransfer
			c.Profiles[1].LimboUpstream = "127.0.0.1:19133"
		},
		"wildcard overlap": func(c *Config) {
			c.Profiles[0].ConnectionMode = ConnectionTransfer
			c.Profiles[1].ConnectionMode = ConnectionTransfer
			c.Profiles[0].LimboUpstream = "0.0.0.0:19133"
			c.Profiles[1].LimboUpstream = "127.0.0.1:19133"
		},
		"empty": func(c *Config) { c.Profiles = nil },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := Defaults()
			cfg.Profiles = append(cfg.Profiles, second)
			change(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}

func TestCloneAndPasswordRedaction(t *testing.T) {
	cfg := Defaults()
	cfg.Profiles[0].RoomPassword = "secret"
	clone := cfg.Clone()
	clone.Profiles[0].RoomName = "changed"
	if cfg.Profiles[0].RoomName == "changed" {
		t.Fatal("Clone shares the profiles slice")
	}
	redacted := cfg.WithoutRoomPasswords()
	if redacted.Profiles[0].RoomPassword != "" {
		t.Fatal("room password was not redacted")
	}
	if cfg.Profiles[0].RoomPassword != "secret" {
		t.Fatal("redaction mutated the original")
	}
}

func TestDecodeNewShapeMarksNotLegacy(t *testing.T) {
	raw, _ := json.Marshal(Defaults())
	cfg, legacy, err := Decode(raw)
	if err != nil || legacy {
		t.Fatalf("Decode = %+v legacy=%v err=%v", cfg, legacy, err)
	}
	if len(cfg.Profiles) != 1 {
		t.Fatalf("profiles = %+v", cfg.Profiles)
	}
}

func TestRoomTagsAcceptLegacyBase64AndMarshalAsArray(t *testing.T) {
	var profile Profile
	if err := json.Unmarshal([]byte(`{"room_tags":"AAI="}`), &profile); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]uint8(profile.RoomTags), []uint8{0, 2}) {
		t.Fatalf("legacy tags = %v", profile.RoomTags)
	}
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"room_tags":[0,2]`) {
		t.Fatalf("marshaled tags = %s", raw)
	}

	var arrayProfile Profile
	if err := json.Unmarshal([]byte(`{"room_tags":[1,3]}`), &arrayProfile); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual([]uint8(arrayProfile.RoomTags), []uint8{1, 3}) {
		t.Fatalf("array tags = %v", arrayProfile.RoomTags)
	}
}

func TestPlayerAuthGameTypeAndReadyInterval(t *testing.T) {
	profile := DefaultProfile()
	if got := profile.EffectivePlayerAuth(); got != 1 {
		t.Fatalf("default player auth = %d, want 1", got)
	}
	var legacy Profile
	if err := json.Unmarshal([]byte(`{"id":"legacy","name":"旧方案","connection_mode":"proxy","upstream":"127.0.0.1:19132","limbo_upstream":"127.0.0.1:19133","lobby_protocol_id":43,"room_name":"x","room_game_version":"1.21.130.0","max_players":10,"retry_seconds":10}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if got := legacy.EffectivePlayerAuth(); got != 1 {
		t.Fatalf("legacy player auth = %d, want 1", got)
	}
	visitor := uint32(0)
	legacy.PlayerAuth = &visitor
	if got := legacy.EffectivePlayerAuth(); got != 0 {
		t.Fatalf("explicit visitor auth = %d, want 0", got)
	}

	invalidAuth := Profile{ID: "p", Name: "P", ConnectionMode: ConnectionProxy, Upstream: "127.0.0.1:19132", LimboUpstream: "127.0.0.1:19133", LobbyProtocolID: 43, RoomName: "x", RoomGameVersion: "1.21.130.0", MaxPlayers: 10, RetrySeconds: 10, PlayerAuth: uint32Pointer(3)}
	if err := invalidAuth.Validate(); err == nil {
		t.Fatal("player_auth 3 accepted")
	}
	invalidGame := invalidAuth
	invalidGame.PlayerAuth = nil
	invalidGame.GameType = 3
	if err := invalidGame.Validate(); err == nil {
		t.Fatal("game_type 3 accepted")
	}
	invalidReady := invalidAuth
	invalidReady.PlayerAuth = nil
	invalidReady.ReadyBroadcastSeconds = 301
	if err := invalidReady.Validate(); err == nil {
		t.Fatal("ready interval 301 accepted")
	}

	normalized := Profile{
		PlayerAuth:            uint32Pointer(9),
		GameType:              9,
		ReadyBroadcastSeconds: 999,
		RoomTags:              RoomTags{1, 2, 3},
	}
	normalized.Normalize(0)
	if normalized.PlayerAuth == nil || *normalized.PlayerAuth != 2 {
		t.Fatalf("normalized player auth = %v", normalized.PlayerAuth)
	}
	if normalized.GameType != 0 {
		t.Fatalf("normalized game type = %d", normalized.GameType)
	}
	if normalized.ReadyBroadcastSeconds != 300 {
		t.Fatalf("normalized ready interval = %d", normalized.ReadyBroadcastSeconds)
	}
	if len(normalized.RoomTags) != 2 {
		t.Fatalf("normalized tags = %v", normalized.RoomTags)
	}
}

func TestPrivacyDefaultsAndMapping(t *testing.T) {
	profile := DefaultProfile()
	if got := profile.EffectivePrivacy(); got != PrivacyEveryone {
		t.Fatalf("default privacy = %d", got)
	}
	if !profile.EffectiveAllowPC() {
		t.Fatal("PC should be allowed by default")
	}
	profile.FriendsOnly = true
	if got := profile.EffectivePrivacy(); got != PrivacyFriends {
		t.Fatalf("legacy friends privacy = %d", got)
	}
	invited := PrivacyInvited
	profile.Privacy = &invited
	profile.FriendsOnly = false
	if got := profile.EffectivePrivacy(); got != PrivacyInvited {
		t.Fatalf("explicit invited privacy = %d", got)
	}
	if err := profile.Validate(); err != nil && strings.Contains(err.Error(), "公开性") {
		t.Fatalf("valid privacy rejected: %v", err)
	}
	invalid := uint8(3)
	profile.Privacy = &invalid
	if err := profile.Validate(); err == nil {
		t.Fatal("privacy 3 accepted")
	}
	profile.Normalize(0)
	if profile.Privacy == nil || *profile.Privacy != PrivacyInvited || !profile.FriendsOnly {
		t.Fatalf("normalized privacy = %v friends=%v", profile.Privacy, profile.FriendsOnly)
	}
	profile.DisallowPC = true
	if profile.EffectiveAllowPC() {
		t.Fatal("DisallowPC did not block PC")
	}
}

func TestLobbyPlatformValidationAndNormalize(t *testing.T) {
	profile := DefaultProfile()
	if profile.LobbyPlatform != 0 {
		t.Fatalf("default lobby platform = %d", profile.LobbyPlatform)
	}
	profile.LobbyPlatform = 2
	if err := profile.Validate(); err != nil {
		t.Fatalf("platform 2 rejected: %v", err)
	}
	profile.LobbyPlatform = 3
	if err := profile.Validate(); err == nil {
		t.Fatal("platform 3 accepted")
	}
	profile.Normalize(0)
	if profile.LobbyPlatform != 0 {
		t.Fatalf("normalized lobby platform = %d", profile.LobbyPlatform)
	}
}

func TestItemIDsKeep64BitPrecisionInJSON(t *testing.T) {
	raw := []byte(`{"profiles":[{"id":"default","name":"d","connection_mode":"proxy","upstream":"127.0.0.1:19132","limbo_upstream":"127.0.0.1:19133","lobby_protocol_id":43,"room_name":"x","room_game_version":"1.21.130.0","room_password":"","min_level":0,"max_players":10,"friends_only":false,"auto_accept_friends":true,"allow_pvp":true,"retry_seconds":10,"item_ids":["4692104640081306708",4652730413455927007]}]}`)
	cfg, _, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := ItemIDs{4692104640081306708, 4652730413455927007}
	if got := cfg.Profiles[0].ItemIDs; !reflect.DeepEqual(got, want) {
		t.Fatalf("item ids = %v, want %v", got, want)
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"4692104640081306708"`) {
		t.Fatalf("item ids must marshal as strings: %s", out)
	}

	cfg.Profiles[0].ItemIDs = ItemIDs{1, 1, 0, 2, 3, 4, 5, 6, 7, 8, 9}
	cfg.Normalize()
	got := cfg.Profiles[0].ItemIDs
	if len(got) != 8 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("normalized item ids = %v", got)
	}
}

func TestAutoTransferDefaultsTrue(t *testing.T) {
	profile := DefaultProfile()
	if !profile.EffectiveAutoTransfer() {
		t.Fatal("default profile should auto transfer")
	}
	off := false
	profile.AutoTransfer = &off
	if profile.EffectiveAutoTransfer() {
		t.Fatal("explicit false should show the form")
	}

	raw := []byte(`{"profiles":[{"id":"default","name":"d","connection_mode":"transfer","upstream":"127.0.0.1:19132","limbo_upstream":"127.0.0.1:19133","lobby_protocol_id":43,"room_name":"x","room_game_version":"1.21.130.0","room_password":"","min_level":0,"max_players":10,"friends_only":false,"auto_accept_friends":true,"allow_pvp":true,"retry_seconds":10}]}`)
	cfg, _, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Profiles[0].EffectiveAutoTransfer() {
		t.Fatal("missing auto_transfer should default to auto")
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"auto_transfer"`) {
		t.Fatalf("default auto_transfer should stay omitted: %s", out)
	}

	cfg.Profiles[0].AutoTransfer = &off
	out, err = json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"auto_transfer":false`) {
		t.Fatalf("explicit false must be preserved: %s", out)
	}
	loaded, _, err := Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Profiles[0].EffectiveAutoTransfer() {
		t.Fatal("explicit false lost after reload")
	}
}
