package room

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/Happy2018new/nemc-tan-lobby-solver/core/nethernet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/core/webrtc"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/encoding"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/packet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/protocol/service/signaling"

	"github.com/emuyx/cubedock/internal/auth"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/redact"
	"github.com/emuyx/cubedock/internal/stageerr"
)

// Open authenticates against the transfer node, creates the room and starts
// the signaling session. trace may be nil.
func Open(ctx context.Context, profile config.Profile, info auth.RoomInfo, trace func(string)) (host *Host, err error) {
	return OpenWithOptions(ctx, profile, info, trace, OptionsFromProfile(profile))
}

// OpenWithOptions is Open with explicit room protocol options (E3). The zero
// Options keeps the verified default wire output.
func OpenWithOptions(ctx context.Context, profile config.Profile, info auth.RoomInfo, trace func(string), options Options) (host *Host, err error) {
	created, err := newHost(trace)
	if err != nil {
		return nil, err
	}
	created.options = options
	host = created
	opened := false
	defer func() {
		if !opened {
			// Use created rather than the named host result: an error return
			// assigns nil to host before deferred calls run.
			created.Close()
		}
	}()

	stopCancel, err := host.connectControl(ctx, info)
	if err != nil {
		return nil, err
	}
	defer stopCancel()

	if err = host.authenticateControl(info, profile.LobbyPlatform); err != nil {
		return nil, err
	}
	if err = host.createRoom(profile, info); err != nil {
		return nil, err
	}
	if err = host.openSignaling(ctx, info); err != nil {
		return nil, err
	}
	if err = host.startListener(ctx, trace); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// The lobby only marks the room joinable after the owner broadcasts
	// SAY_READY. CubeDock's listener is already up here, so announce once before
	// returning; the supervisor keeps re-announcing while the room stays
	// online. This applies to every transfer node: the old status==3 special
	// case was an incorrect attribution of the join window.
	if err := host.notifyReady(); err != nil {
		return nil, stageerr.Wrapf(stageerr.Room, "广播服务器就绪失败: %w", err)
	}
	if trace != nil {
		trace("已在开房后广播服务器就绪")
	}

	opened = true
	host.ready = newReadyQueue(host.done, host.notifyReady, trace)
	go host.controlLoop()
	return host, nil
}

