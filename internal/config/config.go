// Package config loads CubeDock's non-secret settings.
//
// A Config holds installation-wide settings plus one or more named room/server
// profiles. Every NetEase account selects one profile, so different accounts can
// host rooms against different upstream servers with different room settings.
package config

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/emuyx/cubedock/internal/fileutil"
)

const (
	// ConnectionProxy relays every player's game traffic through CubeDock.
	ConnectionProxy = "proxy"
	// ConnectionTransfer uses the bundled limbo helper: StartGame + empty chunks,
	// then Transfer to the configured upstream after horizontal movement.
	ConnectionTransfer = "transfer"

	// DefaultProfileID is the stable ID used by migrated installations and as
	// the fallback for accounts that do not select a profile.
	DefaultProfileID = "default"
	// DefaultProfileName is the display name of the migrated profile.
	DefaultProfileName = "默认配置"

	maxProfiles = 32

	// DefaultReadyBroadcastSeconds is the SAY_READY re-announce interval. The
	// lobby does not retain room readiness, so a newly joined client has to
	// wait for the next broadcast; 2s was verified on a real client.
	DefaultReadyBroadcastSeconds = 2

	// Room privacy as sent on the TanLobby wire. The official UI uses the
	// inverse order (0 invited, 1 friends, 2 everyone); see Profile.Privacy.
	PrivacyEveryone uint8 = 0
	PrivacyFriends  uint8 = 1
	PrivacyInvited  uint8 = 2

	// Platform bits OR'ed into the create-room privacy byte. CubeDock is a PE
	// client, so only ONLY_PE is ever set.
	PlatformOnlyPE uint8 = 16
	PlatformOnlyPC uint8 = 32
)

var profileIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// RoomTags is the profile's NetEase room-tag list. It marshals as a JSON array
// of numbers; older configs stored the []uint8 field as a base64 string, which
// UnmarshalJSON still accepts so existing files migrate on the next save.
type RoomTags []uint8

func (t RoomTags) MarshalJSON() ([]byte, error) {
	if t == nil {
		return []byte("null"), nil
	}
	out := make([]int, len(t))
	for index, tag := range t {
		out[index] = int(tag)
	}
	return json.Marshal(out)
}

func (t *RoomTags) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*t = nil
		return nil
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var values []uint8
		if err := json.Unmarshal(trimmed, &values); err != nil {
			return err
		}
		*t = values
		return nil
	}
	var encoded string
	if err := json.Unmarshal(trimmed, &encoded); err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("房间标签格式无效: %w", err)
	}
	*t = append((*t)[:0], raw...)
	return nil
}

// ItemIDs is the room's component list. It marshals as a JSON array of strings
// so 19-digit NetEase ids keep their precision in the WebUI (JavaScript numbers
// are doubles); older numeric arrays are still accepted on load.
type ItemIDs []uint64

func (ids ItemIDs) MarshalJSON() ([]byte, error) {
	if ids == nil {
		return []byte("null"), nil
	}
	out := make([]string, len(ids))
	for index, id := range ids {
		out[index] = strconv.FormatUint(id, 10)
	}
	return json.Marshal(out)
}

func (ids *ItemIDs) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		*ids = nil
		return nil
	}
	var values []json.RawMessage
	if err := json.Unmarshal(trimmed, &values); err != nil {
		return err
	}
	out := make(ItemIDs, 0, len(values))
	for _, raw := range values {
		text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
		parsed, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			return fmt.Errorf("组件 ID 无效: %s", text)
		}
		if parsed == 0 {
			continue
		}
		out = append(out, parsed)
	}
	*ids = out
	return nil
}

// normalizeItemIDs drops zero/duplicate ids and caps the list at eight.
func normalizeItemIDs(ids ItemIDs) (ItemIDs, bool) {
	if len(ids) == 0 {
		return ids, false
	}
	out := make(ItemIDs, 0, len(ids))
	seen := make(map[uint64]bool, len(ids))
	changed := false
	for _, id := range ids {
		if id == 0 || seen[id] {
			changed = true
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) > 8 {
		out = out[:8]
		changed = true
	}
	if !changed {
		return ids, false
	}
	return out, true
}

// TransferTarget is one selectable destination in the transfer-mode limbo
// menu (S3). Address is host:port; Note is optional display text.
type TransferTarget struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Note    string `json:"note,omitempty"`
}

// MaxTransferTargets bounds the limbo transfer menu entries.
const MaxTransferTargets = 8

