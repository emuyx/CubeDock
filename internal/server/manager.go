package server

import (
	"context"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/friends"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/platform"
)

// StateAPI exposes status snapshots and console events.
type StateAPI interface {
	Snapshot() core.Status
	EventsSince(seq uint64) ([]core.Event, uint64)
	Record(source, message string)
	RecordLevel(source, level, message string)
}

// AccountAPI manages accounts and their locally saved credentials.
type AccountAPI interface {
	Accounts() []core.AccountStatus
	Token(index int) (string, error)
	AddAccount(token string, meta core.AccountMeta) (int, error)
	ReplaceAccount(index int, token string, meta core.AccountMeta) error
	RemoveAccount(index int) error
	UpdateAccountProfile(index int, name, uid string, level int, avatarURL, profileErr string) error
	UpdateAccountHealthForToken(index int, token, name, uid string, level int, avatarURL, profileErr string) error
	SetAccountProfileError(index int, token, message string) error
	SetAccountSessionError(index int, token, message string) error
	AssignAccountProfile(index int, profileID string) error
	SetAccountKeepOnline(index int, enabled bool) error
	AccountComponents(ctx context.Context, index int) ([]netease.Component, error)
	ComponentSearch(ctx context.Context, index int, query netease.ComponentQuery) (netease.ComponentSearchResult, error)
	ComponentDevelopers(ctx context.Context, index int, keyword string, offset, length int) (netease.ComponentDeveloperResult, error)
	DeveloperComponents(ctx context.Context, index int, developerID string, query netease.ComponentQuery) (netease.ComponentSearchResult, error)
	ComponentDetails(ctx context.Context, index int, itemIDs []string) ([]netease.Component, error)
	ClaimComponent(ctx context.Context, index int, itemID string) (netease.ComponentClaim, error)
	AccountPassword(index int) (string, bool, error)
	SaveAccountPassword(index int, password string) error
	AutoRenewAccount(ctx context.Context, index int, emit func(level, message string)) bool
}

// RoomAPI starts, stops and restarts rooms and runs console commands.
type RoomAPI interface {
	Start() error
	Stop()
	StartAccount(index int) error
	StopAccount(index int) error
	RestartAccount(index int) error
	SetAutoFriendMembers(index int, enabled bool) error
	UpdateRoomSettings(ctx context.Context, index int, settings core.RoomSettings) (uint64, error)
	RequestExit()
	RunCommand(line string) (core.CommandResult, error)
}

// PackAPI lists and refreshes resource packs.
type PackAPI interface {
	ResourcePacks(profileID string) (core.ResourcePackList, error)
	RefreshResourcePacks(ctx context.Context, profileID string) (core.ResourcePackRefresh, error)
	CheckResourcePacks(ctx context.Context, profileID string) (core.ResourcePackCheck, error)
}

// PlayerAPI manages proxy players, room members and friend requests.
type PlayerAPI interface {
	ListPlayers() []core.PlayerStatus
	KickPlayer(target string) (core.PlayerStatus, error)
	RoomKickPlayer(target string) (core.PlayerStatus, error)
	TransferPlayer(target, address string) (core.PlayerStatus, error)
	RoomMembers(index int) []core.RoomMemberStatus
	KickRoomMember(index int, playerID uint32) error
	FriendRequests(ctx context.Context, index int) ([]friends.Request, error)
	AcceptFriendRequest(ctx context.Context, index int, uid uint64) error
	PlayerDirectory(query string) []core.PlayerHistoryEntry
	ClearPlayerDirectory() error
}

// ConfigAPI reads and writes the configuration with revision checks.
type ConfigAPI interface {
	Configure(next config.Config) error
	ConfigureIfRevision(next config.Config, revision uint64) error
	ConfigureForRestore(next config.Config) ([]string, error)
	ConfigureForRestoreIfRevision(next config.Config, revision uint64) ([]string, error)
	SetDebug(enabled bool) error
}

// SocialAPI lists friends and invites them to a running room.
type SocialAPI interface {
	RoomFriends(ctx context.Context, index int) ([]netease.Friend, error)
	InviteFriends(ctx context.Context, index int, uids []uint64) (core.InviteResult, error)
	RemoveRoomWhitelist(ctx context.Context, index int, uids []uint64) error
	AddFriendFromRoom(ctx context.Context, index int, target string) (core.PlayerStatus, error)
	AddFriendToRoomMember(ctx context.Context, index int, roomPlayerID uint32) error

	SocialProfile(ctx context.Context, index int) (netease.SocialProfile, error)
	SocialFriends(ctx context.Context, index int) ([]netease.Friend, error)
	SocialSearchFriends(ctx context.Context, index int, text, roleID string) ([]netease.Friend, error)
	SocialAddFriend(ctx context.Context, index int, uid uint64, comment string) error
	SocialDeleteFriend(ctx context.Context, index int, uid uint64) error
	SocialMarkFriend(ctx context.Context, index int, uid uint64, mark string) error
	SocialFriendGroups(ctx context.Context, index int) ([]netease.FriendGroup, error)
	SocialAddFriendGroup(ctx context.Context, index int, name string) (uint64, error)
	SocialEditFriendGroup(ctx context.Context, index int, groupID uint64, name string, addUIDs, removeUIDs []uint64) error
	SocialDeleteFriendGroup(ctx context.Context, index int, groupID uint64) error
	SocialSetSignature(ctx context.Context, index int, signature string) error
	SocialSetAvatar(ctx context.Context, index int, headImage string) error
	SocialSetHeadFrame(ctx context.Context, index int, frameID string) error
	SocialSetDataVisible(ctx context.Context, index, dataType int, visible bool) error
}

// DiagnosticsAPI runs read-only diagnostics.
type DiagnosticsAPI interface {
	Diagnose(ctx context.Context, profileID string) []core.DiagnosticCheck
}

// DiscoverAPI runs read-only room discovery requests.
type DiscoverAPI interface {
	DiscoverRooms(ctx context.Context, index int, request core.RoomDiscoveryRequest) (core.RoomDiscoveryResult, error)
}

// SystemAPI exposes the data directory, active log path and the host
// credential store.
type SystemAPI interface {
	Dir() string
	LogPath() string
	SecretStore() platform.SecretStore
}

// Manager is the complete console backend. Engine implements it; the handler
// stores narrower interfaces so each domain only depends on what it uses.
type Manager interface {
	StateAPI
	AccountAPI
	RoomAPI
	PackAPI
	PlayerAPI
	ConfigAPI
	SocialAPI
	DiagnosticsAPI
	DiscoverAPI
	SystemAPI
}
