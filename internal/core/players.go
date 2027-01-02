package core

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emuyx/cubedock/internal/bridge"
	"github.com/emuyx/cubedock/internal/netease"
	"github.com/emuyx/cubedock/internal/relay"
)

// PlayerState is the lifecycle stage of one relayed guest connection.
type PlayerState string

const (
	PlayerConnecting     PlayerState = "connecting"
	PlayerAuthenticating PlayerState = "authenticating"
	PlayerJoined         PlayerState = "joined"
	PlayerLoginFailed    PlayerState = "login_failed"
	PlayerKicked         PlayerState = "kicked"
)

// PlayerStatus is the console-visible snapshot of one live guest. NetEase UIDs
// are intentionally not exposed.
type PlayerStatus struct {
	ID            string      `json:"id"`
	Name          string      `json:"name,omitempty"`
	Room          int         `json:"room"` // 1-based room number, matching the console
	RoomID        uint32      `json:"room_id,omitempty"`
	Account       string      `json:"account,omitempty"`
	RoomPlayerID  uint32      `json:"room_player_id,omitempty"`
	UID           string      `json:"uid,omitempty"`
	AvatarURL     string      `json:"avatar_url,omitempty"`
	State         PlayerState `json:"state"`
	StartedAt     string      `json:"started_at"`
	JoinedAt      string      `json:"joined_at,omitempty"`
	UptimeSeconds int64       `json:"uptime_seconds"`
	UpPackets     uint64      `json:"up_packets"`
	DownPackets   uint64      `json:"down_packets"`
	// Observation snapshot (S1), read-only from the Login ClientData subset.
	DeviceOS      string `json:"device_os,omitempty"`
	DeviceModel   string `json:"device_model,omitempty"`
	ClientVersion string `json:"client_version,omitempty"`
	DeviceHash    string `json:"device_hash,omitempty"`
	// IdleSeconds is the time since the last relayed packet (either direction).
	IdleSeconds int64 `json:"idle_seconds,omitempty"`
	// EndpointKind is the selected ICE candidate type (host/srflx/prflx), a
	// "<type>-fallback" when no candidate was selected, or "relay" for a TURN
	// relayed connection.
	EndpointKind string `json:"endpoint_kind,omitempty"`
}

type livePlayer struct {
	id          string
	roomIndex   int
	roomID      uint32
	account     string
	tanPlayerID uint32
	startedAt   time.Time
	cancel      context.CancelFunc

	name     string
	state    PlayerState
	joinedAt time.Time

	deviceOS      string
	deviceModel   string
	clientVersion string
	deviceHash    string
	endpointKind  string

	up     *atomic.Uint64
	down   *atomic.Uint64
	client *relay.SyncStream
	// upActive/downActive are the relay observers' last-packet timestamps.
	upActive   *atomic.Int64
	downActive *atomic.Int64
}

type playerRegistry struct {
	mu      sync.RWMutex
	nextID  uint64
	players map[string]*livePlayer
}

func (r *playerRegistry) register(roomIndex int, roomID uint32, account string, cancel context.CancelFunc, tanPlayerIDs ...uint32) *livePlayer {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.players == nil {
		r.players = make(map[string]*livePlayer)
	}
	r.nextID++
	player := &livePlayer{
		id:        fmt.Sprintf("p%d", r.nextID),
		roomIndex: roomIndex,
		roomID:    roomID,
		account:   account,
		startedAt: time.Now(),
		cancel:    cancel,
		state:     PlayerConnecting,
	}
	if len(tanPlayerIDs) > 0 {
		player.tanPlayerID = tanPlayerIDs[0]
	}
	r.players[player.id] = player
	return player
}

func (r *playerRegistry) unregister(player *livePlayer) {
	if player == nil {
		return
	}
	r.mu.Lock()
	if current, ok := r.players[player.id]; ok && current == player {
		delete(r.players, player.id)
	}
	r.mu.Unlock()
}

func (r *playerRegistry) attachStreams(player *livePlayer, up, down *atomic.Uint64) {
	r.mu.Lock()
	if current, ok := r.players[player.id]; ok && current == player {
		player.up, player.down = up, down
	}
	r.mu.Unlock()
}

