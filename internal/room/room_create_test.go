package room

import (
	"testing"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
)

func TestCreateRoomRequestUsesProfileRoomFields(t *testing.T) {
	admin := uint32(2)
	profile := config.DefaultProfile()
	profile.MaxPlayers = 8
	profile.FriendsOnly = true
	profile.RoomName = "测试房间"
	profile.RoomPassword = "123456"
	profile.MinLevel = 12
	profile.AllowPvP = false
	profile.PlayerAuth = &admin
	profile.GameType = 1
	profile.RoomGameVersion = "1.21.130.0"

	request := createRoomRequest(profile, auth.RoomInfo{ProtocolID: 43})
	if request.Capacity != 8 || request.Privacy != 1 || request.Slogan != "测试房间" ||
		request.Password != "123456" || request.MinLevel != 12 || request.PvP {
		t.Fatalf("request = %+v", request)
	}
	if request.PlayerAuth != 2 {
		t.Fatalf("player auth = %d", request.PlayerAuth)
	}
	if request.Tips.GameType != 1 || request.Tips.ProtocolID != 43 || request.Tips.GameVersion != "1.21.130.0" {
		t.Fatalf("tips = %+v", request.Tips)
	}
}

func TestCreateRoomRequestDefaultsPlayerAuth(t *testing.T) {
	profile := config.DefaultProfile()
	profile.PlayerAuth = nil
	request := createRoomRequest(profile, auth.RoomInfo{ProtocolID: 43})
	if request.PlayerAuth != 1 {
		t.Fatalf("default player auth = %d, want 1", request.PlayerAuth)
	}
	if request.Tips.GameType != 0 {
		t.Fatalf("default game type = %d, want 0", request.Tips.GameType)
	}
}

func TestCreateRoomRequestPrivacyAndPlatform(t *testing.T) {
	invited := config.PrivacyInvited
	profile := config.DefaultProfile()
	profile.Privacy = &invited
	profile.DisallowPC = true
	request := createRoomRequest(profile, auth.RoomInfo{ProtocolID: 43})
	want := config.PrivacyInvited | config.PlatformOnlyPE
	if request.Privacy != want {
		t.Fatalf("privacy = %d, want %d", request.Privacy, want)
	}

	everyone := config.PrivacyEveryone
	profile.Privacy = &everyone
	profile.DisallowPC = false
	request = createRoomRequest(profile, auth.RoomInfo{ProtocolID: 43})
	if request.Privacy != config.PrivacyEveryone {
		t.Fatalf("privacy = %d, want everyone without platform bits", request.Privacy)
	}
}

func TestCreateRoomRequestLegacyFriendsOnly(t *testing.T) {
	profile := config.DefaultProfile()
	profile.Privacy = nil
	profile.FriendsOnly = true
	request := createRoomRequest(profile, auth.RoomInfo{ProtocolID: 43})
	if request.Privacy != config.PrivacyFriends {
		t.Fatalf("privacy = %d, want friends", request.Privacy)
	}
}