func newHost(trace func(string)) (*Host, error) {
	host := &Host{
		trace: trace, done: make(chan struct{}),
		guestPlayers: make(map[uint64]uint32),
		members:      make(map[uint32]*RoomMember),
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	host.networkID = binary.LittleEndian.Uint64(raw[:])
	if host.networkID == 0 {
		host.networkID = 1
	}
	return host, nil
}

func (h *Host) connectControl(ctx context.Context, info auth.RoomInfo) (func(), error) {
	dialCtx, stopDial := context.WithTimeout(ctx, 10*time.Second)
	conn, err := raknet.DialContext(dialCtx, info.RaknetAddress)
	stopDial()
	if err != nil {
		return nil, stageerr.Wrapf(stageerr.Node, "房间转发节点连接失败: %w", err)
	}
	h.control = conn
	// Closing the control connection is what cancels registrations, not just
	// the initial UDP handshake.
	stop := context.AfterFunc(ctx, func() { _ = h.control.Close() })
	return func() { stop() }, nil
}

func (h *Host) authenticateControl(info auth.RoomInfo, lobbyPlatform uint8) error {
	h.encoder = packet.NewEncoder(h.control)
	decoder, err := packet.NewDecoder(h.control)
	if err != nil {
		return stageerr.Wrap(stageerr.Room, err)
	}
	h.decoder = decoder

	loginRequest := &packet.TanLoginRequest{
		PlayerID: info.UserID, Rand: info.RaknetRand, AESRand: info.RaknetAESRand,
		PlayerName: info.PlayerName,
	}
	if lobbyPlatform != 0 {
		platform := lobbyPlatform
		loginRequest.Platform = &platform
		if h.trace != nil {
			h.trace(fmt.Sprintf("TanLobby 登录携带 platform=%d", lobbyPlatform))
		}
	}
	if err := h.send(loginRequest); err != nil {
		return stageerr.Wrap(stageerr.Room, err)
	}
	reply, err := h.receive()
	if err != nil {
		return stageerr.Wrap(stageerr.Room, err)
	}
	login, ok := reply.(*packet.TanLoginResponse)
	if !ok {
		return stageerr.Wrap(stageerr.Room, errors.New("房间节点返回了非登录响应"))
	}
	if login.ErrorCode != 0 {
		return stageerr.Wrap(stageerr.Room, fmt.Errorf("房间节点拒绝登录，错误码 %d", login.ErrorCode))
	}
	if err := h.encoder.EnableEncryption(info.EncryptKey, info.DecryptKey); err != nil {
		return stageerr.Wrap(stageerr.Crypto, err)
	}
	return stageerr.Wrap(stageerr.Crypto, h.decoder.EnableEncryption(info.EncryptKey, info.DecryptKey))
}

func (h *Host) createRoom(profile config.Profile, info auth.RoomInfo) error {
	request := createRoomRequestWithOptions(profile, info, h.options)
	if h.trace != nil {
		h.trace(fmt.Sprintf("创建房间请求：人数=%d 公开性=0x%02x（含平台位） PvP=%t 默认权限=%d 游戏模式=%d 准入=%d",
			request.Capacity, request.Privacy, request.PvP, request.PlayerAuth, request.Tips.GameType, request.MinLevel))
	}
	if err := h.send(request); err != nil {
		return stageerr.Wrap(stageerr.Room, err)
	}
	reply, err := h.receive()
	if err != nil {
		return stageerr.Wrap(stageerr.Room, err)
	}
	created, ok := reply.(*packet.TanCreateRoomResponse)
	if !ok {
		return stageerr.Wrap(stageerr.Room, errors.New("房间节点返回了非开房响应"))
	}
	if created.ErrorCode != 0 {
		return stageerr.Wrap(stageerr.Room, fmt.Errorf("创建房间失败，错误码 %d（7 表示名称需要 VIP）", created.ErrorCode))
	}
	if h.ID = created.RoomID; h.ID == 0 {
		return stageerr.Wrap(stageerr.Room, errors.New("房间节点返回了空房间号"))
	}
	if len(profile.RoomTags) > 0 {
		if err := h.send(&packet.TanSetTagListRequest{TagList: []uint8(profile.RoomTags)}); err != nil {
			return stageerr.Wrapf(stageerr.Room, "设置房间标签失败: %w", err)
		}
		if h.trace != nil {
			h.trace(fmt.Sprintf("已请求设置房间标签：%v", profile.RoomTags))
		}
	}
	return nil
}

func (h *Host) openSignaling(ctx context.Context, info auth.RoomInfo) error {
	// The signaling package owns its keepalive (ping every 50s, TURN refresh
	// every 30min); the room survives credential refreshes.
	conn, err := (signaling.Dialer{
		NetherNetID:  h.networkID,
		RefreshTime:  30 * time.Minute,
		DebugSignals: true,
		Logf: func(line string) {
			if h.trace != nil {
				h.trace("信令：" + line)
			}
		},
	}).DialContext(ctx, info.SignalingAddress, info.UserID, info.SignalingSeed, info.SignalingTicket)
	if err != nil {
		// Keep the underlying dial reason for diagnostics, but never the
		// signaling URL or ticket (E6).
		return stageerr.Wrapf(stageerr.Signaling, "WebRTC 信令连接失败（连接超时、节点拒绝或信令格式不兼容）: %w",
			errors.New(sanitizeSignalingCause(err, info.SignalingTicket)))
	}
	h.signaling = conn
	return nil
}

// signalingURL matches the websocket URL built by the signaling dialer (dial
// errors report it as an http(s) URL). Its path embeds the signaling seed and
// ticket, so URL-shaped text is stripped before the dial cause is reported.
var signalingURL = regexp.MustCompile(`(?:ws|http)s?://[^\s"'<>]+`)

// sanitizeSignalingCause keeps the underlying dial error reason without
// leaking the signaling URL credentials.
func sanitizeSignalingCause(err error, ticket []byte) string {
	reason := signalingURL.ReplaceAllString(err.Error(), "[已隐藏地址]")
	if len(ticket) > 0 {
		reason = strings.ReplaceAll(reason, string(ticket), "[已隐藏票据]")
	}
	return redact.Sanitize(reason, "")
}

func (h *Host) startListener(ctx context.Context, trace func(string)) error {
	settings := webrtc.SettingEngine{LoggerFactory: pionLogger{trace: trace}}
	listener, err := (nethernet.ListenConfig{
		API: webrtc.NewAPI(webrtc.WithSettingEngine(settings)),
		Log: slog.New(webrtcLogger{trace: trace}),
		ConnContext: func(parent context.Context, _ *nethernet.Conn) context.Context {
			child, cancel := context.WithTimeout(parent, 30*time.Second)
			context.AfterFunc(child, cancel)
			return child
		},
	}).Listen(signalingTrace{Signaling: h.signaling, trace: trace})
	if err != nil {
		return stageerr.Wrap(stageerr.WebRTC, err)
	}
	h.listener = listener
	return nil
}

func createRoomRequest(profile config.Profile, info auth.RoomInfo) *packet.TanCreateRoomRequest {
	return createRoomRequestWithOptions(profile, info, Options{})
}

// createRoomRequestWithOptions builds the TanCreateRoomRequest defaults from
// the profile and applies the opt-in Options.CreateRoom hook (E3) so B-class
// fields (PerfLv, OwnerPing, EnableWebRTC…) can be experimented with without
// touching the verified defaults.
func createRoomRequestWithOptions(profile config.Profile, info auth.RoomInfo, options Options) *packet.TanCreateRoomRequest {
	privacy := profile.EffectivePrivacy()
	if !profile.EffectiveAllowPC() {
		privacy |= config.PlatformOnlyPE
	}
	request := &packet.TanCreateRoomRequest{
		Capacity: uint8(profile.MaxPlayers), Privacy: privacy, Slogan: profile.RoomName, Password: profile.RoomPassword,
		Tips: encoding.RoomTips{
			LevelID: levelID, GameType: profile.GameType, ConstantTestString: "test",
			ProtocolID: info.ProtocolID, GameVersion: profile.RoomGameVersion,
		},
		ItemIDs:  []uint64(profile.ItemIDs),
		MinLevel: profile.MinLevel,
		PvP:      profile.AllowPvP, PlayerAuth: profile.EffectivePlayerAuth(),
		EnableWebRTC: true, OwnerPing: 3, PerfLv: 1,
	}
	if options.CreateRoom != nil {
		options.CreateRoom(request)
	}
	return request
}