// Profile is one named set of upstream, limbo and room settings.
type Profile struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ConnectionMode string `json:"connection_mode"`
	Upstream       string `json:"upstream"`
	// ProxyProtocolV2 prepends a HAProxy PROXY v2 header to proxy-mode
	// upstream connections so the server sees the player's address. It is
	// ignored in transfer mode, where the client connects directly.
	ProxyProtocolV2    bool   `json:"proxy_protocol_v2,omitempty"`
	LimboUpstream      string `json:"limbo_upstream"`
	LimboPacksDir      string `json:"limbo_packs_dir,omitempty"`
	LimboAutoPullPacks bool   `json:"limbo_auto_pull_packs"`
	LimboFormTitle     string `json:"limbo_form_title,omitempty"`
	LimboFormContent   string `json:"limbo_form_content,omitempty"`
	LimboFormButton    string `json:"limbo_form_button,omitempty"`
	LobbyProtocolID    uint8  `json:"lobby_protocol_id"`
	// LobbyPlatform optionally appends the TanLobby login platform byte:
	// 0 omits it (legacy verified shape), 1 = PC, 2 = PE. CubeDock is a PE
	// client, so 2 is the useful value when the byte is needed.
	LobbyPlatform uint8 `json:"lobby_platform,omitempty"`
	// AutoTransfer skips the limbo form and sends the Transfer packet right
	// after the client has spawned. Nil keeps the default (true: no form);
	// set false to show the legacy clickable form.
	AutoTransfer *bool `json:"auto_transfer,omitempty"`
	// TransferTargets turns the transfer-mode limbo form into a selection
	// menu (S3): two or more targets give every target a button (disconnect
	// stays last); empty keeps the single-button form transferring to
	// Upstream, and a single target keeps that form but transfers to that
	// target. AutoTransfer=true still transfers to Upstream directly and
	// ignores the menu.
	TransferTargets []TransferTarget `json:"transfer_targets,omitempty"`
	RoomName        string           `json:"room_name"`
	RoomGameVersion string           `json:"room_game_version"`
	RoomPassword    string           `json:"room_password"`
	RoomTags        RoomTags         `json:"room_tags,omitempty"`
	// ItemIDs is the room's component list. It is written to
	// TanCreateRoomRequest.ItemIDs when the room is created so the lobby card
	// shows the components. Clients may download them, but NetEase does not
	// load these room-card components; only backend resource packs load.
	// Ownership is not required; at most eight ids. Empty keeps the room free
	// of components.
	ItemIDs    ItemIDs `json:"item_ids,omitempty"`
	MinLevel   uint32  `json:"min_level"`
	MaxPlayers int     `json:"max_players"`
	// Privacy is the TanLobby room visibility: 0 everyone, 1 friends,
	// 2 invited only. Nil derives the legacy FriendsOnly flag.
	Privacy *uint8 `json:"privacy,omitempty"`
	// DisallowPC sets the ONLY_PE platform bit when the room is created.
	DisallowPC bool `json:"disallow_pc,omitempty"`
	// FriendsOnly is the legacy two-state room visibility. New writes keep it
	// in sync with Privacy; old configs still drive Privacy when it is nil.
	FriendsOnly       bool `json:"friends_only"`
	AutoAcceptFriends bool `json:"auto_accept_friends"`
	AllowPvP          bool `json:"allow_pvp"`
	RetrySeconds      int  `json:"retry_seconds"`
	// PlayerAuth is the room's default member permission: 0 visitor,
	// 1 member, 2 admin. Nil keeps the verified default (1) for configs
	// written before this field existed.
	PlayerAuth *uint32 `json:"player_auth,omitempty"`
	// GameType is the lobby game-mode marker: 0 survival, 1 creative,
	// 2 adventure. TanLobby only accepts it when the room is created.
	GameType uint8 `json:"game_type,omitempty"`
	// ReadyBroadcastSeconds overrides the installation-wide SAY_READY
	// interval for this profile. 0 inherits the global setting.
	ReadyBroadcastSeconds int `json:"ready_broadcast_seconds,omitempty"`
	// RoomRefreshMinutes rebuilds the room (and therefore requests a new
	// TanLobby room ID) this many minutes after it comes online. 0 disables
	// the refresh. Guests are disconnected before the room is recreated.
	RoomRefreshMinutes int `json:"room_refresh_minutes,omitempty"`
}

// EffectivePlayerAuth returns the default member permission, preserving the
// pre-field behaviour (1) when the profile does not set it.
func (p Profile) EffectivePlayerAuth() uint32 {
	if p.PlayerAuth == nil {
		return 1
	}
	return *p.PlayerAuth
}

