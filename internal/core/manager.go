// Package core owns CubeDock's room lifecycle, account list and event log. It
// has no HTTP dependencies so the console is only one possible front end.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/fileutil"
	"github.com/emuyx/cubedock/internal/platform"
	"github.com/emuyx/cubedock/internal/session"
)

const (
	tokenFile   = "room-tokens.dat"
	accountFile = "accounts.json"
	statusFile  = "logs/status.json"
)

// Event is one console/log line. Room is 1-based and zero for system-wide
// events; Profile names the room's configuration profile when known. Level is
// one of "debug", "info", "warn" or "error".
type Event struct {
	Seq     uint64 `json:"seq,omitempty"`
	Time    string `json:"time"`
	Source  string `json:"source"`
	Level   string `json:"level"`
	Message string `json:"message"`
	Room    int    `json:"room,omitempty"`
	Profile string `json:"profile,omitempty"`
}

// RoomStatus describes one account's room. The slice is always aligned with
// the account list; inactive accounts carry Phase "stopped".
type RoomStatus struct {
	Phase           string `json:"phase"`
	RoomID          uint32 `json:"room_id"`
	Players         int    `json:"players"`
	RoomMembers     int    `json:"room_members,omitempty"`
	Account         string `json:"account"`
	ProfileID       string `json:"profile_id,omitempty"`
	ProfileName     string `json:"profile_name,omitempty"`
	ConnectionMode  string `json:"connection_mode,omitempty"`
	ProtocolID      uint8  `json:"protocol_id"`
	UpstreamOnline  bool   `json:"upstream_online"`
	UpstreamVersion string `json:"upstream_version,omitempty"`
	ConnectedAt     string `json:"connected_at"`
	RetryAt         string `json:"retry_at"`
	Attempts        int    `json:"attempts"`
	LastError       string `json:"last_error"`
	ErrorStage      string `json:"error_stage,omitempty"`
	ErrorHint       string `json:"error_hint,omitempty"`
	// Transfer-node diagnostics for this room instance.
	TransferNodeID     int    `json:"transfer_node_id,omitempty"`
	TransferNodeType   string `json:"transfer_node_type,omitempty"`
	TransferNodeStatus int    `json:"transfer_node_status,omitempty"`
	// ReadyBroadcastSeconds is the effective SAY_READY interval (profile
	// override or global default).
	ReadyBroadcastSeconds int `json:"ready_broadcast_seconds,omitempty"`
	// RoomRefreshSeconds / NextRoomRefreshAt describe the per-profile timed
	// room refresh. Both are zero/empty when the feature is disabled.
	RoomRefreshSeconds int    `json:"room_refresh_seconds,omitempty"`
	NextRoomRefreshAt  string `json:"next_room_refresh_at,omitempty"`
	// OwnerPing / PerfLv mirror the levels last reported to the transfer node
	// for the official lobby card. 0 means no report has been sent yet.
	OwnerPing uint8 `json:"owner_ping,omitempty"`
	PerfLv    uint8 `json:"perf_lv,omitempty"`
	// Settings holds temporary online edits for this room instance. They are
	// not written to config.json; a restart falls back to the profile.
	Settings *RoomSettings `json:"settings,omitempty"`
	// AutoFriendMembers is a one-shot per-room switch: while on, CubeDock
	// sends one friend request to each current/new room member, after a cloud
	// friend-list check. It is not persisted and resets when the room stops.
	AutoFriendMembers bool `json:"auto_friend_members,omitempty"`
}

