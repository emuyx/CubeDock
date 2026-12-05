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
// events; Profile names the room's configuration profile when known.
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
}

// Status is the console snapshot. The top-level room fields mirror the first
// active room for older clients; Players is the total across active rooms.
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
}

// ErrConfigChanged is returned by the revision-checked configuration writers.
var ErrConfigChanged = errors.New("配置已在其他界面修改，请重新加载后再保存")

// Manager coordinates every room owned by this process.
type Manager struct {
	dir    string
	logger *log.Logger
	store  *accountStore
	deps   Dependencies

	// Lock order: domain locks (lifecycleMu, limboMu, actions/prep per-key
	// mutexes) are acquired before m.mu, never after. m.mu is never held across
	// host calls, network I/O, limbo start/stop or waits; take a reference
	// under m.mu, release it, then call the host/network method.
	mu             sync.Mutex
	cfg            config.Config
	configRevision uint64
	tokens         []string
	accounts       []accountRecord
	status         Status
	runtimes       map[int]*roomRuntime
	hosts          map[int]roomHost
	events         *eventLog
	friendSessions map[int]friendCredentials
	limbos         map[string]*limboGroup
	idle           chan struct{}
	preparedPacks  map[string]bool

	members *memberDirectory

	players playerRegistry

	// lifecycleMu serializes lease claims and runtime registration only. It is
	// never held across pull/limbo/network waits.
	lifecycleMu sync.Mutex
	limboMu     sync.Mutex
	actionsMu   sync.Mutex
	actions     map[int]*sync.Mutex

	// prepMu serializes per-profile pack preparation.
	prepMu    sync.Mutex
	prepLocks map[string]*sync.Mutex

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
		dir:            dir,
		logger:         logger,
		store:          store,
		deps:           deps,
		cfg:            cfg.Clone(),
		tokens:         append([]string(nil), tokens...),
		accounts:       accounts,
		status:         Status{Phase: "stopped"},
		runtimes:       make(map[int]*roomRuntime),
		hosts:          make(map[int]roomHost),
		events:         newEventLog(logger, cfg.Debug),
		friendSessions: make(map[int]friendCredentials),
		limbos:         make(map[string]*limboGroup),
		preparedPacks:  make(map[string]bool),
		members:        newMemberDirectory(),
		actions:        make(map[int]*sync.Mutex),
		prepLocks:      make(map[string]*sync.Mutex),
		ctx:            ctx,
		cancel:         cancel,
		keepAliveDone:  make(chan struct{}),
		exit:           make(chan struct{}),
	}
	if m.deps.Packs == nil {
		m.deps.Packs = packPullerFunc(m.pullResourcePacks)
	}
	m.idle = make(chan struct{})
	close(m.idle)
	m.mu.Lock()
	m.syncRoomsLocked()
	m.mu.Unlock()
	m.persist()
	go func() {
		defer close(m.keepAliveDone)
		m.keepAliveLoop()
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
	m.closeOnce.Do(func() {
		if m.cancel != nil {
			m.cancel()
		}
	})
	if m.keepAliveDone != nil {
		select {
		case <-m.keepAliveDone:
		case <-time.After(5 * time.Second):
		}
	}
}

// phaseRank orders room phases; a joinable room outranks one still connecting.
var phaseRank = map[string]int{
	"online": 0, "creating": 1, "authenticating": 2, "checking_upstream": 3,
	"starting": 3, "stopping": 4, "retrying": 5, "upstream_offline": 6,
	"stopped": 7,
}

