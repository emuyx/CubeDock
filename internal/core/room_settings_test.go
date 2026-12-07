package core

import (
	"context"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/room"
)

type recordingSettingsHost struct {
	*fakeRoomHost
	changes   []room.RoomSettings
	privacies []uint8
	tags      [][]uint8
	order     []string
}

func (h *recordingSettingsHost) ChangePrivacy(_ context.Context, privacy uint8) error {
	h.privacies = append(h.privacies, privacy)
	h.order = append(h.order, "privacy")
	return nil
}

func (h *recordingSettingsHost) ChangeRoomInfo(_ context.Context, settings room.RoomSettings) error {
	h.changes = append(h.changes, settings)
	h.order = append(h.order, "info")
	return nil
}

func (h *recordingSettingsHost) SetTags(_ context.Context, tags []uint8) error {
	h.tags = append(h.tags, append([]uint8(nil), tags...))
	h.order = append(h.order, "tags")
	return nil
}

func TestUpdateRoomSettingsAppliesTemporarily(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	runtime := &roomRuntime{index: 0, profile: profile}
	manager.rooms.runtimes[0] = runtime
	manager.rooms.hosts[0] = host

	beforeRevision := manager.ConfigRevision()
	beforeProfile := manager.config.Config().Profiles[0]
	admin := uint32(2)
	revision, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName:     "新的房间",
		RoomPassword: "123456",
		RoomTags:     []uint8{1, 2},
		MinLevel:     15,
		MaxPlayers:   8,
		FriendsOnly:  true,
		PlayerAuth:   &admin,
		// Kept for API compatibility but ignored: CHANGE_ROOMINFO has no PvP.
		AllowPvP: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if revision != beforeRevision {
		t.Fatalf("revision = %d, want unchanged %d", revision, beforeRevision)
	}
	if len(host.changes) != 1 || len(host.tags) != 1 {
		t.Fatalf("host calls = %d/%d", len(host.changes), len(host.tags))
	}
	change := host.changes[0]
	if change.Privacy != 1 || change.MaxCount != 8 || !change.ChangePassword ||
		change.NewPassword != "123456" || change.Slogan != "新的房间" ||
		change.MinLevel != 15 || change.PlayerAuth != 2 {
		t.Fatalf("change = %+v", change)
	}
	if len(host.tags[0]) != 2 || host.tags[0][0] != 1 || host.tags[0][1] != 2 {
		t.Fatalf("tags = %v", host.tags[0])
	}
	if len(host.order) != 2 || host.order[0] != "tags" || host.order[1] != "info" {
		t.Fatalf("call order = %v, want tags before info", host.order)
	}
	// The configured profile must not change.
	if stored := manager.config.Config().Profiles[0]; stored.RoomName != beforeProfile.RoomName ||
		stored.RoomPassword != beforeProfile.RoomPassword ||
		stored.MinLevel != beforeProfile.MinLevel || stored.MaxPlayers != beforeProfile.MaxPlayers ||
		stored.FriendsOnly != beforeProfile.FriendsOnly ||
		len(stored.RoomTags) != len(beforeProfile.RoomTags) {
		t.Fatalf("config profile changed: %+v", stored)
	}
	// The room runtime and status carry the temporary override.
	if runtime.profile.RoomName != "新的房间" || runtime.profile.MaxPlayers != 8 ||
		!runtime.profile.FriendsOnly || runtime.profile.EffectivePlayerAuth() != 2 {
		t.Fatalf("runtime profile = %+v", runtime.profile)
	}
	if runtime.profile.AllowPvP != beforeProfile.AllowPvP {
		t.Fatalf("PvP changed online: %+v, want %v", runtime.profile.AllowPvP, beforeProfile.AllowPvP)
	}
	snapshot := manager.Snapshot()
	if len(snapshot.Rooms) != 1 || snapshot.Rooms[0].Settings == nil {
		t.Fatalf("room settings = %+v", snapshot.Rooms)
	}
	settings := snapshot.Rooms[0].Settings
	if settings.RoomName != "新的房间" || settings.MaxPlayers != 8 || len(settings.RoomTags) != 2 ||
		settings.PlayerAuth == nil || *settings.PlayerAuth != 2 {
		t.Fatalf("snapshot settings = %+v", settings)
	}
}

func TestUpdateRoomSettingsKeepsCurrentPlayerAuthWhenOmitted(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	visitor := uint32(0)
	profile := manager.config.Config().Profiles[0]
	profile.PlayerAuth = &visitor
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host

	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8,
	}); err != nil {
		t.Fatal(err)
	}
	if len(host.changes) != 1 || host.changes[0].PlayerAuth != 0 {
		t.Fatalf("player auth = %+v", host.changes)
	}
}

func TestUpdateRoomSettingsValidates(t *testing.T) {
	cases := []struct {
		name     string
		settings RoomSettings
	}{
		{name: "too few players", settings: RoomSettings{MaxPlayers: 1}},
		{name: "too many players", settings: RoomSettings{MaxPlayers: 11}},
		{name: "short password", settings: RoomSettings{MaxPlayers: 8, RoomPassword: "12345"}},
		{name: "non-numeric password", settings: RoomSettings{MaxPlayers: 8, RoomPassword: "abcdef"}},
		{name: "too many tags", settings: RoomSettings{MaxPlayers: 8, RoomTags: []uint8{1, 2, 3}}},
	}
	invalidAuth := uint32(3)
	cases = append(cases, struct {
		name     string
		settings RoomSettings
	}{name: "invalid player auth", settings: RoomSettings{MaxPlayers: 8, PlayerAuth: &invalidAuth}})

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			manager := newTestManager(t)
			if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
				t.Fatal(err)
			}
			host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
			manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: manager.config.Config().Profiles[0]}
			manager.rooms.hosts[0] = host
			if _, err := manager.UpdateRoomSettings(context.Background(), 0, test.settings); err == nil {
				t.Fatal("invalid settings accepted")
			}
			if len(host.changes) != 0 {
				t.Fatalf("host was called: %+v", host.changes)
			}
		})
	}
}

