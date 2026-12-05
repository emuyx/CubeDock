package server

import (
	"context"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/friends"
	"github.com/emuyx/cubedock/internal/platform"
)

// Manager is the console's narrow view of the room runtime. Engine implements
// it; tests may use core.Manager directly.
type Manager interface {
	Snapshot() core.Status
	Record(source, message string)
	Accounts() []core.AccountStatus
	Dir() string
	SecretStore() platform.SecretStore
	Token(index int) (string, error)
	Start() error
	Stop()
	StartAccount(index int) error
	StopAccount(index int) error
	RestartAccount(index int) error
	RequestExit()

	AddAccount(token string, meta core.AccountMeta) (int, error)
	ReplaceAccount(index int, token string, meta core.AccountMeta) error
	RemoveAccount(index int) error
	UpdateAccountProfile(index int, name, uid string, level int, avatarURL, profileErr string) error
	AssignAccountProfile(index int, profileID string) error
	AccountPassword(index int) (string, bool, error)
	SaveAccountPassword(index int, password string) error

	Configure(next config.Config) error
	ConfigureIfRevision(next config.Config, revision uint64) error
	ConfigureForRestore(next config.Config) ([]string, error)
	ConfigureForRestoreIfRevision(next config.Config, revision uint64) ([]string, error)
	SetDebug(enabled bool) error

	Diagnose(ctx context.Context, profileID string) []core.DiagnosticCheck
	ResourcePacks(profileID string) (core.ResourcePackList, error)
	RefreshResourcePacks(ctx context.Context, profileID string) (core.ResourcePackRefresh, error)

	ListPlayers() []core.PlayerStatus
	KickPlayer(target string) (core.PlayerStatus, error)
	RoomKickPlayer(target string) (core.PlayerStatus, error)
	TransferPlayer(target, address string) (core.PlayerStatus, error)
	RoomMembers(index int) []core.RoomMemberStatus
	KickRoomMember(index int, playerID uint32) error

	FriendRequests(ctx context.Context, index int) ([]friends.Request, error)
	AcceptFriendRequest(ctx context.Context, index int, uid uint64) error
	RunCommand(line string) (core.CommandResult, error)
}