// Status is the console snapshot. The top-level room fields mirror the
// highest-priority active room (lowest phaseRank, ties go to the lowest index);
// Players is the total across active rooms, and LastError/ErrorStage/ErrorHint
// describe the first room with an error.
type Status struct {
	Phase           string          `json:"phase"`
	Running         bool            `json:"running"`
	RoomID          uint32          `json:"room_id"`
	Players         int             `json:"players"`
	Account         string          `json:"account"`
	ProtocolID      uint8           `json:"protocol_id"`
	ConnectedAt     string          `json:"connected_at"`
	RetryAt         string          `json:"retry_at"`
	Attempts        int             `json:"attempts"`
	LastError       string          `json:"last_error"`
	ErrorStage      string          `json:"error_stage,omitempty"`
	ErrorHint       string          `json:"error_hint,omitempty"`
	UpstreamOnline  bool            `json:"upstream_online"`
	UpstreamVersion string          `json:"upstream_version"`
	TokenSet        bool            `json:"token_set"`
	TokenCount      int             `json:"token_count"`
	Rooms           []RoomStatus    `json:"rooms"`
	Accounts        []AccountStatus `json:"accounts"`
	Config          config.Config   `json:"config"`
	// ConfigRevision changes after every successful configuration write. Front
	// ends send it back when saving so two UIs cannot silently overwrite each
	// other's edits.
	ConfigRevision uint64  `json:"config_revision"`
	Events         []Event `json:"events"`
	// EventsSince is the latest event sequence number. It is only set on
	// /api/status responses requested with ?events_since=<seq>, where Events
	// then carries just the events newer than the cursor.
	EventsSince uint64 `json:"events_since,omitempty"`
}

// ErrConfigChanged is returned by the revision-checked configuration writers.
var ErrConfigChanged = errors.New("配置已在其他界面修改，请重新加载后再保存")

// Manager coordinates every room owned by this process.
type Manager struct {
	dir    string
	logger *log.Logger
	store  *accountStore
	deps   Dependencies

	// mu guards the manager's account/status state and, for now, the room
	// supervisor's maps. Supervisor domain locks are acquired before mu, never
	// after. mu is never held across host calls, network I/O, limbo start/stop
	// or waits; take a reference under mu, release it, then call the
	// host/network method. configStore is a leaf lock: mu may be held while
	// reading or committing it, and it never calls back into the Manager.
	mu            sync.Mutex
	config        *configStore
	tokens        []string
	accounts      []accountRecord
	status        Status
	events        *eventLog
	preparedPacks map[string]bool
	packCheckedAt map[string]time.Time

	rooms *roomSupervisor

	members *memberDirectory

	// history is the local player history directory (player-history.json, S2).
	history *playerDirectory

	// discovery caches the room discovery host and paces per-account discovery
	// requests (read-only; results are never stored or logged).
	discovery *roomDiscoveryState

	// socialMu guards the lazily-authenticated account social clients. They are
	// keyed by account index and token; a token change re-authenticates.
	// socialGen increments on dropSocialClient so an in-flight OpenSocial that
	// started before the drop does not cache a stale client afterwards.
	socialMu      sync.Mutex
	socialGen     uint64
	socialClients map[int]socialAccountClient

	// renewMu serializes automatic password logins across accounts so device
	// identity files and NetEase login limits are not hit concurrently.
	renewMu sync.Mutex

	// componentCenter caches read-only component-center results and paces
	// outgoing requests per account. componentClientFactory is a test seam.
	componentCenter        *componentCenterState
	componentClientFactory func(context.Context, int) (componentAPI, error)

	players playerRegistry

	ctx           context.Context
	cancel        context.CancelFunc
	keepAliveDone chan struct{}
	closeOnce     sync.Once

	exit     chan struct{}
	exitOnce sync.Once
}

// New loads account metadata and returns a stopped manager with desktop
// defaults.
func New(dir string, cfg config.Config, tokens []string, logger *log.Logger) (*Manager, error) {
	return NewWithDependencies(dir, cfg, tokens, logger, Dependencies{})
}