func TestSetAccountKeepOnline(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	if !manager.Accounts()[0].KeepOnline {
		t.Fatal("default keep-online should be enabled")
	}
	if err := manager.SetAccountKeepOnline(0, false); err != nil {
		t.Fatal(err)
	}
	if manager.Accounts()[0].KeepOnline || manager.AccountKeepOnline(0) {
		t.Fatal("keep-online was not disabled")
	}
	if err := manager.SetAccountKeepOnline(0, true); err != nil {
		t.Fatal(err)
	}
	if !manager.Accounts()[0].KeepOnline || !manager.AccountKeepOnline(0) {
		t.Fatal("keep-online was not re-enabled")
	}
	if err := manager.SetAccountKeepOnline(9, true); err == nil {
		t.Fatal("invalid account accepted")
	}
}

func TestUpdateRoomSettingsRequiresRunningRoom(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", MaxPlayers: 8,
	}); err == nil {
		t.Fatal("settings accepted for a stopped room")
	}
}

func TestUpdateRoomSettingsSkipsUnchangedTags(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	profile.RoomTags = nil
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host

	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8, RoomTags: nil,
	}); err != nil {
		t.Fatal(err)
	}
	if len(host.tags) != 0 || len(host.changes) != 1 {
		t.Fatalf("tags/info calls = %d/%d", len(host.tags), len(host.changes))
	}
}

func TestUpdateRoomSettingsRejectsClearingTags(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	profile.RoomTags = []uint8{1}
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host

	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8, RoomTags: nil,
	}); err == nil {
		t.Fatal("clearing tags accepted")
	}
	if len(host.tags) != 0 || len(host.changes) != 0 {
		t.Fatalf("host was called: %d/%d", len(host.tags), len(host.changes))
	}
}

func TestUpdateRoomSettingsPrivacyInvited(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	runtime := &roomRuntime{index: 0, profile: profile}
	manager.rooms.runtimes[0] = runtime
	manager.rooms.hosts[0] = host
	invited := uint8(2)

	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8, Privacy: &invited,
	}); err != nil {
		t.Fatal(err)
	}
	if len(host.changes) != 1 || host.changes[0].Privacy != 2 {
		t.Fatalf("change = %+v", host.changes)
	}
	if runtime.profile.EffectivePrivacy() != 2 || !runtime.profile.FriendsOnly {
		t.Fatalf("runtime profile = %+v", runtime.profile)
	}
}

func TestUpdateRoomSettingsLegacyFriendsFlagPreservesInvited(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	invited := uint8(2)
	profile := manager.config.Config().Profiles[0]
	profile.Privacy = &invited
	profile.FriendsOnly = true
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host

	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8, FriendsOnly: true,
	}); err != nil {
		t.Fatal(err)
	}
	if len(host.changes) != 1 || host.changes[0].Privacy != 2 {
		t.Fatalf("change = %+v", host.changes)
	}
}

func TestUpdateRoomSettingsRejectsInvalidPrivacy(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: manager.config.Config().Profiles[0]}
	manager.rooms.hosts[0] = host
	invalid := uint8(3)
	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8, Privacy: &invalid,
	}); err == nil {
		t.Fatal("invalid privacy accepted")
	}
	if len(host.changes) != 0 {
		t.Fatalf("host was called: %+v", host.changes)
	}
}

func TestUpdateRoomSettingsChangesPlatformBit(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	profile.DisallowPC = false
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	runtime := &roomRuntime{index: 0, profile: profile}
	manager.rooms.runtimes[0] = runtime
	manager.rooms.hosts[0] = host
	invited := uint8(2)
	disallowPC := true

	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8,
		Privacy: &invited, DisallowPC: &disallowPC,
	}); err != nil {
		t.Fatal(err)
	}
	if len(host.privacies) != 1 || host.privacies[0] != invited|config.PlatformOnlyPE {
		t.Fatalf("privacy calls = %v, want [%d]", host.privacies, invited|config.PlatformOnlyPE)
	}
	if !runtime.profile.DisallowPC {
		t.Fatal("runtime profile did not keep DisallowPC")
	}
	snapshot := manager.Snapshot()
	if snapshot.Rooms[0].Settings == nil || snapshot.Rooms[0].Settings.DisallowPC == nil ||
		!*snapshot.Rooms[0].Settings.DisallowPC {
		t.Fatalf("snapshot settings = %+v", snapshot.Rooms[0].Settings)
	}
}

func TestUpdateRoomSettingsClearsPlatformBit(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	profile.DisallowPC = true
	host := &recordingSettingsHost{fakeRoomHost: newFakeRoomHost(1234)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host
	allowPC := false

	if _, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName: "x", RoomPassword: "123456", MaxPlayers: 8, DisallowPC: &allowPC,
	}); err != nil {
		t.Fatal(err)
	}
	if len(host.privacies) != 1 || host.privacies[0] != config.PrivacyEveryone {
		t.Fatalf("privacy calls = %v, want [0]", host.privacies)
	}
}
