package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Happy2018new/nemc-tan-lobby-solver/core/nethernet"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/bridge"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/friends"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/ppv2"
	"github.com/emuyx/cubedock/internal/redact"
	"github.com/emuyx/cubedock/internal/relay"
	"github.com/emuyx/cubedock/internal/room"
	"github.com/emuyx/cubedock/internal/stageerr"
)

// roomHost is the part of room.Host the manager supervises. Tests substitute a
// fake so many-room startup, retry and shutdown run without NetEase.
type roomHost interface {
	RoomID() uint32
	Accept() (net.Conn, error)
	Done() <-chan struct{}
	Err() error
	Close()
	PlayerIDFor(net.Conn) uint32
	KickPlayer(uint32) error
	RoomMembers() []room.RoomMember
}

type roomState uint8

const (
	roomStarting roomState = iota
	roomRunning
	roomStopping
)

// roomRuntime is one account's independently managed room.
type roomRuntime struct {
	index      int
	token      string
	authMethod netease.AuthMethod
	profile    config.Profile
	cancel     context.CancelFunc
	done       chan struct{}
	lease      leaseHandle
	limbo      *limboLease
	state      roomState
	finishOnce sync.Once

	// autoFriend is a per-runtime switch; autoFriendSent deduplicates requests
	// per room session. Both are guarded by Manager.mu.
	autoFriend     bool
	autoFriendSent map[uint32]bool
}

// roomSupervisor owns every per-account runtime, host, friend session and
// limbo helper. Manager.mu still guards this state so console snapshots and
// account mutations remain atomic with room registration; a later split can
// give the supervisor its own lock once the call sites are audited.
type roomSupervisor struct {
	manager *Manager

	runtimes       map[int]*roomRuntime
	hosts          map[int]roomHost
	friendSessions map[int]friendCredentials
	limbos         map[string]*limboGroup
	idle           chan struct{}

	// lifecycleMu serializes lease claims and runtime registration only. It is
	// never held across pull/limbo/network waits.
	lifecycleMu sync.Mutex
	limboMu     sync.Mutex
	limboGen    uint64
	actionsMu   sync.Mutex
	actions     map[int]*sync.Mutex

	// settingsLocks serialize online room settings updates per room. They
	// are separate from actions so a slow TanLobby settings round trip does
	// not block StartAccount/RestartAccount.
	settingsMu    sync.Mutex
	settingsLocks map[int]*sync.Mutex

	// prepMu serializes per-profile pack preparation.
	prepMu    sync.Mutex
	prepLocks map[string]*sync.Mutex

	// refreshOverride shortens the timed room refresh in tests; zero means
	// derive the interval from the profile.
	refreshOverride time.Duration
}

func newRoomSupervisor(manager *Manager) *roomSupervisor {
	s := &roomSupervisor{
		manager:        manager,
		runtimes:       make(map[int]*roomRuntime),
		hosts:          make(map[int]roomHost),
		friendSessions: make(map[int]friendCredentials),
		limbos:         make(map[string]*limboGroup),
		actions:        make(map[int]*sync.Mutex),
		settingsLocks:  make(map[int]*sync.Mutex),
		prepLocks:      make(map[string]*sync.Mutex),
	}
	s.idle = make(chan struct{})
	close(s.idle)
	return s
}

func (s *roomSupervisor) anyRunningLocked() bool {
	return len(s.runtimes) > 0
}

// runningProfileIDsLocked returns the profiles currently bound to a room
// runtime (starting, online or stopping).
func (s *roomSupervisor) runningProfileIDsLocked() map[string]bool {
	ids := make(map[string]bool, len(s.runtimes))
	for _, runtime := range s.runtimes {
		if runtime.profile.ID != "" {
			ids[runtime.profile.ID] = true
		}
	}
	return ids
}

func (s *roomSupervisor) hostsCopyLocked() map[int]RoomHost {
	hosts := make(map[int]RoomHost, len(s.hosts))
	for index, host := range s.hosts {
		hosts[index] = host
	}
	return hosts
}

func (s *roomSupervisor) actionLock(index int) *sync.Mutex {
	s.actionsMu.Lock()
	defer s.actionsMu.Unlock()
	lock := s.actions[index]
	if lock == nil {
		lock = &sync.Mutex{}
		s.actions[index] = lock
	}
	return lock
}

// settingsLock serializes online room settings updates for one room without
// blocking account start/restart actions.
func (s *roomSupervisor) settingsLock(index int) *sync.Mutex {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	lock := s.settingsLocks[index]
	if lock == nil {
		lock = &sync.Mutex{}
		s.settingsLocks[index] = lock
	}
	return lock
}

func (s *roomSupervisor) prepLock(profileID string) *sync.Mutex {
	s.prepMu.Lock()
	defer s.prepMu.Unlock()
	lock := s.prepLocks[profileID]
	if lock == nil {
		lock = &sync.Mutex{}
		s.prepLocks[profileID] = lock
	}
	return lock
}

// StartAccount starts one account's room without touching any other room.
func (s *roomSupervisor) StartAccount(index int) error {
	lock := s.actionLock(index)
	lock.Lock()
	defer lock.Unlock()
	return s.startAccount(index)
}

func (s *roomSupervisor) startAccount(index int) error {
	s.manager.mu.Lock()
	profile, token, method, err := s.manager.resolveAccountLocked(index)
	s.manager.mu.Unlock()
	if err != nil {
		return err
	}
	lease, err := s.manager.claimSession(token)
	if err != nil {
		s.manager.mu.Lock()
		count := len(s.manager.tokens)
		s.manager.mu.Unlock()
		if count > 1 {
			return fmt.Errorf("%s%w", roomLabel(index, count), err)
		}
		return err
	}
	return s.startWithLease(index, profile, token, method, lease)
}

// Start starts every account that is not already running. The call is
// all-or-nothing for the rooms it creates: if any starts fails, those rooms are
// stopped again.
func (s *roomSupervisor) Start() error {
	s.manager.mu.Lock()
	if len(s.manager.tokens) == 0 {
		s.manager.mu.Unlock()
		return fmt.Errorf("请先添加网易账号")
	}
	indexes := make([]int, 0, len(s.manager.tokens))
	for index := range s.manager.tokens {
		if _, running := s.runtimes[index]; !running {
			indexes = append(indexes, index)
		}
	}
	s.manager.mu.Unlock()
	if len(indexes) == 0 {
		return nil
	}

	type pending struct {
		index      int
		profile    config.Profile
		token      string
		authMethod netease.AuthMethod
		lease      leaseHandle
	}
	claims := make([]pending, 0, len(indexes))
	s.lifecycleMu.Lock()
	releaseClaims := func() {
		for _, claim := range claims {
			claim.lease.Release()
		}
	}
	for _, index := range indexes {
		s.manager.mu.Lock()
		profile, token, method, err := s.manager.resolveAccountLocked(index)
		s.manager.mu.Unlock()
		if err != nil {
			releaseClaims()
			s.lifecycleMu.Unlock()
			return err
		}
		lease, err := s.manager.claimSession(token)
		if err != nil {
			releaseClaims()
			s.lifecycleMu.Unlock()
			s.manager.mu.Lock()
			count := len(s.manager.tokens)
			s.manager.mu.Unlock()
			if count > 1 {
				return fmt.Errorf("%s%w", roomLabel(index, count), err)
			}
			return err
		}
		claims = append(claims, pending{index: index, profile: profile, token: token, authMethod: method, lease: lease})
	}
	s.lifecycleMu.Unlock()

	started := make([]int, 0, len(claims))
	consumed := make([]bool, len(claims))
	var firstErr error
	for position, claim := range claims {
		err := s.startWithLease(claim.index, claim.profile, claim.token, claim.authMethod, claim.lease)
		consumed[position] = true
		if err != nil {
			firstErr = err
			break
		}
		started = append(started, claim.index)
	}
	if firstErr == nil {
		return nil
	}
	for position, claim := range claims {
		if !consumed[position] {
			claim.lease.Release()
		}
	}
	for _, index := range started {
		_ = s.StopAccount(index)
	}
	s.waitRollback(started, startRollbackTimeout)
	return firstErr
}