// NewWithDependencies loads account metadata using host-provided services.
func NewWithDependencies(dir string, cfg config.Config, tokens []string, logger *log.Logger, deps Dependencies) (*Manager, error) {
	deps = deps.withDefaults()
	store := newAccountStore(dir, deps.Secrets)
	accounts, err := store.LoadAccounts(len(tokens), cfg.DefaultProfileID())
	if err != nil {
		return nil, fmt.Errorf("读取账号列表失败: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		dir:             dir,
		logger:          logger,
		store:           store,
		deps:            deps,
		config:          newConfigStore(dir, cfg),
		tokens:          append([]string(nil), tokens...),
		accounts:        accounts,
		status:          Status{Phase: "stopped"},
		events:          newEventLog(logger, cfg.Debug),
		preparedPacks:   make(map[string]bool),
		packCheckedAt:   make(map[string]time.Time),
		members:         newMemberDirectory(),
		history:         loadPlayerDirectory(filepath.Join(dir, playerHistoryFile)),
		discovery:       newRoomDiscoveryState(),
		socialClients:   make(map[int]socialAccountClient),
		componentCenter: newComponentCenterState(),
		ctx:             ctx,
		cancel:          cancel,
		keepAliveDone:   make(chan struct{}),
		exit:            make(chan struct{}),
	}
	m.rooms = newRoomSupervisor(m)
	if m.deps.Packs == nil {
		m.deps.Packs = packPullerFunc(m.pullResourcePacks)
	}
	if m.deps.Renewer == nil {
		m.deps.Renewer = &passwordRenewer{dir: dir, secrets: deps.Secrets}
	}
	m.mu.Lock()
	m.syncRoomsLocked()
	m.mu.Unlock()
	m.persist()
	go func() {
		defer close(m.keepAliveDone)
		m.keepAliveLoop()
	}()
	// Verify the stored credentials of every idle account at startup. A real
	// health check (PE auth + profile read) finds sessions that are invalid
	// even when the recorded expiry time is still in the future; expired
	// accounts with a saved password are renewed automatically. Wait briefly
	// first so an auto-start room can register its runtime; accounts with a
	// room runtime are skipped here and handled by the room loop instead.
	go func() {
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-m.ctx.Done():
			return
		case <-timer.C:
		}
		m.checkIdleAccounts(m.ctx)
	}()
	return m, nil
}

func (m *Manager) claimSession(token string) (leaseHandle, error) {
	if m.deps.Locker == nil {
		return session.Claim(token)
	}
	return m.deps.Locker.Claim(token)
}

// ping checks the profile's upstream through the injected pinger.
func (m *Manager) ping(ctx context.Context, profile config.Profile) (string, error) {
	if m.deps.Pinger == nil {
		return pingUpstream(ctx, profile)
	}
	return m.deps.Pinger.PingUpstream(ctx, profile)
}

// pullPacks downloads a profile's packs through the injected puller.
func (m *Manager) pullPacks(ctx context.Context, profile config.Profile, name, uid string) (string, error) {
	if m.deps.Packs == nil {
		return m.pullResourcePacks(ctx, profile, name, uid)
	}
	return m.deps.Packs.PullPacks(ctx, profile, name, uid)
}

// Dir returns the data directory.
func (m *Manager) Dir() string { return m.dir }

// Config returns a defensive copy of the active configuration.
func (m *Manager) Config() config.Config { return m.config.Config() }

// LogPath returns the default desktop log path. Engine overrides it when the
// host supplies a separate log directory (for example Android's cache dir).
func (m *Manager) LogPath() string {
	return filepath.Join(m.dir, "logs", "cubedock.log")
}

// SecretStore returns the host-provided credential store.
func (m *Manager) SecretStore() platform.SecretStore { return m.store.Secrets() }

// Exit closes when the console requests process shutdown.
func (m *Manager) Exit() <-chan struct{} { return m.exit }

// RequestExit asks the main loop to shut down.
func (m *Manager) RequestExit() {
	m.exitOnce.Do(func() { close(m.exit) })
}

// Close stops background maintenance and waits briefly for the keep-alive loop
// to exit. Rooms are stopped separately with Stop or Engine.Shutdown.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.cancelBackground()
	// Tests and adapters rely on Close to release every room goroutine and
	// its final status write; otherwise TempDir cleanup can race with persist.
	if m.rooms != nil {
		m.rooms.Stop()
		m.rooms.Wait()
	}
	m.waitKeepAlive()
}

