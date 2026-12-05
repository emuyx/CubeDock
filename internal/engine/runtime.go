package engine

import (
	"context"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/core"
	"github.com/emuyx/cubedock/internal/friends"
	"github.com/emuyx/cubedock/internal/platform"
)

// The methods below are the Engine's adapter-facing surface. The HTTP console
// and a future Android host use these instead of reaching into core.Manager.

// Start starts all configured rooms.
func (e *Engine) Start() error { return e.manager.Start() }

// Stop stops all rooms.
func (e *Engine) Stop() { e.manager.Stop() }

// StartAccount starts one account's room.
func (e *Engine) StartAccount(index int) error { return e.manager.StartAccount(index) }

// StopAccount stops one account's room.
func (e *Engine) StopAccount(index int) error { return e.manager.StopAccount(index) }

// RestartAccount restarts one account's room.
func (e *Engine) RestartAccount(index int) error { return e.manager.RestartAccount(index) }

// Snapshot returns the current status.
func (e *Engine) Snapshot() core.Status { return e.manager.Snapshot() }

// Record appends a console event.
func (e *Engine) Record(source, message string) { e.manager.Record(source, message) }

// RequestExit asks the desktop entry point to shut down.
func (e *Engine) RequestExit() { e.manager.RequestExit() }

// Exit closes when shutdown was requested.
func (e *Engine) Exit() <-chan struct{} { return e.manager.Exit() }

// Accounts lists accounts.
func (e *Engine) Accounts() []core.AccountStatus { return e.manager.Accounts() }

// SecretStore returns the host-provided credential store.
func (e *Engine) SecretStore() platform.SecretStore { return e.manager.SecretStore() }

// Token returns one account's token.
func (e *Engine) Token(index int) (string, error) { return e.manager.Token(index) }

// AddAccount adds an account.
func (e *Engine) AddAccount(token string, meta core.AccountMeta) (int, error) {
	return e.manager.AddAccount(token, meta)
}

// ReplaceAccount replaces an account.
func (e *Engine) ReplaceAccount(index int, token string, meta core.AccountMeta) error {
	return e.manager.ReplaceAccount(index, token, meta)
}

// RemoveAccount removes an account.
func (e *Engine) RemoveAccount(index int) error { return e.manager.RemoveAccount(index) }

// UpdateAccountProfile updates cached profile data.
func (e *Engine) UpdateAccountProfile(index int, name, uid string, level int, avatarURL, profileErr string) error {
	return e.manager.UpdateAccountProfile(index, name, uid, level, avatarURL, profileErr)
}

// AssignAccountProfile assigns a profile to an account.
func (e *Engine) AssignAccountProfile(index int, profileID string) error {
	return e.manager.AssignAccountProfile(index, profileID)
}

// AccountPassword returns the locally saved password.
func (e *Engine) AccountPassword(index int) (string, bool, error) {
	return e.manager.AccountPassword(index)
}

// SaveAccountPassword saves a password locally.
func (e *Engine) SaveAccountPassword(index int, password string) error {
	return e.manager.SaveAccountPassword(index, password)
}

// Configure writes the configuration.
func (e *Engine) Configure(next config.Config) error { return e.manager.Configure(next) }

// ConfigureIfRevision writes only when the revision matches.
func (e *Engine) ConfigureIfRevision(next config.Config, revision uint64) error {
	return e.manager.ConfigureIfRevision(next, revision)
}

// ConfigureForRestore restores a configuration.
func (e *Engine) ConfigureForRestore(next config.Config) ([]string, error) {
	return e.manager.ConfigureForRestore(next)
}

// ConfigureForRestoreIfRevision restores only when the revision matches.
func (e *Engine) ConfigureForRestoreIfRevision(next config.Config, revision uint64) ([]string, error) {
	return e.manager.ConfigureForRestoreIfRevision(next, revision)
}

// SetDebug toggles debug events.
func (e *Engine) SetDebug(enabled bool) error { return e.manager.SetDebug(enabled) }

// Diagnose runs read-only diagnostics.
func (e *Engine) Diagnose(ctx context.Context, profileID string) []core.DiagnosticCheck {
	return e.manager.Diagnose(ctx, profileID)
}

// ResourcePacks lists a profile's resource packs.
func (e *Engine) ResourcePacks(profileID string) (core.ResourcePackList, error) {
	return e.manager.ResourcePacks(profileID)
}

// RefreshResourcePacks pulls resource packs.
func (e *Engine) RefreshResourcePacks(ctx context.Context, profileID string) (core.ResourcePackRefresh, error) {
	return e.manager.RefreshResourcePacks(ctx, profileID)
}

// ListPlayers lists proxy-mode players.
func (e *Engine) ListPlayers() []core.PlayerStatus { return e.manager.ListPlayers() }

// KickPlayer disconnects a proxy-mode player.
func (e *Engine) KickPlayer(target string) (core.PlayerStatus, error) {
	return e.manager.KickPlayer(target)
}

// RoomKickPlayer kicks a player through the room control channel.
func (e *Engine) RoomKickPlayer(target string) (core.PlayerStatus, error) {
	return e.manager.RoomKickPlayer(target)
}

// TransferPlayer requests a proxy-mode player transfer.
func (e *Engine) TransferPlayer(target, address string) (core.PlayerStatus, error) {
	return e.manager.TransferPlayer(target, address)
}

// RoomMembers lists TanLobby room members.
func (e *Engine) RoomMembers(index int) []core.RoomMemberStatus {
	return e.manager.RoomMembers(index)
}

// KickRoomMember kicks a TanLobby room member.
func (e *Engine) KickRoomMember(index int, playerID uint32) error {
	return e.manager.KickRoomMember(index, playerID)
}

// FriendRequests lists pending friend requests.
func (e *Engine) FriendRequests(ctx context.Context, index int) ([]friends.Request, error) {
	return e.manager.FriendRequests(ctx, index)
}

// AcceptFriendRequest accepts a friend request.
func (e *Engine) AcceptFriendRequest(ctx context.Context, index int, uid uint64) error {
	return e.manager.AcceptFriendRequest(ctx, index, uid)
}

// RunCommand executes a console command.
func (e *Engine) RunCommand(line string) (core.CommandResult, error) {
	return e.manager.RunCommand(line)
}