// EffectiveAutoTransfer returns whether the limbo form is skipped. The default
// is true so transfer-mode players join the target server without an extra
// click; set AutoTransfer to false to show the legacy form.
func (p Profile) EffectiveAutoTransfer() bool {
	if p.AutoTransfer == nil {
		return true
	}
	return *p.AutoTransfer
}

// Config is the persisted non-secret configuration. Account credentials and
// device keys live in separately protected files.
type Config struct {
	Profiles  []Profile `json:"profiles"`
	LimboPath string    `json:"limbo_path,omitempty"`
	AutoStart bool      `json:"auto_start"`
	WebPort   int       `json:"web_port"`
	// LanAccess exposes the HTTP console on all interfaces (0.0.0.0) and
	// accepts LAN addresses in the Host header. It is off by default: the
	// console is plain HTTP, so it stays loopback-only unless the operator
	// explicitly opts in. Changing it requires a restart.
	LanAccess        bool `json:"lan_access,omitempty"`
	Debug            bool `json:"debug"`
	KeepAlive        bool `json:"keep_alive"`
	KeepAliveMinutes int  `json:"keep_alive_minutes,omitempty"`
	// KeepOnline keeps the account's chat/presence connection alive while a
	// room is running. Nil means enabled, so older configs stay online.
	KeepOnline *bool `json:"keep_online,omitempty"`
	// PlayerHistory records the local player history directory
	// (player-history.json: nicknames, best-effort IPs, device digests). Nil
	// means enabled so older configs keep recording; disable to stop collecting.
	PlayerHistory *bool `json:"player_history,omitempty"`
	// TransferStatusFilter enables the official status==3 filter when choosing
	// a TanLobby transfer node. It is opt-in because the existing dockerB
	// preference is the real-device verified behavior.
	TransferStatusFilter bool `json:"transfer_status_filter,omitempty"`
	// ReadyBroadcastSeconds is how often the owner re-announces server
	// readiness (SAY_READY) while a room is online. The lobby only shows a room
	// as joinable after a recent SAY_READY and does not retain that state for
	// clients that join later, so every node uses the same short interval.
	// Real-device testing showed 2 seconds keeps the join button responsive;
	// 1–300 is configurable for debugging.
	ReadyBroadcastSeconds int `json:"ready_broadcast_seconds,omitempty"`
}

// KeepOnlineEnabled reports whether the chat/presence connection should stay
// up. A missing value defaults to true.
func (c Config) KeepOnlineEnabled() bool {
	return c.KeepOnline == nil || *c.KeepOnline
}

// PlayerHistoryEnabled reports whether the local player history directory
// records players. A missing value defaults to true.
func (c Config) PlayerHistoryEnabled() bool {
	return c.PlayerHistory == nil || *c.PlayerHistory
}

func boolPointer(value bool) *bool { return &value }

func uint32Pointer(value uint32) *uint32 { return &value }

func uint8Pointer(value uint8) *uint8 { return &value }

// EffectivePrivacy returns the room visibility, mapping the legacy FriendsOnly
// flag when the profile predates the three-state field.
func (p Profile) EffectivePrivacy() uint8 {
	if p.Privacy != nil {
		return *p.Privacy
	}
	if p.FriendsOnly {
		return PrivacyFriends
	}
	return PrivacyEveryone
}

// EffectiveAllowPC reports whether PC players may join. Older profiles allow
// them; only an explicit DisallowPC sets the ONLY_PE platform bit.
func (p Profile) EffectiveAllowPC() bool {
	return !p.DisallowPC
}

// DefaultProfile returns the profile used by a fresh installation.
func DefaultProfile() Profile {
	return Profile{
		ID:                 DefaultProfileID,
		Name:               DefaultProfileName,
		ConnectionMode:     ConnectionProxy,
		Upstream:           "127.0.0.1:19132",
		LimboUpstream:      "127.0.0.1:19133",
		LimboAutoPullPacks: true,
		LimboFormTitle:     "CubeDock Limbo",
		LimboFormContent:   "点击下方按钮进入服务器。",
		LimboFormButton:    "进入服务器",
		LobbyProtocolID:    43,
		RoomName:           "来和我一起玩吧！",
		RoomGameVersion:    "1.21.130.0",
		MaxPlayers:         10,
		AutoAcceptFriends:  true,
		AllowPvP:           true,
		RetrySeconds:       10,
		PlayerAuth:         uint32Pointer(1),
	}
}