// CloseTimed is Close with a bounded wait for room runtimes. It returns the
// sorted indexes of rooms that were still running when the timeout expired so
// an exiting process can log them instead of blocking forever. A timeout <= 0
// only checks whether rooms already drained.
func (m *Manager) CloseTimed(timeout time.Duration) []int {
	if m == nil {
		return nil
	}
	m.cancelBackground()
	var stuck []int
	if m.rooms != nil {
		m.rooms.Stop()
		if !m.rooms.waitIdle(timeout) {
			stuck = m.rooms.runtimeIndexes()
		}
	}
	m.waitKeepAlive()
	return stuck
}

// RunningRoomIndexes lists the room indexes that still have a runtime
// (starting, running or stopping), sorted ascending.
func (m *Manager) RunningRoomIndexes() []int {
	if m == nil || m.rooms == nil {
		return nil
	}
	return m.rooms.runtimeIndexes()
}

func (m *Manager) cancelBackground() {
	m.closeOnce.Do(func() {
		if m.cancel != nil {
			m.cancel()
		}
	})
}

func (m *Manager) waitKeepAlive() {
	if m.keepAliveDone == nil {
		return
	}
	select {
	case <-m.keepAliveDone:
	case <-time.After(5 * time.Second):
	}
}

// phaseRank orders room phases; a joinable room outranks one still connecting.
var phaseRank = map[string]int{
	"online": 0, "creating": 1, "authenticating": 2, "checking_upstream": 3,
	"refreshing": 3, "starting": 3, "stopping": 4, "retrying": 5, "upstream_offline": 6,
	"stopped": 7,
}

// EventsSince returns the events recorded after seq plus the latest sequence
// number. The console polls with the last seq it has received so /api/status
// only carries new events instead of the whole ring.
func (m *Manager) EventsSince(seq uint64) ([]Event, uint64) {
	return m.events.Since(seq)
}

// Snapshot returns a copy of the current status.
func (m *Manager) Snapshot() Status {
	m.mu.Lock()
	m.syncRoomsLocked()
	s := m.status
	s.Config, s.ConfigRevision = m.config.Snapshot()
	s.TokenSet = len(m.tokens) > 0
	s.TokenCount = len(m.tokens)
	s.Events = m.events.Snapshot()
	s.Rooms = append([]RoomStatus{}, s.Rooms...)
	for index := range s.Rooms {
		if s.Rooms[index].Settings == nil {
			continue
		}
		settings := *s.Rooms[index].Settings
		settings.RoomTags = append([]uint8(nil), settings.RoomTags...)
		s.Rooms[index].Settings = &settings
	}
	s.Accounts = m.accountStatusesLocked()
	s.Running = m.rooms.anyRunningLocked()
	hosts := m.rooms.hostsCopyLocked()
	m.mu.Unlock()

	// Hosts have their own locks. Fill member counts after releasing m.mu so a
	// status snapshot never waits on room state while holding the manager lock.
	for index, host := range hosts {
		if index >= 0 && index < len(s.Rooms) {
			s.Rooms[index].RoomMembers = len(host.RoomMembers())
		}
	}

	s.Players = 0
	s.LastError = ""
	s.ErrorStage = ""
	s.ErrorHint = ""
	s.UpstreamOnline = false
	s.UpstreamVersion = ""
	primaryIndex := -1
	best := len(phaseRank) + 1
	for index := range s.Rooms {
		status := &s.Rooms[index]
		if status.Phase == "" || status.Phase == "stopped" {
			continue
		}
		s.Players += status.Players
		if status.UpstreamOnline {
			s.UpstreamOnline = true
		}
		if s.UpstreamVersion == "" && status.UpstreamVersion != "" {
			s.UpstreamVersion = status.UpstreamVersion
		}
		if s.LastError == "" && status.LastError != "" {
			s.LastError = roomLabel(index, len(s.Rooms)) + status.LastError
			s.ErrorStage = status.ErrorStage
			s.ErrorHint = status.ErrorHint
		}
		rank, ok := phaseRank[status.Phase]
		if !ok {
			rank = len(phaseRank)
		}
		// Strictly-less keeps the lowest index on ties, and the first active
		// room when none has a ranked phase.
		if primaryIndex < 0 || rank < best {
			primaryIndex = index
			best = rank
		}
	}
	if primaryIndex < 0 {
		s.Phase = "stopped"
		s.RoomID, s.Account, s.ProtocolID = 0, "", 0
		s.ConnectedAt, s.RetryAt, s.Attempts = "", "", 0
		return s
	}
	primary := s.Rooms[primaryIndex]
	s.Phase = primary.Phase
	s.RoomID, s.Account, s.ProtocolID = primary.RoomID, primary.Account, primary.ProtocolID
	s.ConnectedAt, s.RetryAt, s.Attempts = primary.ConnectedAt, primary.RetryAt, primary.Attempts
	return s
}

