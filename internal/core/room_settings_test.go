package core

import (
	"context"
	"testing"

	"github.com/emuyx/cubedock/internal/room"
)

type recordingSettingsHost struct {
	*fakeRoomHost
	changes []room.RoomSettings
	tags    [][]uint8
}

func (h *recordingSettingsHost) ChangeRoomInfo(_ context.Context, settings room.RoomSettings) error {
	h.changes = append(h.changes, settings)
	return nil
}

func (h *recordingSettingsHost) SetTags(_ context.Context, tags []uint8) error {
	h.tags = append(h.tags, append([]uint8(nil), tags...))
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
	revision, err := manager.UpdateRoomSettings(context.Background(), 0, RoomSettings{
		RoomName:     "新的房间",
		RoomPassword: "123456",
		RoomTags:     []uint8{1, 2},
		MinLevel:     15,
		MaxPlayers:   8,
		FriendsOnly:  true,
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
		change.MinLevel != 15 || change.PlayerAuth != 1 {
		t.Fatalf("change = %+v", change)
	}
	if len(host.tags[0]) != 2 || host.tags[0][0] != 1 || host.tags[0][1] != 2 {
		t.Fatalf("tags = %v", host.tags[0])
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
		!runtime.profile.FriendsOnly {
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
	if settings.RoomName != "新的房间" || settings.MaxPlayers != 8 || len(settings.RoomTags) != 2 {
		t.Fatalf("snapshot settings = %+v", settings)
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
