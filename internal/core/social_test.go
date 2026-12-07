package core

import (
	"context"
	"testing"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/room"
)

type fakeSocial struct {
	invited    []uint64
	roomID     uint32
	friendUID  uint64
	friendNote string
}

func (f *fakeSocial) Friends(context.Context) ([]netease.Friend, error) {
	return []netease.Friend{{UID: 7, Name: "Alice"}}, nil
}

func (f *fakeSocial) SendLobbyInvite(_ context.Context, uids []uint64, roomID uint32) error {
	f.invited = append([]uint64(nil), uids...)
	f.roomID = roomID
	return nil
}

func (f *fakeSocial) AddFriend(_ context.Context, uid uint64, comment string) error {
	f.friendUID = uid
	f.friendNote = comment
	return nil
}

func TestAddFriendFromRoom(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	host := &inviteHost{fakeRoomHost: newFakeRoomHost(1)}
	social := &fakeSocial{}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host
	manager.rooms.friendSessions[0] = friendCredentials{social: social}
	player := manager.players.register(0, 1, "account", func() {}, 7)

	status, err := manager.AddFriendFromRoom(context.Background(), 0, player.id)
	if err != nil {
		t.Fatal(err)
	}
	if social.friendUID != 0x80000007 || social.friendNote != "Alice" {
		t.Fatalf("friend request = %d %q", social.friendUID, social.friendNote)
	}
	if status.UID != "7" || status.Name != "" {
		t.Fatalf("status = %+v", status)
	}
}

func TestAddFriendToRoomMember(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	host := &inviteHost{fakeRoomHost: newFakeRoomHost(1)}
	host.members = []room.RoomMember{{PlayerID: 7, NetherNetID: "100"}}
	social := &fakeSocial{}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host
	manager.rooms.friendSessions[0] = friendCredentials{social: social}

	if err := manager.AddFriendToRoomMember(context.Background(), 0, 7); err != nil {
		t.Fatal(err)
	}
	if social.friendUID != 0x80000007 || social.friendNote != "Alice" {
		t.Fatalf("friend request = %d %q", social.friendUID, social.friendNote)
	}
	if err := manager.AddFriendToRoomMember(context.Background(), 0, 99); err == nil {
		t.Fatal("unknown room member accepted")
	}
}

type inviteHost struct {
	*fakeRoomHost
	extended []uint32
	shrunk   []uint32
}

func (h *inviteHost) ExtendWhitelist(_ context.Context, uids []uint32) error {
	h.extended = append([]uint32(nil), uids...)
	return nil
}

func (h *inviteHost) ShrinkWhitelist(_ context.Context, uids []uint32) error {
	h.shrunk = append([]uint32(nil), uids...)
	return nil
}