func roomLabel(index, count int) string {
	if count <= 1 {
		return ""
	}
	return fmt.Sprintf("[房间 %d] ", index+1)
}

// anyRunningLocked reports whether any room runtime exists, including one in
// preflight or shutdown. Callers must hold m.mu.
func (m *Manager) anyRunningLocked() bool {
	return m.rooms.anyRunningLocked()
}

// syncRoomsLocked keeps the room status slice aligned with the account list.
func (m *Manager) syncRoomsLocked() {
	cfg := m.config.Config()
	count := len(m.accounts)
	if len(m.status.Rooms) < count {
		for len(m.status.Rooms) < count {
			m.status.Rooms = append(m.status.Rooms, RoomStatus{Phase: "stopped"})
		}
	} else if len(m.status.Rooms) > count {
		m.status.Rooms = m.status.Rooms[:count]
	}
	for index := range m.status.Rooms {
		status := &m.status.Rooms[index]
		if status.Phase == "" {
			status.Phase = "stopped"
		}
		record := m.accounts[index]
		id := record.ProfileID
		if id == "" {
			id = cfg.DefaultProfileID()
		}
		status.ProfileID = id
		if profile, ok := cfg.Profile(id); ok {
			status.ProfileName = profile.Name
			status.ConnectionMode = profile.ConnectionMode
		} else {
			status.ProfileName = ""
			status.ConnectionMode = ""
		}
		status.RoomMembers = 0
		if status.Phase == "stopped" {
			status.Account = firstNonEmpty(record.Name, record.Label, record.Email)
		}
	}
}

func (m *Manager) emit(source, message string)  { m.record(EventLevelInfo, source, message, 0, "") }
func (m *Manager) warn(source, message string)  { m.record(EventLevelWarn, source, message, 0, "") }
func (m *Manager) error(source, message string) { m.record(EventLevelError, source, message, 0, "") }
func (m *Manager) trace(source, message string) { m.record(EventLevelDebug, source, message, 0, "") }

// Record writes an informational console event from outside the manager (for
// example an account-login adapter) using the same redaction and log file.
func (m *Manager) Record(source, message string) { m.emit(source, message) }

// RecordLevel writes a console event with an explicit level ("info", "warn" or
// "error") from outside the manager.
func (m *Manager) RecordLevel(source, level, message string) {
	m.record(level, source, message, 0, "")
}

func (m *Manager) record(level, source, message string, room int, profile string) {
	m.mu.Lock()
	tokens := append([]string(nil), m.tokens...)
	m.mu.Unlock()
	m.events.Record(source, level, message, room, profile, tokens)
}

func (m *Manager) updateStatus(change func(*Status)) {
	m.mu.Lock()
	change(&m.status)
	m.mu.Unlock()
	m.persist()
}

func (m *Manager) updateRoom(index int, change func(*RoomStatus)) {
	m.mu.Lock()
	m.syncRoomsLocked()
	if index >= 0 && index < len(m.status.Rooms) {
		change(&m.status.Rooms[index])
	}
	m.mu.Unlock()
	m.persist()
}

// persist writes a status snapshot without secrets. Failures are non-fatal.
func (m *Manager) persist() {
	status := m.Snapshot()
	status.Config = status.Config.WithoutRoomPasswords()
	for index := range status.Rooms {
		if status.Rooms[index].Settings == nil {
			continue
		}
		settings := *status.Rooms[index].Settings
		settings.RoomPassword = ""
		status.Rooms[index].Settings = &settings
	}
	status.Events = nil
	raw, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return
	}
	_ = fileutil.Replace(filepath.Join(m.dir, statusFile), raw, 0600)
}