// Defaults returns a usable configuration for a fresh data directory.
func Defaults() Config {
	return Config{
		Profiles:              []Profile{DefaultProfile()},
		WebPort:               18321,
		KeepAlive:             true,
		KeepAliveMinutes:      30,
		KeepOnline:            boolPointer(true),
		PlayerHistory:         boolPointer(true),
		ReadyBroadcastSeconds: DefaultReadyBroadcastSeconds,
	}
}

// Normalize fills fields that older or hand-written files may omit. It reports
// whether anything changed.
func (p *Profile) Normalize(index int) bool {
	changed := false
	if strings.TrimSpace(p.ID) == "" {
		p.ID = fmt.Sprintf("profile-%d", index+1)
		changed = true
	}
	if strings.TrimSpace(p.Name) == "" {
		p.Name = fmt.Sprintf("配置方案 %d", index+1)
		changed = true
	}
	if p.ConnectionMode == "" {
		p.ConnectionMode = ConnectionProxy
		changed = true
	}
	if strings.TrimSpace(p.Upstream) == "" {
		p.Upstream = "127.0.0.1:19132"
		changed = true
	}
	if strings.TrimSpace(p.LimboUpstream) == "" {
		p.LimboUpstream = fmt.Sprintf("127.0.0.1:%d", 19133+index)
		changed = true
	}
	if p.LobbyProtocolID == 0 {
		p.LobbyProtocolID = 43
		changed = true
	}
	if p.LobbyPlatform > 2 {
		p.LobbyPlatform = 0
		changed = true
	}
	if strings.TrimSpace(p.RoomName) == "" {
		p.RoomName = "来和我一起玩吧！"
		changed = true
	}
	if strings.TrimSpace(p.RoomGameVersion) == "" {
		p.RoomGameVersion = "1.21.130.0"
		changed = true
	}
	if p.MaxPlayers == 0 {
		p.MaxPlayers = 10
		changed = true
	}
	// NetEase grants at most ten slots; old builds allowed requesting forty.
	if p.MaxPlayers > 10 && p.MaxPlayers <= 40 {
		p.MaxPlayers = 10
		changed = true
	}
	if p.RetrySeconds == 0 {
		p.RetrySeconds = 10
		changed = true
	}
	// The official room UI allows at most two tags; older builds accepted
	// three and could not display the third.
	if len(p.RoomTags) > 2 {
		p.RoomTags = p.RoomTags[:2]
		changed = true
	}
	if normalized, adjusted := normalizeItemIDs(p.ItemIDs); adjusted {
		p.ItemIDs = normalized
		changed = true
	}
	if p.PlayerAuth != nil && *p.PlayerAuth > 2 {
		p.PlayerAuth = uint32Pointer(2)
		changed = true
	}
	if p.Privacy != nil {
		if *p.Privacy > PrivacyInvited {
			p.Privacy = uint8Pointer(PrivacyInvited)
			changed = true
		}
		// Keep the legacy flag in sync for consoles and code paths that still
		// read it.
		if p.FriendsOnly != (*p.Privacy != PrivacyEveryone) {
			p.FriendsOnly = *p.Privacy != PrivacyEveryone
			changed = true
		}
	}
	if p.GameType > 2 {
		p.GameType = 0
		changed = true
	}
	if p.ReadyBroadcastSeconds < 0 {
		p.ReadyBroadcastSeconds = 0
		changed = true
	}
	if p.ReadyBroadcastSeconds > 300 {
		p.ReadyBroadcastSeconds = 300
		changed = true
	}
	if p.RoomRefreshMinutes < 0 {
		p.RoomRefreshMinutes = 0
		changed = true
	}
	if p.RoomRefreshMinutes > 1440 {
		p.RoomRefreshMinutes = 1440
		changed = true
	}
	if strings.TrimSpace(p.LimboFormTitle) == "" {
		p.LimboFormTitle = "CubeDock Limbo"
		changed = true
	}
	if strings.TrimSpace(p.LimboFormContent) == "" {
		p.LimboFormContent = "点击下方按钮进入服务器。"
		changed = true
	}
	if strings.TrimSpace(p.LimboFormButton) == "" {
		p.LimboFormButton = "进入服务器"
		changed = true
	}
	if normalized, adjusted := normalizeTransferTargets(p.TransferTargets); adjusted {
		p.TransferTargets = normalized
		changed = true
	}
	return changed
}