func TestInviteFriendsSendsNoticeAndWhitelists(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	invited := config.PrivacyInvited
	profile.Privacy = &invited
	profile.FriendsOnly = true
	social := &fakeSocial{}
	host := &inviteHost{fakeRoomHost: newFakeRoomHost(4321)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host
	manager.rooms.friendSessions[0] = friendCredentials{social: social}

	result, err := manager.InviteFriends(context.Background(), 0, []uint64{7, 7, 0x80000008})
	if err != nil {
		t.Fatal(err)
	}
	if result.Invited != 2 || result.Whitelisted != 2 {
		t.Fatalf("result = %+v", result)
	}
	if len(social.invited) != 2 || social.invited[0] != 7 || social.invited[1] != 8 || social.roomID != 4321 {
		t.Fatalf("invite = %+v room=%d", social.invited, social.roomID)
	}
	if len(host.extended) != 2 || host.extended[0] != 0x80000007 || host.extended[1] != 0x80000008 {
		t.Fatalf("whitelist = %+v", host.extended)
	}
}

func TestInviteFriendsPublicRoomSkipsWhitelist(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	profile.FriendsOnly = false
	social := &fakeSocial{}
	host := &inviteHost{fakeRoomHost: newFakeRoomHost(1)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host
	manager.rooms.friendSessions[0] = friendCredentials{social: social}
	result, err := manager.InviteFriends(context.Background(), 0, []uint64{7})
	if err != nil {
		t.Fatal(err)
	}
	if result.Whitelisted != 0 || len(host.extended) != 0 {
		t.Fatalf("unexpected whitelist: %+v %+v", result, host.extended)
	}
}

func TestRemoveRoomWhitelist(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	host := &inviteHost{fakeRoomHost: newFakeRoomHost(1)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: config.DefaultProfile()}
	manager.rooms.hosts[0] = host
	manager.rooms.friendSessions[0] = friendCredentials{social: &fakeSocial{}}
	if err := manager.RemoveRoomWhitelist(context.Background(), 0, []uint64{7}); err != nil {
		t.Fatal(err)
	}
	if len(host.shrunk) != 1 || host.shrunk[0] != 0x80000007 {
		t.Fatalf("shrunk = %+v", host.shrunk)
	}
}

type fakeSocialAdmin struct {
	fakeSocial
	online map[uint64]bool
	groups []netease.FriendGroup
}

func (f *fakeSocialAdmin) SocialProfile(context.Context) (netease.SocialProfile, error) {
	return netease.SocialProfile{Name: "Alice", UID: "7", Level: 12}, nil
}
func (f *fakeSocialAdmin) FriendsDetailed(ctx context.Context) ([]netease.Friend, error) {
	return f.Friends(ctx)
}
func (f *fakeSocialAdmin) OnlineStatus(context.Context, []uint64) (map[uint64]bool, error) {
	return f.online, nil
}
func (f *fakeSocialAdmin) DeleteFriend(context.Context, uint64) error       { return nil }
func (f *fakeSocialAdmin) MarkFriend(context.Context, uint64, string) error { return nil }
func (f *fakeSocialAdmin) SearchFriends(context.Context, string, string) ([]netease.Friend, error) {
	return nil, nil
}
func (f *fakeSocialAdmin) FriendGroups(context.Context) ([]netease.FriendGroup, error) {
	return f.groups, nil
}
func (f *fakeSocialAdmin) AddFriendGroup(context.Context, string) (uint64, error) { return 1, nil }
func (f *fakeSocialAdmin) EditFriendGroup(context.Context, uint64, string, []uint64, []uint64) error {
	return nil
}
func (f *fakeSocialAdmin) DeleteFriendGroup(context.Context, uint64) error { return nil }
func (f *fakeSocialAdmin) SetSignature(context.Context, string) error      { return nil }
func (f *fakeSocialAdmin) SetAvatar(context.Context, string) error         { return nil }
func (f *fakeSocialAdmin) SetHeadFrame(context.Context, string) error      { return nil }
func (f *fakeSocialAdmin) SetDataVisible(context.Context, int, bool) error { return nil }

func TestSocialFriendsMergesOnlineStatus(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com", Name: "Alice"}); err != nil {
		t.Fatal(err)
	}
	admin := &fakeSocialAdmin{
		online: map[uint64]bool{7: true},
		groups: []netease.FriendGroup{{ID: 1, Name: "好友"}},
	}
	manager.rooms.friendSessions[0] = friendCredentials{social: admin}
	friends, err := manager.SocialFriends(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(friends) != 1 || friends[0].UID != 7 || !friends[0].Online {
		t.Fatalf("friends = %+v", friends)
	}
	groups, err := manager.SocialFriendGroups(context.Background(), 0)
	if err != nil || len(groups) != 1 || groups[0].Name != "好友" {
		t.Fatalf("groups = %+v, %v", groups, err)
	}
	if err := manager.SocialDeleteFriend(context.Background(), 0, 7); err != nil {
		t.Fatal(err)
	}
}

func TestInviteFriendsFriendsRoomSkipsWhitelist(t *testing.T) {
	manager := newTestManager(t)
	if _, err := manager.AddAccount("token", AccountMeta{Email: "a@example.com"}); err != nil {
		t.Fatal(err)
	}
	profile := manager.config.Config().Profiles[0]
	friends := config.PrivacyFriends
	profile.Privacy = &friends
	profile.FriendsOnly = true
	social := &fakeSocial{}
	host := &inviteHost{fakeRoomHost: newFakeRoomHost(4321)}
	manager.rooms.runtimes[0] = &roomRuntime{index: 0, profile: profile}
	manager.rooms.hosts[0] = host
	manager.rooms.friendSessions[0] = friendCredentials{social: social}

	result, err := manager.InviteFriends(context.Background(), 0, []uint64{7})
	if err != nil {
		t.Fatal(err)
	}
	if result.Invited != 1 || result.Whitelisted != 0 || len(host.extended) != 0 {
		t.Fatalf("result = %+v extended=%+v", result, host.extended)
	}
}