// Snapshot returns a copy of the current status.
func (m *Manager) Snapshot() Status {
	m.mu.Lock()
	m.syncRoomsLocked()
	s := m.status
	s.Config = m.cfg.Clone()
	s.ConfigRevision = m.configRevision
	s.TokenSet = len(m.tokens) > 0
	s.TokenCount = len(m.tokens)
	s.Events = m.events.Snapshot()
	s.Rooms = append([]RoomStatus{}, s.Rooms...)
	s.Accounts = m.accountStatusesLocked()
	s.Running = len(m.runtimes) > 0
	hosts := make(map[int]RoomHost, len(m.hosts))
	for index, host := range m.hosts {
		hosts[index] = host
	}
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
	s.UpstreamOnline = false
	s.UpstreamVersion = ""
	first := -1
	best := len(phaseRank)
	for index := range s.Rooms {
		status := &s.Rooms[index]
		if status.Phase == "" || status.Phase == "stopped" {
			continue
		}
		if first < 0 {
			first = index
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
		}
		if rank, ok := phaseRank[status.Phase]; ok && rank < best {
			best = rank
		}
	}
	if first < 0 {
		s.Phase = "stopped"
		s.RoomID, s.Account, s.ProtocolID = 0, "", 0
		s.ConnectedAt, s.RetryAt, s.Attempts = "", "", 0
		return s
	}
	primary := s.Rooms[first]
	s.RoomID, s.Account, s.ProtocolID = primary.RoomID, primary.Account, primary.ProtocolID
	s.ConnectedAt, s.RetryAt, s.Attempts = primary.ConnectedAt, primary.RetryAt, primary.Attempts
	for phase, rank := range phaseRank {
		if rank == best {
			s.Phase = phase
		}
	}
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
	return len(m.runtimes) > 0
}

// syncRoomsLocked keeps the room status slice aligned with the account list.
func (m *Manager) syncRoomsLocked() {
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
			id = m.cfg.DefaultProfileID()
		}
		status.ProfileID = id
		if profile, ok := m.cfg.Profile(id); ok {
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

func (m *Manager) emit(source, message string)  { m.record(source, message, false, 0, "") }
func (m *Manager) trace(source, message string) { m.record(source, message, true, 0, "") }

// Record writes a console event from outside the manager (for example an
// account-login adapter) using the same redaction and log file.
func (m *Manager) Record(source, message string) { m.emit(source, message) }

func (m *Manager) record(source, message string, debug bool, room int, profile string) {
	m.mu.Lock()
	tokens := append([]string(nil), m.tokens...)
	m.mu.Unlock()
	m.events.Record(source, message, debug, room, profile, tokens)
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
	if expected != nil && *expected != m.configRevision {
		return ErrConfigChanged
	}
	if m.anyRunningLocked() {
		return fmt.Errorf("请先停止所有房间，再修改配置")
	}
	if next.WebPort != m.cfg.WebPort {
		return fmt.Errorf("控制台端口需关闭程序后在 config.json 修改")
	}
	if err := m.profilesAssignedLocked(next); err != nil {
		return err
	}
	if err := config.Save(filepath.Join(m.dir, "config.json"), next); err != nil {
		return err
	}
	m.cfg = next.Clone()
	m.events.SetDebug(m.cfg.Debug)
	m.configRevision++
	m.preparedPacks = make(map[string]bool)
	m.syncRoomsLocked()
	return nil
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
	if expected != nil && *expected != m.configRevision {
		return nil, ErrConfigChanged
	}
	if m.anyRunningLocked() {
		return nil, fmt.Errorf("请先停止所有房间，再恢复配置")
	}
	if next.WebPort != m.cfg.WebPort {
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
	if err := config.Save(filepath.Join(m.dir, "config.json"), next); err != nil {
		_ = m.store.SaveAccounts(m.accounts)
		return nil, err
	}
	m.cfg = next.Clone()
	m.accounts = nextAccounts
	m.configRevision++
	m.preparedPacks = make(map[string]bool)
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
	next := m.cfg.Clone()
	next.Debug = enabled
	if err := config.Save(filepath.Join(m.dir, "config.json"), next); err != nil {
		m.mu.Unlock()
		return err
	}
	m.cfg = next
	m.events.SetDebug(enabled)
	m.configRevision++
	m.mu.Unlock()
	if enabled {
		m.emit("系统", "Debug 模式已开启")
	} else {
		m.emit("系统", "Debug 模式已关闭")
	}
	return nil
}