func (r *playerRegistry) attachClient(player *livePlayer, client *relay.SyncStream) {
	r.mu.Lock()
	if current, ok := r.players[player.id]; ok && current == player {
		player.client = client
	}
	r.mu.Unlock()
}

// attachActivity records the relay observers' last-packet timestamps so the
// snapshot can report idle time (S1).
func (r *playerRegistry) attachActivity(player *livePlayer, up, down *atomic.Int64) {
	r.mu.Lock()
	if current, ok := r.players[player.id]; ok && current == player {
		player.upActive, player.downActive = up, down
	}
	r.mu.Unlock()
}

// noteLoginMeta records the read-only Login ClientData subset (S1).
func (r *playerRegistry) noteLoginMeta(player *livePlayer, info bridge.PlayerInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.currentLocked(player) || player.state == PlayerKicked {
		return
	}
	if info.DeviceOS != "" {
		player.deviceOS = info.DeviceOS
	}
	if info.DeviceModel != "" {
		player.deviceModel = info.DeviceModel
	}
	if info.ClientVersion != "" {
		player.clientVersion = info.ClientVersion
	}
	if info.DeviceHash != "" {
		player.deviceHash = info.DeviceHash
	}
}

// noteEndpointKind records how the player's NetherNet connection reached us
// (direct ICE candidate type or relay) for the observation snapshot (S1).
func (r *playerRegistry) noteEndpointKind(player *livePlayer, kind string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.currentLocked(player) || player.state == PlayerKicked {
		return
	}
	player.endpointKind = kind
}

func (r *playerRegistry) noteLogin(player *livePlayer, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.currentLocked(player) || player.state == PlayerKicked {
		return
	}
	if name != "" {
		player.name = name
	}
	if player.state == PlayerConnecting {
		player.state = PlayerAuthenticating
	}
}