// normalizeTransferTargets trims each target and caps the list at
// MaxTransferTargets. Invalid entries are left for Validate to reject.
func normalizeTransferTargets(targets []TransferTarget) ([]TransferTarget, bool) {
	if len(targets) == 0 {
		return nil, false
	}
	changed := false
	out := make([]TransferTarget, 0, len(targets))
	for _, target := range targets {
		name := strings.TrimSpace(target.Name)
		address := strings.TrimSpace(target.Address)
		note := strings.TrimSpace(target.Note)
		if name != target.Name || address != target.Address || note != target.Note {
			changed = true
		}
		out = append(out, TransferTarget{Name: name, Address: address, Note: note})
	}
	if len(out) > MaxTransferTargets {
		out = out[:MaxTransferTargets]
		changed = true
	}
	return out, changed
}

// ValidateTransferTargets checks the transfer-mode limbo menu targets (S3):
// at most MaxTransferTargets entries, each with a short name and a valid
// host:port address. Shared by Profile.Validate and the CLI config set path.
func ValidateTransferTargets(targets []TransferTarget) error {
	if len(targets) > MaxTransferTargets {
		return fmt.Errorf("转服菜单目标最多 %d 个", MaxTransferTargets)
	}
	for _, target := range targets {
		name := strings.TrimSpace(target.Name)
		if name == "" {
			return fmt.Errorf("转服菜单目标名称不能为空")
		}
		if len([]rune(name)) > 24 {
			return fmt.Errorf("转服菜单目标名称最多 24 个字符")
		}
		if len([]rune(target.Note)) > 64 {
			return fmt.Errorf("转服菜单目标备注最多 64 个字符")
		}
		host, portText, err := net.SplitHostPort(strings.TrimSpace(target.Address))
		if err != nil || strings.TrimSpace(host) == "" {
			return fmt.Errorf("转服菜单目标地址格式应为 IP:端口")
		}
		port, err := strconv.Atoi(portText)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("转服菜单目标端口无效")
		}
	}
	return nil
}

// Normalize fills installation-wide defaults and normalizes every profile.
func (c *Config) Normalize() bool {
	changed := false
	for index := range c.Profiles {
		if c.Profiles[index].Normalize(index) {
			changed = true
		}
	}
	if c.WebPort == 0 {
		c.WebPort = 18321
		changed = true
	}
	if c.KeepAliveMinutes == 0 {
		c.KeepAliveMinutes = 30
		changed = true
	}
	if c.KeepAliveMinutes < 5 {
		c.KeepAliveMinutes = 5
		changed = true
	}
	if c.KeepAliveMinutes > 1440 {
		c.KeepAliveMinutes = 1440
		changed = true
	}
	if c.ReadyBroadcastSeconds <= 0 {
		c.ReadyBroadcastSeconds = DefaultReadyBroadcastSeconds
		changed = true
	}
	if c.ReadyBroadcastSeconds > 300 {
		c.ReadyBroadcastSeconds = 300
		changed = true
	}
	return changed
}

// Validate rejects profile settings that would fail only after opening a room.
// Shared room-setting validators. Profile.Validate and the console's online
// room settings (core.UpdateRoomSettings) both call these so the rules cannot
// drift apart (E5).
func ValidateMaxPlayers(value int) error {
	if value < 2 || value > 10 {
		return fmt.Errorf("房间总人数（含 CubeDock）需在 2–10 之间")
	}
	return nil
}

func ValidateRoomTagCount(count int) error {
	if count > 2 {
		return fmt.Errorf("房间标签最多 2 个")
	}
	return nil
}

func ValidatePlayerAuth(value uint32) error {
	if value > 2 {
		return fmt.Errorf("默认成员权限必须为 0（访客）、1（成员）或 2（管理员）")
	}
	return nil
}

func ValidatePrivacy(value uint8) error {
	if value > PrivacyInvited {
		return fmt.Errorf("房间公开性必须为 0（所有人）、1（好友）或 2（仅受邀）")
	}
	return nil
}