// startRollbackTimeout bounds how long Start waits in total for the rooms it
// stops after a partial startup failure.
const startRollbackTimeout = 15 * time.Second

// waitRollback waits for the rolled-back rooms against one shared deadline so
// a slow stop does not extend the Start() error path linearly with the room
// count.
func (s *roomSupervisor) waitRollback(indexes []int, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for _, index := range indexes {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return
		}
		s.waitRuntime(index, remaining)
	}
}

// startWithLease registers a runtime and launches it. It takes ownership of
// lease and releases it in every outcome.
func (s *roomSupervisor) startWithLease(index int, profile config.Profile, token string, authMethod netease.AuthMethod, lease leaseHandle) error {
	s.manager.mu.Lock()
	if _, exists := s.runtimes[index]; exists {
		s.manager.mu.Unlock()
		lease.Release()
		return ErrRoomRunning
	}
	if len(s.runtimes) == 0 {
		s.idle = make(chan struct{})
	}
	ctx, cancel := context.WithCancel(context.Background())
	runtime := &roomRuntime{
		index: index, token: token, authMethod: authMethod, profile: profile,
		cancel: cancel, done: make(chan struct{}), lease: lease,
		state: roomStarting,
	}
	s.runtimes[index] = runtime
	s.manager.syncRoomsLocked()
	status := &s.manager.status.Rooms[index]
	*status = RoomStatus{
		Phase:          "starting",
		Account:        firstNonEmpty(s.manager.accounts[index].Name, s.manager.accounts[index].Label, s.manager.accounts[index].Email),
		ProfileID:      profile.ID,
		ProfileName:    profile.Name,
		ConnectionMode: profile.ConnectionMode,
	}
	s.manager.mu.Unlock()
	// The room is about to re-authenticate this account; any social client
	// cached before the room may carry a token/seed the server has replaced.
	s.manager.dropSocialClient(index)

	abort := func(err error) error {
		s.finishRuntime(runtime)
		return err
	}

	if profile.ConnectionMode == config.ConnectionTransfer {
		if err := s.prepareProfile(ctx, profile); err != nil {
			return abort(err)
		}
		limboLease, err := s.acquireLimbo(profile)
		if err != nil {
			return abort(err)
		}
		s.manager.mu.Lock()
		runtime.limbo = limboLease
		runtime.state = roomRunning
		s.manager.mu.Unlock()
	} else {
		s.manager.mu.Lock()
		runtime.state = roomRunning
		s.manager.mu.Unlock()
	}
	if ctx.Err() != nil {
		return abort(ctx.Err())
	}
	go func() {
		defer s.finishRuntime(runtime)
		s.run(ctx, index, profile, token, runtime.authMethod)
	}()
	return nil
}

// packRecheckInterval bounds how often a running profile probes the backend
// for pack changes. The first start still pulls directly; later starts compare
// and repull only when UUID/version entries are missing.
const packRecheckInterval = 30 * time.Minute

// packProbeTimeout bounds one pack-change probe. packPullTimeout bounds one
// whole automatic pull (login + download) so a hung backend cannot stall the
// room start-up path forever (T1).
var (
	packProbeTimeout = 45 * time.Second
	packPullTimeout  = 10 * time.Minute
)

// prepareProfile ensures the profile's pack directory exists, detects upstream
// pack changes and repulls when needed. It never blocks the room on failure.
func (s *roomSupervisor) prepareProfile(ctx context.Context, profile config.Profile) error {
	dir, err := EnsureLimboPacksDir(s.manager.dir, profile)
	if err != nil {
		return err
	}
	if !profile.LimboAutoPullPacks {
		return nil
	}
	now := time.Now()
	s.manager.mu.Lock()
	prepared := s.manager.preparedPacks[profile.ID]
	checkedAt := s.manager.packCheckedAt[profile.ID]
	s.manager.mu.Unlock()
	if prepared && !checkedAt.IsZero() && now.Sub(checkedAt) < packRecheckInterval {
		return nil
	}
	lock := s.prepLock(profile.ID)
	lock.Lock()
	defer lock.Unlock()
	s.manager.mu.Lock()
	prepared = s.manager.preparedPacks[profile.ID]
	checkedAt = s.manager.packCheckedAt[profile.ID]
	s.manager.mu.Unlock()
	if prepared && !checkedAt.IsZero() && time.Since(checkedAt) < packRecheckInterval {
		return nil
	}

	name, uid := s.manager.packIdentity(profile.ID)
	needPull := !prepared
	if !needPull {
		local, scanErr := scanResourcePacks(dir)
		if scanErr == nil {
			probeCtx, cancel := context.WithTimeout(ctx, packProbeTimeout)
			probe, probeErr := s.manager.probePacks(probeCtx, profile, name, uid)
			cancel()
			if probeErr != nil {
				if ctx.Err() == nil {
					s.manager.record(EventLevelWarn, "资源包", fmt.Sprintf("配置方案「%s」探测后端资源包失败：%s",
						profile.Name, probeErr.Error()), 0, profile.Name)
				}
				return nil
			}
			if !probe.Complete {
				// A timed-out probe may have seen only part of the pack stack;
				// comparing against it would misreport missing/extra packs and
				// mark the profile checked for a whole recheck window (T3).
				s.manager.record(EventLevelWarn, "资源包", fmt.Sprintf("配置方案「%s」探测后端资源包未完成（仅收到 %d 个），跳过缺失比对，稍后重试",
					profile.Name, len(probe.Infos)), 0, profile.Name)
				return nil
			}
			missing, extra, warnings := compareResourcePacks(local.Packs, probe.Infos)
			s.manager.record(EventLevelDebug, "资源包", fmt.Sprintf("配置方案「%s」资源包预检：本地 %d / 上游 %d / 缺失 %d / 额外 %d",
				profile.Name, len(local.Packs), len(probe.Infos), len(missing), len(extra)), 0, profile.Name)
			if len(missing) == 0 {
				// Keep a running limbo in sync with manual changes to the
				// pack directory as well as with upstream updates.
				if err := s.reloadLimboPacks(profile.ID, dir); err != nil {
					s.manager.record(EventLevelWarn, "资源包", fmt.Sprintf("配置方案「%s」limbo 热重载失败：%s；请重启房间",
						profile.Name, err.Error()), 0, profile.Name)
				}
				s.markPacksChecked(profile.ID)
				if len(extra) > 0 {
					for _, warning := range warnings {
						s.manager.record(EventLevelWarn, "资源包", warning, 0, profile.Name)
					}
				}
				return nil
			}
			needPull = true
			s.manager.record(EventLevelInfo, "资源包", fmt.Sprintf("配置方案「%s」检测到后端资源包变化：本地缺少 %d 个，准备重新拉取",
				profile.Name, len(missing)), 0, profile.Name)
		} else {
			needPull = true
		}
	}
	if !needPull {
		return nil
	}
	// The pull must not inherit only the room runtime context: a hung backend
	// (login or download stalled) would otherwise stall prepareProfile — and
	// the profile's prep lock — until the user stops the room (T1).
	pullCtx, cancelPull := context.WithTimeout(ctx, packPullTimeout)
	output, pullErr := s.manager.pullPacks(pullCtx, profile, name, uid)
	cancelPull()
	if pullErr != nil {
		if ctx.Err() == nil {
			s.manager.record(EventLevelError, "资源包", fmt.Sprintf("配置方案「%s」自动拉取后端资源包失败：%s", profile.Name, pullErr.Error()),
				0, profile.Name)
		}
		return nil
	}
	if output != "" && s.manager.logger != nil {
		s.manager.logger.Printf("[packs][%s] %s", profile.Name, output)
	}
	if removed, warnings, dedupeErr := dedupeResourcePacks(dir); dedupeErr != nil {
		s.manager.record(EventLevelWarn, "资源包", fmt.Sprintf("配置方案「%s」清理重复资源包失败：%s", profile.Name, dedupeErr.Error()),
			0, profile.Name)
	} else if len(removed) > 0 {
		s.manager.record(EventLevelInfo, "资源包", fmt.Sprintf("配置方案「%s」已删除 %d 个重复资源包：%s",
			profile.Name, len(removed), strings.Join(removed, ", ")), 0, profile.Name)
	} else {
		for _, warning := range warnings {
			s.manager.record(EventLevelWarn, "资源包", warning, 0, profile.Name)
		}
	}
	if err := s.reloadLimboPacks(profile.ID, dir); err != nil {
		s.manager.record(EventLevelWarn, "资源包", fmt.Sprintf("配置方案「%s」资源包已更新，但 limbo 热重载失败：%s；请重启房间",
			profile.Name, err.Error()), 0, profile.Name)
	}
	s.markPacksChecked(profile.ID)
	s.manager.record(EventLevelInfo, "资源包", fmt.Sprintf("配置方案「%s」已从后端服拉取资源包", profile.Name), 0, profile.Name)
	return nil
}