// Configure saves settings. The web port is intentionally fixed until restart.
func (m *Manager) Configure(next config.Config) error {
	return m.configure(next, nil)
}

// ConfigureIfRevision writes the configuration only if the caller last saw the
// same revision. It prevents a TUI edit and a WebUI edit from overwriting each
// other based on stale snapshots.
func (m *Manager) ConfigureIfRevision(next config.Config, revision uint64) error {
	return m.configure(next, &revision)
}

func (m *Manager) configure(next config.Config, expected *uint64) error {
	next.Normalize()
	if err := next.Validate(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg, revision := m.config.Snapshot()
	if expected != nil && *expected != revision {
		return ErrConfigChanged
	}
	if globalConfigChanged(cfg, next) && m.anyRunningLocked() {
		return fmt.Errorf("请先停止所有房间，再修改全局设置")
	}
	changedProfiles := changedProfileIDs(cfg, next)
	runningProfiles := m.rooms.runningProfileIDsLocked()
	for id := range changedProfiles {
		if runningProfiles[id] {
			return fmt.Errorf("配置方案「%s」有房间正在运行，请先停止该房间再修改", profileDisplayName(next, id))
		}
	}
	if next.WebPort != cfg.WebPort {
		return fmt.Errorf("控制台端口需关闭程序后在 config.json 修改")
	}
	if err := m.profilesAssignedLocked(next); err != nil {
		return err
	}
	if err := m.config.Set(next, expected); err != nil {
		return err
	}
	m.events.SetDebug(next.Debug)
	// Only the profiles whose definition changed lose their pack precheck
	// cache; unrelated saves keep the probe comparison for other profiles.
	for id := range changedProfiles {
		delete(m.preparedPacks, id)
		delete(m.packCheckedAt, id)
	}
	m.syncRoomsLocked()
	return nil
}

// profileDisplayName returns a friendly name for config errors.
func profileDisplayName(cfg config.Config, id string) string {
	if profile, ok := cfg.Profile(id); ok && profile.Name != "" {
		return profile.Name
	}
	return id
}

// globalConfigChanged reports whether non-profile settings changed.
func globalConfigChanged(current, next config.Config) bool {
	current.Profiles = nil
	next.Profiles = nil
	return !reflect.DeepEqual(current, next)
}

// changedProfileIDs compares profiles by id; removed profiles count as changed.
func changedProfileIDs(current, next config.Config) map[string]bool {
	changed := make(map[string]bool)
	currentByID := make(map[string]config.Profile, len(current.Profiles))
	for _, profile := range current.Profiles {
		currentByID[profile.ID] = profile
	}
	nextByID := make(map[string]config.Profile, len(next.Profiles))
	for _, profile := range next.Profiles {
		nextByID[profile.ID] = profile
		if old, ok := currentByID[profile.ID]; !ok || !reflect.DeepEqual(old, profile) {
			changed[profile.ID] = true
		}
	}
	for id := range currentByID {
		if _, ok := nextByID[id]; !ok {
			changed[id] = true
		}
	}
	return changed
}

// ConfigureForRestore applies a restored config and reassigns accounts whose
// profile no longer exists to the restored default profile.
func (m *Manager) ConfigureForRestore(next config.Config) ([]string, error) {
	return m.configureForRestore(next, nil)
}

// ConfigureForRestoreIfRevision is the revision-checked restore path.
func (m *Manager) ConfigureForRestoreIfRevision(next config.Config, revision uint64) ([]string, error) {
	return m.configureForRestore(next, &revision)
}

func (m *Manager) configureForRestore(next config.Config, expected *uint64) ([]string, error) {
	var warnings []string
	next.Normalize()
	if err := next.Validate(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cfg, revision := m.config.Snapshot()
	if expected != nil && *expected != revision {
		return nil, ErrConfigChanged
	}
	if m.anyRunningLocked() {
		return nil, fmt.Errorf("请先停止所有房间，再恢复配置")
	}
	if next.WebPort != cfg.WebPort {
		return nil, fmt.Errorf("控制台端口需关闭程序后在 config.json 修改")
	}
	fallback := next.DefaultProfileID()
	nextAccounts := append([]accountRecord(nil), m.accounts...)
	for index := range nextAccounts {
		id := nextAccounts[index].ProfileID
		if id == "" {
			nextAccounts[index].ProfileID = fallback
			continue
		}
		if _, ok := next.Profile(id); !ok {
			nextAccounts[index].ProfileID = fallback
			warnings = append(warnings, fmt.Sprintf("房间 %d 的配置方案 %q 已不存在，已改用「%s」",
				index+1, id, next.Profiles[0].Name))
		}
	}
	if err := m.store.SaveAccounts(nextAccounts); err != nil {
		return nil, err
	}
	if err := m.config.Set(next, expected); err != nil {
		_ = m.store.SaveAccounts(m.accounts)
		return nil, err
	}
	m.accounts = nextAccounts
	for id := range changedProfileIDs(cfg, next) {
		delete(m.preparedPacks, id)
		delete(m.packCheckedAt, id)
	}
	m.syncRoomsLocked()
	return warnings, nil
}

// profilesAssignedLocked rejects configs that would leave an account pointing
// at a deleted profile. A blank profile ID falls back to the new default.
func (m *Manager) profilesAssignedLocked(next config.Config) error {
	fallback := next.DefaultProfileID()
	for index, record := range m.accounts {
		id := record.ProfileID
		if id == "" {
			id = fallback
		}
		if _, ok := next.Profile(id); ok {
			continue
		}
		return fmt.Errorf("配置方案 %q 仍被房间 %d 使用，请先为它选择其他方案", id, index+1)
	}
	return nil
}

// SetDebug toggles detailed logging and persists the choice.
func (m *Manager) SetDebug(enabled bool) error {
	m.mu.Lock()
	if err := m.config.Update(func(next *config.Config) {
		next.Debug = enabled
	}, nil); err != nil {
		m.mu.Unlock()
		return err
	}
	m.events.SetDebug(enabled)
	m.mu.Unlock()
	if enabled {
		m.emit("系统", "Debug 模式已开启")
		m.emit("系统", m.debugContext())
	} else {
		m.emit("系统", "Debug 模式已关闭")
	}
	return nil
}

// debugContext formats non-secret state that helps diagnose room issues. It is
// emitted when debug logging is turned on; tokens and room passwords are never
// included.
func (m *Manager) debugContext() string {
	cfg := m.Config()
	m.mu.Lock()
	tokenCount := len(m.tokens)
	running := m.rooms.anyRunningLocked()
	m.mu.Unlock()

	var b strings.Builder
	fmt.Fprintf(&b, "诊断上下文：数据目录=%s 配置版本=%d 账号=%d 方案=%d 运行中=%t 就绪广播=%ds 状态过滤=%t 保活=%t/%d分钟 在线保活=%t",
		m.dir, m.ConfigRevision(), tokenCount, len(cfg.Profiles), running,
		cfg.ReadyBroadcastSeconds, cfg.TransferStatusFilter, cfg.KeepAlive, cfg.KeepAliveMinutes,
		cfg.KeepOnlineEnabled())
	for _, profile := range cfg.WithoutRoomPasswords().Profiles {
		fmt.Fprintf(&b, " | 方案「%s」模式=%s 上游=%s", profile.Name, profile.ConnectionMode, profile.Upstream)
		if profile.ConnectionMode == config.ConnectionTransfer {
			fmt.Fprintf(&b, " Limbo=%s 包目录=%s 自动拉包=%t",
				profile.LimboUpstream, profile.LimboPacksDir, profile.LimboAutoPullPacks)
		}
		fmt.Fprintf(&b, " 协议=%d 房间版本=%s 房间名=%s 人数=%d 准入=%d 好友=%t PVP=%t 重试=%ds 标签=%v",
			profile.LobbyProtocolID, profile.RoomGameVersion, profile.RoomName, profile.MaxPlayers,
			profile.MinLevel, profile.FriendsOnly, profile.AllowPvP, profile.RetrySeconds, profile.RoomTags)
	}
	return b.String()
}