// noteLoginUID fills the TanLobby player ID from the Bedrock login identity
// when the transfer node never delivered NEW_GUEST. The real NEW_GUEST player
// ID matches the raw login UID (2026-12-07 real account); the low 31 bits are
// only used for friend/chat matching and whitelists.
func (r *playerRegistry) noteLoginUID(player *livePlayer, uid string) (uint32, bool) {
	value, err := strconv.ParseUint(strings.TrimSpace(uid), 10, 64)
	if err != nil || value == 0 {
		return 0, false
	}
	playerID := uint32(value)
	if playerID == 0 {
		return 0, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.currentLocked(player) || player.state == PlayerKicked {
		return 0, false
	}
	if player.tanPlayerID != 0 {
		return player.tanPlayerID, false
	}
	player.tanPlayerID = playerID
	return playerID, true
}

func (r *playerRegistry) notePlayStatus(player *livePlayer, status int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.currentLocked(player) || player.state == PlayerKicked {
		return
	}
	if status == 0 {
		player.state = PlayerJoined
		if player.joinedAt.IsZero() {
			player.joinedAt = time.Now()
		}
		return
	}
	player.state = PlayerLoginFailed
}

func (r *playerRegistry) currentLocked(player *livePlayer) bool {
	current, ok := r.players[player.id]
	return ok && current == player
}

// canonicalUID returns the room player ID (the NetEase UID the console shows
// and the public-profile lookup uses) once known, falling back to the login
// uid claim. History entries are keyed by this value so the login hook and the
// member-directory backfill share one key.
func (r *playerRegistry) canonicalUID(player *livePlayer, loginUID string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if player.tanPlayerID != 0 {
		return strconv.FormatUint(uint64(player.tanPlayerID), 10)
	}
	return strings.TrimSpace(loginUID)
}

func (r *playerRegistry) list() []PlayerStatus {
	now := time.Now()

	r.mu.RLock()
	entries := make([]*livePlayer, 0, len(r.players))
	for _, player := range r.players {
		entries = append(entries, player)
	}
	out := make([]PlayerStatus, 0, len(entries))
	for _, player := range entries {
		out = append(out, playerStatus(player, now))
	}
	r.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].Room != out[j].Room {
			return out[i].Room < out[j].Room
		}
		if out[i].StartedAt != out[j].StartedAt {
			return out[i].StartedAt < out[j].StartedAt
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func playerStatus(player *livePlayer, now time.Time) PlayerStatus {
	status := PlayerStatus{
		ID:           player.id,
		Name:         player.name,
		Room:         player.roomIndex + 1,
		RoomID:       player.roomID,
		Account:      player.account,
		RoomPlayerID: player.tanPlayerID,
		State:        player.state,
		StartedAt:    player.startedAt.Format(time.RFC3339),
	}
	if player.tanPlayerID != 0 {
		status.UID = strconv.FormatUint(uint64(player.tanPlayerID), 10)
	}
	if !player.joinedAt.IsZero() {
		status.JoinedAt = player.joinedAt.Format(time.RFC3339)
	}
	if uptime := now.Sub(player.startedAt); uptime > 0 {
		status.UptimeSeconds = int64(uptime.Seconds())
	}
	if player.up != nil {
		status.UpPackets = player.up.Load()
	}
	if player.down != nil {
		status.DownPackets = player.down.Load()
	}
	status.DeviceOS = player.deviceOS
	status.DeviceModel = player.deviceModel
	status.ClientVersion = player.clientVersion
	status.DeviceHash = player.deviceHash
	status.EndpointKind = player.endpointKind
	if last := latestActivity(player.upActive, player.downActive); last > 0 {
		if idle := now.Sub(time.Unix(0, last)); idle > 0 {
			status.IdleSeconds = int64(idle.Seconds())
		}
	}
	return status
}

// latestActivity returns the newest Unix-nano packet timestamp among the given
// relay streams (zero when none has seen a packet yet).
func latestActivity(streams ...*atomic.Int64) int64 {
	latest := int64(0)
	for _, stream := range streams {
		if stream == nil {
			continue
		}
		if value := stream.Load(); value > latest {
			latest = value
		}
	}
	return latest
}

func (r *playerRegistry) resolveLocked(target string) (*livePlayer, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, fmt.Errorf("请指定玩家 ID 或名称")
	}
	if isPlayerID(target) {
		player := r.players[strings.ToLower(target)]
		if player == nil {
			return nil, fmt.Errorf("未找到玩家 %s", target)
		}
		return player, nil
	}
	var matches []*livePlayer
	for _, candidate := range r.players {
		if candidate.name != "" && strings.EqualFold(candidate.name, target) {
			matches = append(matches, candidate)
		}
	}
	switch len(matches) {
	case 0:
		return nil, fmt.Errorf("未找到玩家 %s", target)
	case 1:
		return matches[0], nil
	default:
		sort.Slice(matches, func(i, j int) bool {
			if matches[i].roomIndex != matches[j].roomIndex {
				return matches[i].roomIndex < matches[j].roomIndex
			}
			return matches[i].id < matches[j].id
		})
		candidates := make([]string, 0, len(matches))
		for _, match := range matches {
			candidates = append(candidates, fmt.Sprintf("%s@房间 %d", match.id, match.roomIndex+1))
		}
		return nil, fmt.Errorf("多个玩家匹配 %q，请使用玩家 ID：%s",
			target, strings.Join(candidates, "、"))
	}
}

// kick resolves target by canonical ID or exact case-insensitive name. The
// returned cancel func must be invoked after the registry lock is released.
// addFriendTarget resolves a player by ID or name and verifies it belongs to
// the requested room.
func (r *playerRegistry) addFriendTarget(index int, target string) (*livePlayer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	player, err := r.resolveLocked(target)
	if err != nil {
		return nil, err
	}
	if player.roomIndex != index {
		return nil, fmt.Errorf("该玩家不属于当前房间")
	}
	return player, nil
}

func (r *playerRegistry) kick(target string) (PlayerStatus, context.CancelFunc, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	player, err := r.resolveLocked(target)
	if err != nil {
		return PlayerStatus{}, nil, err
	}
	if player.state == PlayerKicked {
		return PlayerStatus{}, nil, fmt.Errorf("玩家 %s 正在断开", player.id)
	}
	player.state = PlayerKicked
	return playerStatus(player, time.Now()), player.cancel, nil
}

// roomKickTarget resolves a player that has a TanLobby player ID. The caller
// sends the kick on the room control connection before marking the state.
func (r *playerRegistry) roomKickTarget(target string) (*livePlayer, PlayerStatus, context.CancelFunc, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	player, err := r.resolveLocked(target)
	if err != nil {
		return nil, PlayerStatus{}, nil, err
	}
	if player.state == PlayerKicked {
		return nil, PlayerStatus{}, nil, fmt.Errorf("玩家 %s 正在断开", player.id)
	}
	if player.tanPlayerID == 0 {
		return nil, PlayerStatus{}, nil, fmt.Errorf("玩家 %s 还没有房间玩家 ID", player.id)
	}
	return player, playerStatus(player, time.Now()), player.cancel, nil
}

// markRoomKicked records a successful TanLobby kick request.
func (r *playerRegistry) markRoomKicked(player *livePlayer) (PlayerStatus, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.currentLocked(player) {
		return PlayerStatus{}, fmt.Errorf("玩家连接已结束")
	}
	player.state = PlayerKicked
	return playerStatus(player, time.Now()), nil
}

// cancelByTanID closes the local World connection for a TanLobby player ID.
func (r *playerRegistry) cancelByTanID(tanPlayerID uint32) context.CancelFunc {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, player := range r.players {
		if player.tanPlayerID != tanPlayerID {
			continue
		}
		if player.state == PlayerKicked {
			return nil
		}
		player.state = PlayerKicked
		return player.cancel
	}
	return nil
}

// transferTarget resolves a joined player and returns the client stream. The
// caller writes the Transfer batch after the registry lock is released.
func (r *playerRegistry) transferTarget(target string) (PlayerStatus, *relay.SyncStream, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	player, err := r.resolveLocked(target)
	if err != nil {
		return PlayerStatus{}, nil, err
	}
	if player.state != PlayerJoined {
		return PlayerStatus{}, nil, fmt.Errorf("玩家 %s 尚未完成登录（%s）",
			player.id, playerStateLabel(player.state))
	}
	if player.client == nil {
		return PlayerStatus{}, nil, fmt.Errorf("玩家 %s 的客户端连接不可用", player.id)
	}
	return playerStatus(player, time.Now()), player.client, nil
}

func isPlayerID(target string) bool {
	lower := strings.ToLower(target)
	if len(lower) < 2 || lower[0] != 'p' {
		return false
	}
	for _, r := range lower[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ListPlayers returns a snapshot of guests relayed by every room.
func (m *Manager) ListPlayers() []PlayerStatus {
	players := m.players.list()
	byRoom := make(map[int][]uint32)
	for _, player := range players {
		if player.RoomPlayerID != 0 {
			index := player.Room - 1
			byRoom[index] = append(byRoom[index], player.RoomPlayerID)
		}
	}
	cached := make(map[int]map[uint32]netease.PublicProfile, len(byRoom))
	for index, ids := range byRoom {
		profiles, missing, lookup, seq := m.members.Snapshot(index, ids)
		cached[index] = profiles
		if len(missing) > 0 && lookup != nil {
			go m.members.Fetch(index, seq, lookup, missing, func(message string) {
				m.trace("玩家资料", message)
			})
		}
	}
	for position := range players {
		profile, ok := cached[players[position].Room-1][players[position].RoomPlayerID]
		if !ok {
			continue
		}
		if players[position].Name == "" && profile.Name != "" {
			players[position].Name = profile.Name
		}
		if profile.UID != "" {
			players[position].UID = profile.UID
		}
		if profile.AvatarURL != "" {
			players[position].AvatarURL = profile.AvatarURL
		}
		if profile.Name != "" && players[position].UID != "" {
			m.recordPlayerHistoryName(players[position].UID, profile.Name)
		}
	}
	return players
}

// AddFriendFromRoom sends a NetEase friend request from the room owner to one
// player currently registered in that room.
func (m *Manager) AddFriendFromRoom(ctx context.Context, index int, target string) (PlayerStatus, error) {
	player, err := m.players.addFriendTarget(index, target)
	if err != nil {
		return PlayerStatus{}, err
	}
	if err := m.addFriendToTanPlayer(ctx, index, player.tanPlayerID, firstNonEmpty(player.name, player.id)); err != nil {
		return PlayerStatus{}, err
	}
	return playerStatus(player, time.Now()), nil
}

// AddFriendToRoomMember sends a friend request to a TanLobby room member that
// has not (or not yet) appeared in the relay player registry. TanLobby player
// IDs are PE UIDs even when the public profile lookup has not completed.
func (m *Manager) AddFriendToRoomMember(ctx context.Context, index int, roomPlayerID uint32) error {
	if roomPlayerID == 0 {
		return fmt.Errorf("房间玩家 ID 无效")
	}
	m.mu.Lock()
	host := m.rooms.hosts[index]
	m.mu.Unlock()
	if host == nil {
		return fmt.Errorf("房间控制连接不可用，请确认房间在线")
	}
	found := false
	for _, member := range host.RoomMembers() {
		if member.PlayerID == roomPlayerID {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("该玩家不在当前网易房间中")
	}
	return m.addFriendToTanPlayer(ctx, index, roomPlayerID, fmt.Sprintf("房间玩家 %d", roomPlayerID))
}

// addFriendToTanPlayer sends the request through the room owner's social
// session. The friend/account API uses the PC namespace on PC clients, which
// is the PE UID with bit 31 set; fall back to the raw value for PE-only
// accounts.
func (m *Manager) addFriendToTanPlayer(ctx context.Context, index int, tanPlayerID uint32, label string) error {
	if tanPlayerID == 0 {
		return fmt.Errorf("该玩家还没有网易 UID，暂时不能添加好友")
	}
	social, _, _, err := m.roomSocial(index)
	if err != nil {
		return err
	}
	m.mu.Lock()
	account := accountRecord{}
	if index >= 0 && index < len(m.accounts) {
		account = m.accounts[index]
	}
	m.mu.Unlock()
	comment := firstNonEmpty(account.Name, account.Label, account.Email, "CubeDock")
	if label == "" {
		label = fmt.Sprintf("UID %d", tanPlayerID)
	}
	raw := uint64(tanPlayerID)
	friendUID := raw
	if raw <= 0x7fffffff {
		friendUID = raw | 0x80000000
	}
	err = social.AddFriend(ctx, friendUID, comment)
	if err != nil && friendUID != raw {
		err = social.AddFriend(ctx, raw, comment)
	}
	if err != nil {
		m.warn("社交", fmt.Sprintf("房间 %d 向 %s 发送好友申请失败：%s", index+1, label, err.Error()))
		return err
	}
	m.emit("社交", fmt.Sprintf("房间 %d 已向 %s（UID %d）发送好友申请", index+1, label, tanPlayerID))
	return nil
}

// RoomKickPlayer asks the NetEase room control node to remove one guest. It
// only works while the owning room is online and has assigned a TanLobby ID.
func (m *Manager) RoomKickPlayer(target string) (PlayerStatus, error) {
	player, status, cancel, err := m.players.roomKickTarget(target)
	if err != nil {
		return PlayerStatus{}, err
	}
	index := status.Room - 1
	m.mu.Lock()
	host := m.rooms.hosts[index]
	m.mu.Unlock()
	if host == nil {
		return PlayerStatus{}, fmt.Errorf("房间控制连接不可用，请确认房间在线")
	}
	if err := host.KickPlayer(status.RoomPlayerID); err != nil {
		return PlayerStatus{}, err
	}
	// The TanLobby control node may process the removal asynchronously. Close
	// the local NetherNet path too so the kick takes effect immediately; the
	// guest is free to rejoin unless the room itself restricts entry.
	if cancel != nil {
		cancel()
	}
	status, err = m.players.markRoomKicked(player)
	if err != nil {
		return PlayerStatus{}, err
	}
	m.emit("控制台", fmt.Sprintf("管理员已请求房间踢出玩家 %s（%s，房间 %d，房间玩家 ID %d）",
		playerLabel(status.Name), status.ID, status.Room, status.RoomPlayerID))
	return status, nil
}

// KickPlayer disconnects one guest by ID or exact name. The actual teardown is
// asynchronous; a second kick sees the intermediate "kicked" state.
func (m *Manager) KickPlayer(target string) (PlayerStatus, error) {
	status, cancel, err := m.players.kick(target)
	if err != nil {
		return PlayerStatus{}, err
	}
	if cancel != nil {
		cancel()
	}
	m.emit("控制台", fmt.Sprintf("管理员已断开玩家 %s（%s，房间 %d）",
		playerLabel(status.Name), status.ID, status.Room))
	return status, nil
}