func (s *roomSupervisor) markPacksChecked(profileID string) {
	s.manager.mu.Lock()
	s.manager.preparedPacks[profileID] = true
	s.manager.packCheckedAt[profileID] = time.Now()
	s.manager.mu.Unlock()
}

// SetAutoFriendMembers toggles the one-shot per-room auto friend request
// switch. It only applies while the room is running and is never persisted.
func (s *roomSupervisor) SetAutoFriendMembers(index int, enabled bool) error {
	s.manager.mu.Lock()
	runtime := s.runtimes[index]
	if runtime == nil {
		s.manager.mu.Unlock()
		return fmt.Errorf("房间未运行，无法开启自动好友邀请")
	}
	if enabled && runtime.autoFriendSent == nil {
		runtime.autoFriendSent = make(map[uint32]bool)
	}
	runtime.autoFriend = enabled
	s.manager.syncRoomsLocked()
	if index >= 0 && index < len(s.manager.status.Rooms) {
		s.manager.status.Rooms[index].AutoFriendMembers = enabled
	}
	s.manager.mu.Unlock()
	s.manager.persist()
	return nil
}

func (s *roomSupervisor) autoFriendEnabled(index int) bool {
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	runtime := s.runtimes[index]
	return runtime != nil && runtime.autoFriend
}

func (s *roomSupervisor) markAutoFriendSent(index int, playerID uint32) bool {
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	runtime := s.runtimes[index]
	if runtime == nil || !runtime.autoFriend {
		return false
	}
	if runtime.autoFriendSent == nil {
		runtime.autoFriendSent = make(map[uint32]bool)
	}
	if runtime.autoFriendSent[playerID] {
		return false
	}
	runtime.autoFriendSent[playerID] = true
	return true
}

func (s *roomSupervisor) autoFriendAlreadySent(index int, playerID uint32) bool {
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	runtime := s.runtimes[index]
	return runtime != nil && runtime.autoFriend && runtime.autoFriendSent[playerID]
}

// StopAccount asks one room to shut down without affecting other rooms.
func (s *roomSupervisor) StopAccount(index int) error {
	s.manager.mu.Lock()
	runtime := s.runtimes[index]
	if runtime == nil {
		s.manager.mu.Unlock()
		return nil
	}
	if runtime.state == roomStopping {
		s.manager.mu.Unlock()
		return nil
	}
	runtime.state = roomStopping
	if runtime.cancel != nil {
		runtime.cancel()
	}
	if index >= 0 && index < len(s.manager.status.Rooms) {
		s.manager.status.Rooms[index].Phase = "stopping"
	}
	s.manager.mu.Unlock()
	s.manager.persist()
	return nil
}

// Stop asks every room to shut down.
func (s *roomSupervisor) Stop() {
	s.manager.mu.Lock()
	for index, runtime := range s.runtimes {
		if runtime == nil {
			continue
		}
		runtime.state = roomStopping
		if runtime.cancel != nil {
			runtime.cancel()
		}
		if index >= 0 && index < len(s.manager.status.Rooms) {
			s.manager.status.Rooms[index].Phase = "stopping"
		}
	}
	s.manager.mu.Unlock()
	s.stopAllLimbos()
	s.manager.persist()
}

// RestartAccount stops one room, waits for its resources to be released and
// then starts it again. Other rooms are untouched.
func (s *roomSupervisor) RestartAccount(index int) error {
	lock := s.actionLock(index)
	lock.Lock()
	defer lock.Unlock()

	s.manager.mu.Lock()
	runtime := s.runtimes[index]
	if runtime == nil {
		s.manager.mu.Unlock()
		return s.startAccount(index)
	}
	runtime.state = roomStopping
	if runtime.cancel != nil {
		runtime.cancel()
	}
	if index >= 0 && index < len(s.manager.status.Rooms) {
		s.manager.status.Rooms[index].Phase = "stopping"
	}
	done := runtime.done
	s.manager.mu.Unlock()
	s.manager.persist()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		return fmt.Errorf("房间停止超时，请稍后重试")
	}
	return s.startAccount(index)
}