func (p Profile) Validate() error {
	if !profileIDPattern.MatchString(p.ID) {
		return fmt.Errorf("配置方案 ID 只能包含字母、数字、下划线和连字符，最多 64 个字符")
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("配置方案名称不能为空")
	}
	if len([]rune(p.Name)) > 64 {
		return fmt.Errorf("配置方案名称最多 64 个字符")
	}
	switch p.ConnectionMode {
	case ConnectionProxy, ConnectionTransfer:
	default:
		return fmt.Errorf("连接模式必须为 proxy 或 transfer")
	}
	if p.ConnectionMode == ConnectionTransfer {
		limboHost, limboPort, err := net.SplitHostPort(p.LimboUpstream)
		if err != nil || strings.TrimSpace(limboHost) == "" {
			return fmt.Errorf("Limbo 地址格式应为 IP:端口")
		}
		if port, err := strconv.Atoi(limboPort); err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("Limbo 端口无效")
		}
	}
	host, port, err := net.SplitHostPort(p.Upstream)
	if err != nil || strings.TrimSpace(host) == "" {
		return fmt.Errorf("服务器地址格式应为 IP:端口")
	}
	upstreamPort, err := strconv.Atoi(port)
	if err != nil || upstreamPort < 1 || upstreamPort > 65535 {
		return fmt.Errorf("服务器端口无效")
	}
	if err := ValidateMaxPlayers(p.MaxPlayers); err != nil {
		return err
	}
	if name := len([]rune(p.RoomName)); name < 1 || name > 40 {
		return fmt.Errorf("房间名称必须为 1–40 字")
	}
	if len(p.RoomPassword) > 64 {
		return fmt.Errorf("房间密码过长")
	}
	if err := ValidateRoomTagCount(len(p.RoomTags)); err != nil {
		return err
	}
	seenTags := make(map[uint8]bool, len(p.RoomTags))
	for _, tag := range p.RoomTags {
		if tag > 7 {
			return fmt.Errorf("房间标签值无效")
		}
		if seenTags[tag] {
			return fmt.Errorf("房间标签不能重复")
		}
		seenTags[tag] = true
	}
	if p.MinLevel > 1000 {
		return fmt.Errorf("准入等级必须在 0–1000 之间")
	}
	if len(p.ItemIDs) > 8 {
		return fmt.Errorf("创建房间组件最多 8 个")
	}
	for _, id := range p.ItemIDs {
		if id == 0 {
			return fmt.Errorf("组件 ID 必须为正整数")
		}
	}
	if p.PlayerAuth != nil {
		if err := ValidatePlayerAuth(*p.PlayerAuth); err != nil {
			return err
		}
	}
	if p.Privacy != nil {
		if err := ValidatePrivacy(*p.Privacy); err != nil {
			return err
		}
	}
	if p.GameType > 2 {
		return fmt.Errorf("游戏模式必须为 0（生存）、1（创造）或 2（冒险）")
	}
	if p.ReadyBroadcastSeconds < 0 || p.ReadyBroadcastSeconds > 300 {
		return fmt.Errorf("就绪广播间隔必须为 0（跟随全局）或 1–300 秒")
	}
	if p.RoomRefreshMinutes < 0 || p.RoomRefreshMinutes > 1440 {
		return fmt.Errorf("定时刷新间隔必须为 0（关闭）或 1–1440 分钟")
	}
	if len([]rune(p.LimboFormTitle)) > 64 {
		return fmt.Errorf("转服表单标题最多 64 字")
	}
	if len([]rune(p.LimboFormContent)) > 2000 {
		return fmt.Errorf("转服表单内容最多 2000 字")
	}
	if len([]rune(p.LimboFormButton)) > 64 {
		return fmt.Errorf("转服按钮文字最多 64 字")
	}
	if err := ValidateTransferTargets(p.TransferTargets); err != nil {
		return err
	}
	version := strings.Split(p.RoomGameVersion, ".")
	if len(version) != 4 {
		return fmt.Errorf("网易房间内核版本应为四段数字，例如 1.21.130.0")
	}
	for _, part := range version {
		if _, err := strconv.ParseUint(part, 10, 16); err != nil {
			return fmt.Errorf("网易房间内核版本格式无效")
		}
	}
	if p.LobbyProtocolID == 0 {
		return fmt.Errorf("房间协议版本不能为 0")
	}
	if p.LobbyPlatform > 2 {
		return fmt.Errorf("登录平台字节必须为 0（不发送）、1（PC）或 2（PE）")
	}
	if p.RetrySeconds < 5 || p.RetrySeconds > 300 {
		return fmt.Errorf("重连间隔必须为 5–300 秒")
	}
	return nil
}