func (s *roomSupervisor) waitRuntime(index int, timeout time.Duration) bool {
	s.manager.mu.Lock()
	runtime := s.runtimes[index]
	if runtime == nil {
		s.manager.mu.Unlock()
		return true
	}
	done := runtime.done
	s.manager.mu.Unlock()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// currentMaxPlayers returns the live max player count of a running room so
// temporary online settings (UpdateRoomSettings) are honoured by capacity
// checks and occupancy text; fallback applies once the runtime is gone.
func (s *roomSupervisor) currentMaxPlayers(index, fallback int) int {
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	if runtime := s.runtimes[index]; runtime != nil {
		return runtime.profile.MaxPlayers
	}
	return fallback
}

// finishRuntime removes one runtime exactly once, releases its lease and limbo
// reference, then closes its done channel so RestartAccount can reclaim the
// account safely.
func (s *roomSupervisor) finishRuntime(runtime *roomRuntime) {
	runtime.finishOnce.Do(func() {
		s.manager.mu.Lock()
		if current, ok := s.runtimes[runtime.index]; ok && current == runtime {
			delete(s.runtimes, runtime.index)
		}
		s.manager.syncRoomsLocked()
		if runtime.index >= 0 && runtime.index < len(s.manager.status.Rooms) {
			status := &s.manager.status.Rooms[runtime.index]
			status.Phase = "stopped"
			status.RoomID = 0
			status.Players = 0
			status.ProtocolID = 0
			status.UpstreamOnline = false
			status.UpstreamVersion = ""
			status.ConnectedAt = ""
			status.RetryAt = ""
			status.Attempts = 0
			status.LastError = ""
			status.ErrorStage = ""
			status.ErrorHint = ""
			status.OwnerPing = 0
			status.PerfLv = 0
			status.RoomRefreshSeconds = 0
			status.NextRoomRefreshAt = ""
			status.TransferNodeID = 0
			status.TransferNodeType = ""
			status.TransferNodeStatus = 0
			status.ReadyBroadcastSeconds = 0
			status.Settings = nil
			status.AutoFriendMembers = false
		}
		runtime.autoFriend = false
		runtime.autoFriendSent = nil
		var idle, replacement chan struct{}
		if len(s.runtimes) == 0 {
			// Keep the idle channels open until the final status write is
			// complete, so Wait and test cleanup do not race with persist.
			idle = s.idle
			replacement = make(chan struct{})
			s.idle = replacement
		}
		s.manager.mu.Unlock()

		// The room's authenticated session is going away; force the next social
		// request to authenticate from the stored session instead of reusing a
		// token that the room may have invalidated.
		s.manager.dropSocialClient(runtime.index)
		runtime.cancel()
		runtime.lease.Release()
		if runtime.limbo != nil {
			runtime.limbo.Release()
		}
		close(runtime.done)
		s.manager.persist()
		s.manager.record(EventLevelInfo, "系统", fmt.Sprintf("房间 %d 已停止", runtime.index+1),
			runtime.index+1, runtime.profile.Name)
		if idle != nil {
			close(idle)
			close(replacement)
		}
	})
}

// Wait blocks until no room runtime remains.
func (s *roomSupervisor) Wait() {
	s.manager.mu.Lock()
	idle := s.idle
	s.manager.mu.Unlock()
	<-idle
}

// waitIdle waits up to timeout for every room runtime to drain. timeout <= 0
// only checks whether the supervisor is already idle.
func (s *roomSupervisor) waitIdle(timeout time.Duration) bool {
	s.manager.mu.Lock()
	idle := s.idle
	s.manager.mu.Unlock()
	select {
	case <-idle:
		return true
	default:
	}
	if timeout <= 0 {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-idle:
		return true
	case <-timer.C:
		return false
	}
}

// runtimeIndexes returns the sorted indexes of rooms that still have a runtime.
func (s *roomSupervisor) runtimeIndexes() []int {
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	indexes := make([]int, 0, len(s.runtimes))
	for index := range s.runtimes {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	return indexes
}

// run supervises one account's room: upstream check, authentication, room
// creation and the retry/backoff loop.
func (s *roomSupervisor) run(ctx context.Context, index int, profile config.Profile, token string, authMethod netease.AuthMethod) {
	defer s.manager.members.Clear(index)
	rl := roomLog{manager: s.manager, index: index, profile: profile.Name}
	rl.event("启动本地联机房主机器人")
	rl.event(fmt.Sprintf("直通模式 + 网易 RakNet v8（配置方案「%s」）：原始游戏批次直接转发，代客户端完成登录重签与加密握手",
		profile.Name))

	failures := 0
	refreshing := false
	var lastAutoRenew time.Time
	for ctx.Err() == nil {
		// Keep temporary online settings across retries; a stopped room starts
		// again from the configured profile.
		s.manager.mu.Lock()
		if runtime := s.manager.rooms.runtimes[index]; runtime != nil {
			profile = runtime.profile
			// Pick up a session replaced by a startup/keepalive refresh while
			// the room was waiting to retry.
			if runtime.token != "" {
				token = runtime.token
			}
			if runtime.authMethod != "" {
				authMethod = runtime.authMethod
			}
		}
		s.manager.mu.Unlock()
		isRefresh := refreshing
		refreshing = false
		attempts := 0
		s.manager.updateRoom(index, func(status *RoomStatus) {
			if isRefresh {
				status.Phase = "refreshing"
			} else {
				status.Phase = "checking_upstream"
				status.Attempts++
			}
			status.RoomID = 0
			status.Players = 0
			status.RetryAt = ""
			status.ConnectedAt = ""
			status.RoomRefreshSeconds = 0
			status.NextRoomRefreshAt = ""
			attempts = status.Attempts
			status.ProfileID = profile.ID
			status.ProfileName = profile.Name
			status.ConnectionMode = profile.ConnectionMode
		})
		cfg := s.manager.Config()
		rl.debug(fmt.Sprintf("第 %d 次尝试：方案「%s」模式=%s 上游=%s 协议=%d 房间版本=%s 就绪广播=%ds",
			attempts, profile.Name, profile.ConnectionMode, upstreamAddress(profile),
			profile.LobbyProtocolID, profile.RoomGameVersion, cfg.ReadyBroadcastSeconds))

		var err error
		nodeSummary := "—"
		var roomID uint32
		if profile.ConnectionMode == config.ConnectionTransfer {
			// A limbo may have exited while the room was retrying. Revive it
			// without changing the profile's reference count.
			if limboErr := s.ensureLimboProcess(profile); limboErr != nil {
				err = limboErr
			}
		}
		var version string
		if err == nil {
			version, err = s.manager.ping(ctx, profile)
		}
		if err != nil {
			s.manager.updateStatus(func(status *Status) { status.UpstreamOnline = false })
			if profile.ConnectionMode == config.ConnectionTransfer {
				err = stageerr.Wrapf(stageerr.Upstream, "中转房间 %s 不可达（配置方案「%s」）：%w",
					upstreamAddress(profile), profile.Name, err)
			} else {
				err = stageerr.Wrapf(stageerr.Upstream, "本地服务器 %s 不可达，请先启动 Bedrock 服务器（配置方案「%s」）：%w",
					upstreamAddress(profile), profile.Name, err)
			}
		} else {
			s.manager.updateStatus(func(status *Status) {
				status.UpstreamOnline = true
				status.UpstreamVersion = version
			})
			s.manager.updateRoom(index, func(status *RoomStatus) {
				status.Phase = "authenticating"
				status.UpstreamOnline = true
				status.UpstreamVersion = version
			})
			rl.debug("上游服务器在线，版本 " + version + "；开始鉴权")

			var info auth.RoomInfo
			s.manager.mu.Lock()
			statusFilter := s.manager.config.Config().TransferStatusFilter
			s.manager.mu.Unlock()
			authCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
			info, err = s.manager.deps.Auth.PrepareRoom(authCtx, authMethod, profile.LobbyProtocolID, token, statusFilter)
			cancel()
			if err != nil && ctx.Err() == nil && netease.IsCredentialError(err) &&
				time.Since(lastAutoRenew) >= autoRenewCooldown {
				// If the account's password is saved locally, renew the expired
				// session automatically and retry once without user action.
				lastAutoRenew = time.Now()
				if renewed, ok := s.tryAutoRenewCredentials(ctx, index, token, authMethod, rl); ok {
					token = renewed
					failures = 0
					continue
				}
			}
			if err == nil {
				if info.TransferNodeID != 0 || info.TransferNodeType != "" {
					nodeSummary = fmt.Sprintf("id=%d type=%s status=%d",
						info.TransferNodeID, info.TransferNodeType, info.TransferNodeStatus)
					line := "转发节点：" + nodeSummary
					if statusFilter {
						rl.event(line + "（status 过滤已开启，仅限 dockerB）")
					} else {
						rl.debug(line)
					}
				}
				s.manager.members.SetLookup(index, info.LookupUsers)
				s.manager.updateRoom(index, func(status *RoomStatus) {
					status.Account = info.PlayerName
					status.ProtocolID = info.ProtocolID
					status.Phase = "creating"
				})
				rl.debug(fmt.Sprintf("鉴权通过，房间协议 %d；连接开房节点", info.ProtocolID))
				var host roomHost
				createCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
				host, err = s.manager.deps.Rooms.OpenRoom(createCtx, profile, info, rl.debug)
				cancel()
				if err == nil {
					openedAt := time.Now()
					roomID = host.RoomID()
					// Publish the host before the status flips to online:
					// callers that react to Phase "online" (online settings,
					// room members, the players panel) resolve the host by
					// index and must never observe online without it, and the
					// node diagnostics below must already be part of the
					// online snapshot rather than arriving a moment later.
					s.registerRoomHost(index, host, info)
					diag := s.onlineDiagnostics(profile, openedAt)
					s.manager.updateRoom(index, func(status *RoomStatus) {
						status.Phase = "online"
						status.RoomID = host.RoomID()
						status.ConnectedAt = openedAt.Format(time.RFC3339)
						status.LastError = ""
						status.ErrorStage = ""
						status.ErrorHint = ""
						status.TransferNodeID = info.TransferNodeID
						status.TransferNodeType = info.TransferNodeType
						status.TransferNodeStatus = info.TransferNodeStatus
						status.ReadyBroadcastSeconds = int(diag.readyInterval.Seconds())
						status.RoomRefreshSeconds = diag.refreshSeconds
						status.NextRoomRefreshAt = diag.nextRefreshAt
					})
					rl.event(fmt.Sprintf("房间 %d 已上线（配置方案「%s」，协议 %d，上游 %s），房主机器人持续保活",
						host.RoomID(), profile.Name, info.ProtocolID, upstreamDescription(profile)))
					err = s.serveRoom(ctx, index, profile, host, info, rl)
					host.Close()
					// Only a session that stayed up long enough resets the
					// backoff. A room that opens and immediately drops must not
					// re-authenticate and recreate itself every few seconds.
					if time.Since(openedAt) >= 30*time.Second {
						failures = 0
					}
				}
			}
		}
		if ctx.Err() != nil {
			rl.debug("房间运行循环结束：已请求停止")
			return
		}
		if errors.Is(err, errRoomRefresh) {
			failures = 0
			refreshing = true
			rl.debug("定时刷新：跳过失败退避，立即重新开房")
			continue
		}
		if err == nil {
			err = net.ErrClosed
		}

		failures++
		delay := retryBackoff(profile.RetrySeconds, failures, rand.Float64())
		message := redact.Sanitize(err.Error(), token)
		s.manager.mu.Lock()
		phase := "unknown"
		if index >= 0 && index < len(s.manager.status.Rooms) {
			phase = s.manager.status.Rooms[index].Phase
		}
		s.manager.mu.Unlock()
		errorStage, errorHint := guideRoomError(err, message, phase)
		rl.debug(fmt.Sprintf("第 %d 次尝试失败：阶段=%s 房间号=%d 节点=%s 就绪广播=%ds 错误=%s；%.0f 秒后重试",
			attempts, phase, roomID, nodeSummary, cfg.ReadyBroadcastSeconds, message, delay.Seconds()))
		s.manager.updateRoom(index, func(status *RoomStatus) {
			status.Phase = "retrying"
			status.LastError = message
			status.ErrorStage = errorStage
			status.ErrorHint = errorHint
			status.RoomID = 0
			status.Players = 0
			status.ConnectedAt = ""
			status.RetryAt = time.Now().Add(delay).Format(time.RFC3339)
			status.UpstreamOnline = false
		})
		rl.warn(fmt.Sprintf("%s；%.0f 秒后重试（建议：%s）", message, delay.Seconds(), errorHint))
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

const (
	sessionRefreshInterval = 25 * time.Minute
	autoFriendInterval     = 5 * time.Second
	autoFriendDelay        = 3 * time.Second
)

// readyBroadcastSummaryInterval bounds how often the periodic SAY_READY loop
// writes a debug summary. Rooms re-announce every 2 seconds by default, so a
// line per broadcast floods the 300-entry event ring and the log file.
var readyBroadcastSummaryInterval = 5 * time.Minute

// performanceReportLogInterval bounds how often the room performance reports
// are summarized in the debug log (reports are sent every minute).
var performanceReportLogInterval = 5 * time.Minute

// upstreamPingInterval is how often an online room checks that its backend
// Minecraft server is still reachable.
var upstreamPingInterval = 15 * time.Second

// errRoomRefresh tells run that the room was deliberately closed to obtain a
// new TanLobby room ID. It must not count as a failed attempt or enter backoff.
var errRoomRefresh = errors.New("room refresh requested")

// maxRetryBackoff caps the exponential retry delay between failed attempts.
const maxRetryBackoff = 90 * time.Second

// retryBackoff computes the delay before the next attempt: RetrySeconds doubled
// per failure, capped at 90s, then scaled by a ±20% jitter (randomFraction is
// in [0,1)). The jitter keeps rooms that fail at the same moment (upstream
// down, PE 2100 rate limiting) from retrying in lockstep. The result never
// exceeds maxRetryBackoff.
func retryBackoff(retrySeconds, failures int, randomFraction float64) time.Duration {
	delay := time.Duration(retrySeconds) * time.Second
	for attempt := 1; attempt < failures && delay < maxRetryBackoff; attempt++ {
		delay *= 2
	}
	if delay > maxRetryBackoff {
		delay = maxRetryBackoff
	}
	if randomFraction < 0 {
		randomFraction = 0
	}
	if randomFraction > 1 {
		randomFraction = 1
	}
	delay = time.Duration(float64(delay) * (0.8 + 0.4*randomFraction))
	if delay > maxRetryBackoff {
		delay = maxRetryBackoff
	}
	if delay < time.Second {
		delay = time.Second
	}
	return delay
}

// keepSessionFresh renews the account's PE/social session while its room is
// online. The room control connection keeps the keys it authenticated with;
// only future social requests use the refreshed token.
func (s *roomSupervisor) keepSessionFresh(ctx context.Context, creds netease.CredentialSource, rl roomLog) {
	if creds == nil {
		return
	}
	ticker := time.NewTicker(sessionRefreshInterval)
	defer ticker.Stop()
	failures := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refreshCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := creds.Refresh(refreshCtx)
			cancel()
			switch {
			case err == nil:
				failures = 0
				rl.debug("网易登录会话已刷新")
			case errors.Is(err, netease.ErrSessionExpired):
				rl.warn("网易登录会话已过期，请重新登录；好友申请和邀请会暂停")
				return
			default:
				failures++
				rl.debug("网易登录会话刷新失败：" + err.Error())
				if failures == 3 {
					rl.warn("网易登录会话连续刷新失败，社交/好友功能可能不可用；请重新登录")
				}
			}
		}
	}
}

// readyBroadcastInterval returns how often a room re-announces SAY_READY while
// online. Every node uses the same interval: the lobby only marks a room
// joinable after a recent broadcast and does not retain that state for clients
// that join later.
func readyBroadcastInterval(profile config.Profile, cfg config.Config) time.Duration {
	seconds := profile.ReadyBroadcastSeconds
	if seconds < 1 {
		seconds = cfg.ReadyBroadcastSeconds
	}
	if seconds < 1 {
		seconds = config.DefaultReadyBroadcastSeconds
	}
	return time.Duration(seconds) * time.Second
}

// roomRefreshInterval returns how long a room stays online before CubeDock
// recreates it to obtain a new room ID. Zero disables the feature.
func roomRefreshInterval(profile config.Profile) time.Duration {
	if profile.RoomRefreshMinutes <= 0 {
		return 0
	}
	return time.Duration(profile.RoomRefreshMinutes) * time.Minute
}

func (s *roomSupervisor) refreshInterval(profile config.Profile) time.Duration {
	configured := roomRefreshInterval(profile)
	if configured == 0 {
		return 0
	}
	if s.refreshOverride > 0 {
		return s.refreshOverride
	}
	return configured
}

// autoFriendCandidates filters room members that should receive an automatic
// friend request. The friend list must come from the cloud: a failed/empty
// local cache must never authorize a request.
func autoFriendFriendSets(friends []netease.Friend) (raw, pe map[uint64]bool) {
	raw = make(map[uint64]bool, len(friends))
	pe = make(map[uint64]bool, len(friends))
	for _, friend := range friends {
		raw[friend.UID] = true
		pe[friend.PEUID] = true
	}
	return raw, pe
}

func isCloudFriend(playerID uint32, friendRaw, friendPE map[uint64]bool) bool {
	raw := uint64(playerID)
	pe := raw & 0x7fffffff
	return friendRaw[raw] || friendRaw[pe] || friendPE[raw] || friendPE[pe]
}

func autoFriendCandidates(members []room.RoomMember, friends []netease.Friend, ownerID uint32, sent map[uint32]bool) []uint32 {
	friendRaw, friendPE := autoFriendFriendSets(friends)
	out := make([]uint32, 0, len(members))
	for _, member := range members {
		playerID := member.PlayerID
		if playerID == 0 || playerID == ownerID || sent[playerID] {
			continue
		}
		if isCloudFriend(playerID, friendRaw, friendPE) {
			continue
		}
		out = append(out, playerID)
	}
	return out
}

// autoFriendLoop checks the per-room switch and sends requests to new members.
// The switch is off by default and is cleared by finishRuntime.
func (s *roomSupervisor) autoFriendLoop(ctx context.Context, index int, info auth.RoomInfo, host roomHost, rl roomLog) {
	ticker := time.NewTicker(autoFriendInterval)
	defer ticker.Stop()
	var nextAttempt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !s.autoFriendEnabled(index) {
			nextAttempt = time.Time{}
			continue
		}
		if time.Now().Before(nextAttempt) {
			continue
		}
		if s.autoFriendPass(ctx, index, info, host, rl) {
			// Do not hammer the cloud friend-list API when it is failing.
			nextAttempt = time.Now().Add(time.Minute)
		} else {
			nextAttempt = time.Time{}
		}
	}
}

func (s *roomSupervisor) autoFriendPass(ctx context.Context, index int, info auth.RoomInfo, host roomHost, rl roomLog) bool {
	if info.Social == nil {
		rl.debug("自动好友邀请：云端社交会话不可用，跳过本轮")
		return true
	}
	s.manager.mu.Lock()
	runtime := s.runtimes[index]
	if runtime == nil || !runtime.autoFriend {
		s.manager.mu.Unlock()
		return false
	}
	sent := make(map[uint32]bool, len(runtime.autoFriendSent))
	for playerID, done := range runtime.autoFriendSent {
		sent[playerID] = done
	}
	s.manager.mu.Unlock()

	members := host.RoomMembers()
	if len(members) == 0 {
		return false
	}
	pending := make([]room.RoomMember, 0, len(members))
	for _, member := range members {
		if member.PlayerID == 0 || member.PlayerID == info.UserID || sent[member.PlayerID] {
			continue
		}
		pending = append(pending, member)
	}
	if len(pending) == 0 {
		return false
	}

	// Friendship must be checked against the cloud, not a local cache. If the
	// cloud list cannot be read, send nothing this round.
	friends, err := info.Social.Friends(ctx)
	if err != nil {
		rl.debug("自动好友邀请：云端好友列表读取失败，跳过本轮：" + redact.Sanitize(err.Error(), ""))
		return true
	}
	friendRaw, friendPE := autoFriendFriendSets(friends)
	for _, member := range pending {
		if isCloudFriend(member.PlayerID, friendRaw, friendPE) {
			s.markAutoFriendSent(index, member.PlayerID)
		}
	}
	candidates := autoFriendCandidates(pending, friends, info.UserID, sent)
	if len(candidates) == 0 {
		return false
	}
	rl.debug(fmt.Sprintf("自动好友邀请：%d 位房间成员需要发送好友申请", len(candidates)))
	failed := false
	for _, playerID := range candidates {
		if ctx.Err() != nil {
			return false
		}
		if s.autoFriendAlreadySent(index, playerID) {
			continue
		}
		// Mark only after the request succeeds so a failed send is retried
		// on a later pass instead of being suppressed for the whole room
		// session. A failed pass backs off for a minute like API failures.
		if err := s.manager.AddFriendToRoomMember(ctx, index, playerID); err != nil {
			failed = true
			rl.warn(fmt.Sprintf("自动好友邀请：向房间玩家 %d 发送失败：%s",
				playerID, redact.Sanitize(err.Error(), "")))
		} else {
			s.markAutoFriendSent(index, playerID)
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(autoFriendDelay):
		}
	}
	return failed
}

// disconnectRoomGuests asks every roster member to leave and cancels any
// local relay. Transfer-mode guests may already be direct to the upstream, so
// the TanLobby kick is the only chance to remove them; host.Close in serveRoom
// remains the fallback that removes the room itself.
func (s *roomSupervisor) disconnectRoomGuests(host roomHost, rl roomLog) int {
	members := host.RoomMembers()
	count := 0
	for _, member := range members {
		if member.PlayerID == 0 {
			continue
		}
		count++
		if err := host.KickPlayer(member.PlayerID); err != nil {
			rl.debug(fmt.Sprintf("定时刷新：踢出房间玩家 %d 失败：%s",
				member.PlayerID, redact.Sanitize(err.Error(), "")))
		}
		if cancel := s.manager.players.cancelByTanID(member.PlayerID); cancel != nil {
			cancel()
		}
	}
	return count
}

// onlineDiagnostics carries the status fields for an opened room that derive
// from its profile and TanLobby node. They are applied with the online flip
// so a snapshot that reports Phase "online" already carries the transfer-node
// diagnostics, ready-broadcast interval and refresh schedule.
type onlineDiagnostics struct {
	readyInterval  time.Duration
	refreshSeconds int
	nextRefreshAt  string
}

func (s *roomSupervisor) onlineDiagnostics(profile config.Profile, now time.Time) onlineDiagnostics {
	cfg := s.manager.Config()
	refreshEvery := s.refreshInterval(profile)
	nextRefreshAt := ""
	if refreshEvery > 0 {
		nextRefreshAt = now.Add(refreshEvery).Format(time.RFC3339)
	}
	return onlineDiagnostics{
		readyInterval:  readyBroadcastInterval(profile, cfg),
		refreshSeconds: int(roomRefreshInterval(profile).Seconds()),
		nextRefreshAt:  nextRefreshAt,
	}
}

// registerRoomHost publishes the online room host and its friend credentials.
// It runs before the room's status flips to online so a snapshot that reports
// the room as online always resolves the host (online settings updates and
// room-member lookups react to that phase immediately). serveRoom removes the
// registration when the room session ends.
func (s *roomSupervisor) registerRoomHost(index int, host roomHost, info auth.RoomInfo) {
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	s.hosts[index] = host
	if info.UserID != 0 && (info.Credentials != nil || len(info.EncryptKey) >= 16) {
		s.friendSessions[index] = friendCredentials{
			uid:    info.UserID,
			key:    append([]byte(nil), info.EncryptKey...),
			creds:  info.Credentials,
			social: info.Social,
		}
	}
}

// serveRoom accepts guests for one online room and relays them upstream.
func (s *roomSupervisor) serveRoom(ctx context.Context, index int, profile config.Profile, host roomHost, info auth.RoomInfo, rl roomLog) error {
	sessionCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	defer func() {
		s.manager.mu.Lock()
		if current, ok := s.hosts[index]; ok && current == host {
			delete(s.hosts, index)
		}
		delete(s.friendSessions, index)
		s.manager.mu.Unlock()
	}()

	// The lobby only shows a room as joinable after a recent SAY_READY and does
	// not retain that state for clients that join later. room.Open already
	// announced once; keep re-announcing while the room stays online so a
	// client that leaves and rejoins does not wait for a long stale window.
	rl.debug("房间宿主能力：" + capabilitySummary(host))
	// The node diagnostics and refresh schedule were already published with
	// the online flip (see run); serveRoom only derives the loop intervals.
	cfg := s.manager.Config()
	readyInterval := readyBroadcastInterval(profile, cfg)
	refreshEvery := s.refreshInterval(profile)
	if ready, ok := host.(readyBroadcaster); ok {
		rl.debug(fmt.Sprintf("启用周期 SAY_READY：间隔 %.0f 秒（模式=%s，方案=%d 秒，全局=%d 秒）",
			readyInterval.Seconds(), profile.ConnectionMode, profile.ReadyBroadcastSeconds, cfg.ReadyBroadcastSeconds))
		go func() {
			ticker := time.NewTicker(readyInterval)
			defer ticker.Stop()
			summary := time.NewTicker(readyBroadcastSummaryInterval)
			defer summary.Stop()
			sent, failed := 0, 0
			var lastPayload room.ReadyInfo
			lastErr := ""
			flush := func() {
				if sent == 0 && failed == 0 {
					return
				}
				line := fmt.Sprintf("周期 SAY_READY：过去 %s 发送 %d 次，失败 %d 次",
					readyBroadcastSummaryInterval, sent, failed)
				if sent > 0 {
					line += "；最近 " + lastPayload.String()
				}
				if failed > 0 && lastErr != "" {
					line += "；最近失败：" + lastErr
				}
				rl.debug(line)
				sent, failed, lastErr = 0, 0, ""
			}
			for {
				select {
				case <-sessionCtx.Done():
					return
				case <-summary.C:
					flush()
				case <-ticker.C:
					payload, err := ready.BroadcastReadyInfo()
					if err != nil {
						failed++
						lastErr = err.Error()
						// Report the first failure promptly, then fold repeats
						// into the periodic summary.
						if sessionCtx.Err() == nil && failed == 1 && sent == 0 {
							rl.debug("周期广播服务器就绪失败：" + err.Error())
						}
						continue
					}
					sent++
					lastPayload = payload
				}
			}
		}()
	}

	// Keep the official lobby card fresh. REPORT_ENTER_GAME records that this
	// room really opened (host side counts, per the official client). The
	var stats statsReporter
	if candidate, ok := host.(statsReporter); ok {
		stats = candidate
		if err := stats.ReportEnterGame(); err != nil {
			rl.debug("上报房间进服记录失败：" + err.Error())
		}
	}

	friendsDone := make(chan struct{})
	go func() {
		defer close(friendsDone)
		if info.Credentials == nil {
			if shouldAutoAcceptFriends(profile) {
				friends.Watch(sessionCtx, info.UserID, info.EncryptKey, rl.event, rl.debug)
			}
			return
		}
		if shouldAutoAcceptFriends(profile) {
			friends.WatchCredentials(sessionCtx, info.Credentials, rl.event, rl.debug)
			return
		}
		// Keep the social session warm and notice code 10/22 even when
		// automatic friend acceptance is disabled.
		friends.WatchSession(sessionCtx, info.Credentials, rl.event, rl.debug)
		if profile.AutoAcceptFriends && profile.EffectivePrivacy() != config.PrivacyEveryone {
			rl.event("已跳过好友申请自动同意：房间设置为好友或仅受邀可进")
		}
	}()
	defer func() { cancel(); <-friendsDone }()

	// The auto-friend switch is a one-shot per-room feature; the loop is
	// always running and only does work while the switch is enabled.
	autoFriendDone := make(chan struct{})
	go func() {
		defer close(autoFriendDone)
		s.autoFriendLoop(sessionCtx, index, info, host, rl)
	}()
	defer func() { cancel(); <-autoFriendDone }()

	// Refresh the PE/social session while the room stays online. This avoids
	// the code 10 failures that used to appear after a long-running room.
	sessionRefreshDone := make(chan struct{})
	go func() {
		defer close(sessionRefreshDone)
		s.keepSessionFresh(sessionCtx, info.Credentials, rl)
	}()
	defer func() { cancel(); <-sessionRefreshDone }()

	// The chat connection carries room invite cards and keeps the account
	// online for friends. It follows the per-account keep-online switch and
	// can be turned on/off while the room is running. Failure is non-fatal.
	chatDone := make(chan struct{})
	go func() {
		defer close(chatDone)
		if info.ChatStarter == nil {
			return
		}
		logf := func(line string) { rl.debug("聊天：" + line) }
		var chat *netease.ChatClient
		var chatCancel context.CancelFunc
		clearChat := func(message string) {
			if chatCancel != nil {
				chatCancel()
			}
			if chat != nil {
				_ = chat.Close()
			}
			chat = nil
			chatCancel = nil
			s.manager.mu.Lock()
			if current, ok := s.friendSessions[index]; ok {
				current.chat = nil
				s.friendSessions[index] = current
			}
			s.manager.mu.Unlock()
			if message != "" {
				rl.event(message)
			}
		}
		defer clearChat("")
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		var nextAttempt time.Time
		for {
			enabled := s.manager.AccountKeepOnline(index)
			switch {
			case enabled && chat == nil && (nextAttempt.IsZero() || time.Now().After(nextAttempt)):
				chatCtx, chatCancelFunc := context.WithCancel(sessionCtx)
				client, err := info.ChatStarter(chatCtx, logf)
				if err != nil {
					chatCancelFunc()
					nextAttempt = time.Now().Add(30 * time.Second)
					if sessionCtx.Err() == nil {
						rl.warn("聊天/在线状态连接失败：" + err.Error() + "；30 秒后重试")
					}
				} else {
					chat = client
					chatCancel = chatCancelFunc
					nextAttempt = time.Time{}
					s.manager.mu.Lock()
					if current, ok := s.friendSessions[index]; ok {
						current.chat = client
						s.friendSessions[index] = current
					}
					s.manager.mu.Unlock()
					rl.event("聊天/在线状态连接已建立")
				}
			case !enabled && chat != nil:
				nextAttempt = time.Time{}
				clearChat("账户在线保活已关闭")
			}
			select {
			case <-sessionCtx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	defer func() { cancel(); <-chatDone }()

	var bridges sync.WaitGroup
	acceptDone := make(chan struct{})
	defer func() {
		cancel()
		host.Close()
		<-acceptDone
		bridges.Wait()
	}()

	acceptErrors := make(chan error, 1)
	go func() {
		defer close(acceptDone)
		for {
			conn, err := host.Accept()
			if err != nil {
				acceptErrors <- err
				return
			}
			if conn == nil {
				acceptErrors <- net.ErrClosed
				return
			}
			// NetEase counts the host bot, so a room admits MaxPlayers-1 guests.
			// Read the live runtime profile so a temporary online settings change
			// (UpdateRoomSettings) takes effect on the next accept immediately.
			full := true
			maxPlayers := profile.MaxPlayers
			s.manager.updateRoom(index, func(status *RoomStatus) {
				if runtime := s.runtimes[index]; runtime != nil {
					maxPlayers = runtime.profile.MaxPlayers
				}
				full = status.Players >= maxPlayers-1
				if !full {
					status.Players++
				}
			})
			if full {
				conn.Close()
				rl.warn(fmt.Sprintf("房间已满（最多 %d 位玩家），拒绝了一个新连接", maxPlayers-1))
				continue
			}
			client, ok := conn.(*nethernet.Conn)
			if !ok {
				conn.Close()
				s.manager.updateRoom(index, func(status *RoomStatus) {
					if status.Players > 0 {
						status.Players--
					}
				})
				rl.warn("收到非预期的连接类型，已关闭")
				continue
			}
			bridges.Add(1)
			go func(client *nethernet.Conn) {
				startedAt := time.Now()
				tanPlayerID := host.PlayerIDFor(client)
				playerCtx, playerCancel := context.WithCancel(sessionCtx)
				guest := s.manager.players.register(index, host.RoomID(), info.PlayerName, playerCancel, tanPlayerID)
				defer playerCancel()
				defer bridges.Done()
				defer client.Close()
				defer s.manager.updateRoom(index, func(status *RoomStatus) {
					if status.Players > 0 {
						status.Players--
					}
				})
				defer s.manager.players.unregister(guest)
				rl.debug(fmt.Sprintf("玩家连接 %s 已建立：TanLobby PlayerID=%d", guest.id, tanPlayerID))
				endpointKind, endpointIP := playerEndpointInfo(client.RemoteAddr())
				s.manager.players.noteEndpointKind(guest, endpointKind)
				var playerEndpoint *ppv2.Endpoint
				if profile.ProxyProtocolV2 && profile.ConnectionMode == config.ConnectionProxy {
					rl.debug(fmt.Sprintf("玩家连接 %s ICE 候选：%s", guest.id, candidateSummary(client.RemoteAddr())))
					endpoint, note, ok := playerPPv2Endpoint(client.RemoteAddr())
					if !ok {
						// Fall back to a normal headerless connection. Dropping
						// the player here would be worse than losing the real
						// IP, especially for TURN-relayed connections.
						rl.warn("无法确定玩家真实 IP，已回退为不透传：" + note)
					} else {
						playerEndpoint = &endpoint
						rl.debug(fmt.Sprintf("玩家连接 %s 已启用真实 IP 透传（候选=%s）", guest.id, endpoint.Kind))
						if note != "" {
							rl.debug("玩家连接 " + guest.id + " " + note)
						}
					}
				}
				dialCtx, stop := context.WithTimeout(playerCtx, 8*time.Second)
				server, err := dialUpstream(dialCtx, profile, playerEndpoint, rl.debug)
				stop()
				if err != nil {
					rl.debug(fmt.Sprintf("玩家连接 %s 本地服务器连接失败（耗时 %dms）：%s",
						guest.id, time.Since(startedAt).Milliseconds(), redact.Sanitize(err.Error(), "")))
					if playerCtx.Err() == nil {
						rl.warn("有玩家尝试进入，但本地服务器连接失败")
					}
					return
				}
				defer server.Close()
				rl.debug(fmt.Sprintf("玩家连接 %s 本地服务器 RakNet 已连接（耗时 %dms）",
					guest.id, time.Since(startedAt).Milliseconds()))
				encrypted, err := bridge.NewCryptoRelay(server, rl.debug)
				if err != nil {
					rl.debug(fmt.Sprintf("玩家连接 %s 生成后端连接密钥失败：%s",
						guest.id, redact.Sanitize(err.Error(), "")))
					rl.error("无法生成后端连接密钥")
					return
				}
				encrypted.SetPlayerHooks(
					func(info bridge.PlayerInfo) {
						s.manager.players.noteLogin(guest, info.Name)
						s.manager.players.noteLoginMeta(guest, info)
						if id, filled := s.manager.players.noteLoginUID(guest, info.UID); filled {
							rl.debug(fmt.Sprintf("玩家连接 %s 从登录身份补全 TanLobby PlayerID=%d", guest.id, id))
						}
						s.manager.recordPlayerHistory(s.manager.players.canonicalUID(guest, info.UID), info, endpointIP)
						rl.debug(fmt.Sprintf("玩家连接 %s 已读取登录身份：%s（UID %s，耗时 %dms）",
							guest.id, playerLabel(info.Name), firstNonEmpty(info.UID, "—"),
							time.Since(startedAt).Milliseconds()))
					},
					func(info bridge.PlayerInfo, status int32) {
						s.manager.players.notePlayStatus(guest, status)
						if status == 0 {
							rl.debug(fmt.Sprintf("玩家连接 %s 已进入世界（耗时 %dms）",
								guest.id, time.Since(startedAt).Milliseconds()))
							rl.event(fmt.Sprintf("玩家 %s 已加入服务器%s",
								playerLabel(info.Name), s.manager.roomOccupancy(index, s.currentMaxPlayers(index, profile.MaxPlayers))))
							return
						}
						rl.warn(fmt.Sprintf("玩家 %s 登录失败：%s",
							playerLabel(info.Name), bridge.PlayStatusName(status)))
					},
				)
				rl.debug("网易上游：已代客户端完成登录重签与加密握手，游戏包直通")
				clientSync := &relay.SyncStream{Stream: client}
				clientStream := &relay.Observer{Stream: clientSync, Label: "玩家 → 本地服务器", Trace: rl.debug}
				serverStream := &relay.Observer{Stream: encrypted, Label: "本地服务器 → 玩家", Trace: rl.debug}
				s.manager.players.attachStreams(guest, &clientStream.Packets, &serverStream.Packets)
				s.manager.players.attachActivity(guest, &clientStream.LastActive, &serverStream.LastActive)
				s.manager.players.attachClient(guest, clientSync)
				err = relay.Pipe(playerCtx, clientStream, serverStream)
				if err != nil {
					rl.debug("转发结束：" + err.Error())
				}
				rl.debug(fmt.Sprintf("玩家连接 %s 结束（总耗时 %dms）", guest.id, time.Since(startedAt).Milliseconds()))
				player := encrypted.Player()
				switch {
				case encrypted.Joined():
					rl.event(fmt.Sprintf("玩家 %s 已离开服务器（在线 %s，上行 %d 包，下行 %d 包）",
						playerLabel(player.Name), shortDuration(time.Since(startedAt)),
						clientStream.PacketCount(), serverStream.PacketCount()))
				case player.Name != "":
					rl.event(fmt.Sprintf("玩家 %s 未完成登录，连接已断开（上行 %d 包，下行 %d 包）",
						playerLabel(player.Name), clientStream.PacketCount(), serverStream.PacketCount()))
				default:
					rl.event(fmt.Sprintf("玩家连接已断开（未完成登录，上行 %d 包，下行 %d 包）",
						clientStream.PacketCount(), serverStream.PacketCount()))
				}
				if err != nil && sessionCtx.Err() == nil &&
					!errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) && !errors.Is(err, context.Canceled) {
					rl.warn(fmt.Sprintf("玩家连接异常：%v", err))
				}
			}(client)
		}
	}()

	upstreamOnline := true
	var lastPerformance time.Time
	perfReports, perfFailures := 0, 0
	var perfLastLevel uint8
	perfLastErr := ""
	perfLogSince := time.Now()
	ticker := time.NewTicker(upstreamPingInterval)
	defer ticker.Stop()
	var refreshC <-chan time.Time
	if refreshEvery > 0 {
		refreshTicker := time.NewTicker(refreshEvery)
		defer refreshTicker.Stop()
		refreshC = refreshTicker.C
	}
	for {
		select {
		case <-ctx.Done():
			cancel()
			return ctx.Err()
		case <-host.Done():
			cancel()
			return host.Err()
		case err := <-acceptErrors:
			cancel()
			select {
			case <-host.Done():
				if hostErr := host.Err(); hostErr != nil {
					return hostErr
				}
			default:
			}
			return fmt.Errorf("WebRTC 信令断开: %w", err)
		case <-refreshC:
			if ctx.Err() != nil {
				cancel()
				return ctx.Err()
			}
			s.manager.updateRoom(index, func(status *RoomStatus) {
				status.Phase = "refreshing"
				status.NextRoomRefreshAt = ""
				status.RetryAt = ""
				status.ConnectedAt = ""
				status.LastError = ""
			})
			guests := s.disconnectRoomGuests(host, rl)
			rl.event(fmt.Sprintf("定时刷新：正在断开 %d 名玩家并重建房间号", guests))
			cancel()
			return errRoomRefresh
		case <-ticker.C:
			pingStarted := time.Now()
			version, pingErr := s.manager.ping(sessionCtx, profile)
			pingRTT := time.Since(pingStarted)
			online := pingErr == nil
			if online != upstreamOnline {
				if online {
					rl.event("上游服务器已恢复，房间继续在线")
				} else {
					rl.warn("上游服务器不可达，等待恢复")
				}
				upstreamOnline = online
			}
			s.manager.updateRoom(index, func(status *RoomStatus) {
				status.UpstreamOnline = online
				if online {
					status.UpstreamVersion = version
					status.Phase = "online"
					// Clear the offline guidance only when it came from this
					// upstream_offline phase; other errors keep their stage.
					if status.ErrorStage == ErrorStageUpstream {
						status.LastError = ""
						status.ErrorStage = ""
						status.ErrorHint = ""
					}
				} else {
					status.UpstreamVersion = ""
					status.Phase = "upstream_offline"
					status.LastError = "上游服务器不可达，等待恢复"
					status.ErrorStage = ErrorStageUpstream
					status.ErrorHint = roomErrorHints[ErrorStageUpstream]
				}
			})
			if stats != nil && time.Since(lastPerformance) >= performanceReportInterval {
				level := ownerPingLevel(pingErr, pingRTT)
				if err := stats.UpdatePerformance(level, mapPerfNoData); err != nil {
					perfFailures++
					perfLastErr = err.Error()
				} else {
					perfReports++
					perfLastLevel = level
				}
				if time.Since(perfLogSince) >= performanceReportLogInterval && (perfReports > 0 || perfFailures > 0) {
					line := fmt.Sprintf("已上报房间性能：过去 %s 成功 %d 次，失败 %d 次",
						performanceReportLogInterval, perfReports, perfFailures)
					if perfReports > 0 {
						line += fmt.Sprintf("；最近 ping 等级 %d（地图性能无数据）", perfLastLevel)
					}
					if perfFailures > 0 && perfLastErr != "" {
						line += "；最近失败：" + perfLastErr
					}
					rl.debug(line)
					perfReports, perfFailures, perfLastErr = 0, 0, ""
					perfLogSince = time.Now()
				}
				s.manager.updateRoom(index, func(status *RoomStatus) {
					status.OwnerPing = level
					status.PerfLv = mapPerfNoData
				})
				lastPerformance = time.Now()
			}
		}
	}
}