// Validate checks installation-wide settings and cross-profile constraints.
func (c Config) Validate() error {
	if len(c.Profiles) == 0 {
		return fmt.Errorf("至少需要一个配置方案")
	}
	if len(c.Profiles) > maxProfiles {
		return fmt.Errorf("配置方案最多 %d 个", maxProfiles)
	}
	ids := make(map[string]bool, len(c.Profiles))
	names := make(map[string]bool, len(c.Profiles))
	type endpoint struct {
		host string
		port string
	}
	var limbos []endpoint
	for _, profile := range c.Profiles {
		if err := profile.Validate(); err != nil {
			return fmt.Errorf("%s：%w", profile.Name, err)
		}
		if ids[profile.ID] {
			return fmt.Errorf("配置方案 ID 重复：%s", profile.ID)
		}
		ids[profile.ID] = true
		name := strings.ToLower(strings.TrimSpace(profile.Name))
		if names[name] {
			return fmt.Errorf("配置方案名称重复：%s", profile.Name)
		}
		names[name] = true
		if profile.ConnectionMode != ConnectionTransfer {
			continue
		}
		host, port, err := net.SplitHostPort(profile.LimboUpstream)
		if err != nil {
			return fmt.Errorf("%s：Limbo 地址格式应为 IP:端口", profile.Name)
		}
		host = strings.ToLower(strings.TrimSpace(host))
		for _, existing := range limbos {
			if existing.port == port &&
				(existing.host == host || isWildcardHost(existing.host) || isWildcardHost(host)) {
				return fmt.Errorf("配置方案「%s」与另一个转服方案使用了相同的 Limbo 端口 %s", profile.Name, port)
			}
		}
		limbos = append(limbos, endpoint{host: host, port: port})
	}
	if c.WebPort < 1024 || c.WebPort > 65535 {
		return fmt.Errorf("控制台端口必须为 1024–65535")
	}
	if c.ReadyBroadcastSeconds < 1 || c.ReadyBroadcastSeconds > 300 {
		return fmt.Errorf("就绪广播间隔必须为 1–300 秒")
	}
	return nil
}

func isWildcardHost(host string) bool {
	return host == "" || host == "0.0.0.0" || host == "::"
}

// Profile returns the profile with the exact ID.
func (c Config) Profile(id string) (Profile, bool) {
	for _, profile := range c.Profiles {
		if profile.ID == id {
			return profile, true
		}
	}
	return Profile{}, false
}

// DefaultProfileID returns the stable fallback profile: "default" when present,
// otherwise the first configured profile.
func (c Config) DefaultProfileID() string {
	if _, ok := c.Profile(DefaultProfileID); ok {
		return DefaultProfileID
	}
	if len(c.Profiles) > 0 {
		return c.Profiles[0].ID
	}
	return DefaultProfileID
}

// Clone deep-copies the configuration so callers cannot mutate manager state.
func (c Config) Clone() Config {
	c.Profiles = append([]Profile(nil), c.Profiles...)
	for index := range c.Profiles {
		if c.Profiles[index].ItemIDs != nil {
			c.Profiles[index].ItemIDs = append(ItemIDs(nil), c.Profiles[index].ItemIDs...)
		}
	}
	return c
}

// WithoutRoomPasswords returns a copy with every profile's room password
// cleared. It is used for status.json and default backups.
func (c Config) WithoutRoomPasswords() Config {
	next := c.Clone()
	for index := range next.Profiles {
		next.Profiles[index].RoomPassword = ""
	}
	return next
}

// legacyConfig mirrors the flat pre-profile configuration file.
type legacyConfig struct {
	ConnectionMode     string `json:"connection_mode"`
	LimboUpstream      string `json:"limbo_upstream"`
	LimboPath          string `json:"limbo_path,omitempty"`
	LimboPacksDir      string `json:"limbo_packs_dir,omitempty"`
	LimboAutoPullPacks bool   `json:"limbo_auto_pull_packs"`
	LimboFormTitle     string `json:"limbo_form_title,omitempty"`
	LimboFormContent   string `json:"limbo_form_content,omitempty"`
	LimboFormButton    string `json:"limbo_form_button,omitempty"`
	LobbyProtocolID    uint8  `json:"lobby_protocol_id"`
	Upstream           string `json:"upstream"`
	RoomName           string `json:"room_name"`
	RoomGameVersion    string `json:"room_game_version"`
	RoomPassword       string `json:"room_password"`
	MaxPlayers         int    `json:"max_players"`
	FriendsOnly        bool   `json:"friends_only"`
	AutoAcceptFriends  bool   `json:"auto_accept_friends"`
	AllowPvP           bool   `json:"allow_pvp"`
	AutoStart          bool   `json:"auto_start"`
	WebPort            int    `json:"web_port"`
	RetrySeconds       int    `json:"retry_seconds"`
	Debug              bool   `json:"debug"`
}

func legacyDefaults() legacyConfig {
	p := DefaultProfile()
	return legacyConfig{
		ConnectionMode:     p.ConnectionMode,
		LimboUpstream:      p.LimboUpstream,
		LimboAutoPullPacks: p.LimboAutoPullPacks,
		LimboFormTitle:     p.LimboFormTitle,
		LimboFormContent:   p.LimboFormContent,
		LimboFormButton:    p.LimboFormButton,
		LobbyProtocolID:    p.LobbyProtocolID,
		Upstream:           p.Upstream,
		RoomName:           p.RoomName,
		RoomGameVersion:    p.RoomGameVersion,
		MaxPlayers:         p.MaxPlayers,
		AutoAcceptFriends:  p.AutoAcceptFriends,
		AllowPvP:           p.AllowPvP,
		WebPort:            18321,
		RetrySeconds:       p.RetrySeconds,
	}
}

// LegacyPacksDir reproduces the pre-profile default resource pack directory:
// the explicit packs directory wins, then "packs" next to limbo_path or the
// running executable.
func LegacyPacksDir(limboPath string) string {
	base := ""
	if strings.TrimSpace(limboPath) != "" {
		base = filepath.Dir(limboPath)
	} else if executable, err := os.Executable(); err == nil {
		base = filepath.Dir(executable)
	}
	if base == "" {
		return ""
	}
	return filepath.Join(base, "packs")
}

func migrateLegacy(old legacyConfig) Config {
	profile := Profile{
		ID:                 DefaultProfileID,
		Name:               DefaultProfileName,
		ConnectionMode:     old.ConnectionMode,
		Upstream:           old.Upstream,
		LimboUpstream:      old.LimboUpstream,
		LimboPacksDir:      old.LimboPacksDir,
		LimboAutoPullPacks: old.LimboAutoPullPacks,
		LimboFormTitle:     old.LimboFormTitle,
		LimboFormContent:   old.LimboFormContent,
		LimboFormButton:    old.LimboFormButton,
		LobbyProtocolID:    old.LobbyProtocolID,
		RoomName:           old.RoomName,
		RoomGameVersion:    old.RoomGameVersion,
		RoomPassword:       old.RoomPassword,
		MaxPlayers:         old.MaxPlayers,
		FriendsOnly:        old.FriendsOnly,
		AutoAcceptFriends:  old.AutoAcceptFriends,
		AllowPvP:           old.AllowPvP,
		RetrySeconds:       old.RetrySeconds,
	}
	if strings.TrimSpace(profile.LimboPacksDir) != "" {
		if absolute, err := filepath.Abs(profile.LimboPacksDir); err == nil {
			profile.LimboPacksDir = absolute
		}
	} else {
		// Persist the old effective location so existing packs keep loading.
		profile.LimboPacksDir = LegacyPacksDir(old.LimboPath)
	}
	migrateProfile(&profile)
	cfg := Config{
		Profiles:  []Profile{profile},
		LimboPath: old.LimboPath,
		AutoStart: old.AutoStart,
		WebPort:   old.WebPort,
		Debug:     old.Debug,
	}
	cfg.Normalize()
	return cfg
}

// migrateProfile applies the version migrations that used to live in Load.
func migrateProfile(profile *Profile) {
	if profile.RoomGameVersion == "1.21.120.0" {
		profile.RoomGameVersion = "1.21.130.0"
	}
	if profile.LobbyProtocolID == 42 {
		profile.LobbyProtocolID = 43
	}
}

// Decode parses either the current profiles shape or a legacy flat config.
// legacy reports whether the input was migrated from the old shape.
func Decode(raw []byte) (cfg Config, legacy bool, err error) {
	var probe map[string]json.RawMessage
	if err = json.Unmarshal(raw, &probe); err != nil {
		return Config{}, false, err
	}
	if _, ok := probe["profiles"]; ok {
		cfg = Defaults()
		if err = json.Unmarshal(raw, &cfg); err != nil {
			return Config{}, false, err
		}
		for index := range cfg.Profiles {
			migrateProfile(&cfg.Profiles[index])
		}
		cfg.Normalize()
		return cfg, false, nil
	}
	old := legacyDefaults()
	if err = json.Unmarshal(raw, &old); err != nil {
		return Config{}, false, err
	}
	return migrateLegacy(old), true, nil
}

// Load reads config.json, creating it with defaults when absent. Unknown keys
// from older deployments are ignored and dropped on the next save.
func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Defaults(), Save(path, Defaults())
	}
	if err != nil {
		return Config{}, err
	}
	cfg, _, err := Decode(raw)
	if err != nil {
		return Config{}, err
	}
	if err = cfg.Validate(); err != nil {
		return cfg, err
	}
	normalized, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return cfg, err
	}
	normalized = append(normalized, '\n')
	if !bytes.Equal(bytes.TrimSpace(raw), bytes.TrimSpace(normalized)) {
		if err = fileutil.Replace(path, normalized, 0600); err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

// Save validates and atomically writes the configuration.
func Save(path string, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return fileutil.Replace(path, append(raw, '\n'), 0600)
}
