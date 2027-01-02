// Package lib is the embeddable CubeDock limbo server and resource pack puller.
//
// The standalone limbo command is a thin CLI wrapper around this package. The
// desktop and future Android hosts can start the same server in-process.
package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
	"github.com/sandertv/gophertunnel/minecraft/resource"
)

const (
	spawnY        = 65.0
	bedrockY      = 64
	bedrockRuntim = 13064 // Geyser 1.21.120/1.21.130 block palette index.
)

// Form-stage bounds (T5): a client that connected and never answers the limbo
// form must not occupy a connection slot forever. formIdleTimeout applies to
// each wait for a form response, formTotalTimeout to the whole form stage
// (including the reopen pauses) and formMaxReopens caps how many accidental
// closes or invalid selections are re-opened for one connection.
var (
	formIdleTimeout  = 5 * time.Minute
	formTotalTimeout = 15 * time.Minute
	formMaxReopens   = 20
)

// FormTarget is one selectable transfer destination in the limbo menu (S3).
type FormTarget struct {
	Name    string
	Address string // host:port
}

// Options configures one limbo listener.
type Options struct {
	Listen        string
	Target        string
	PacksDir      string
	PacksRequired bool
	PacksMode     string
	PacksSettle   time.Duration
	FormTitle     string
	FormContent   string
	FormButton    string
	// FormTargets optionally turns the form into a transfer menu (S3): with
	// two or more targets every target gets a button (disconnect stays last).
	// Zero targets keeps the verified single-button form transferring to
	// Target; one target keeps the same single-button form but transfers to
	// that target. AutoTransfer still transfers to Target directly and
	// ignores the menu.
	FormTargets []FormTarget
	// AutoTransfer sends the Transfer packet right after the resource pack
	// stage instead of waiting for the player to click the form button.
	AutoTransfer bool
	Logger       *slog.Logger
	Logf         func(format string, args ...any)
}

// Server is a running limbo listener.
type Server struct {
	listener  *minecraft.Listener
	done      chan struct{}
	closing   chan struct{}
	closeOnce sync.Once
	closeErr  error
	logf      func(format string, args ...any)

	// packs is read for every new connection. ReloadPacks swaps it without
	// restarting the listener, so already-connected players keep their pack
	// stage while new players see the updated list.
	packs atomic.Pointer[[]*resource.Pack]
}

func (s *Server) hasPacks() bool {
	packs := s.packs.Load()
	return packs != nil && len(*packs) > 0
}

// ReloadPacks replaces the pack list used by new connections. It does not
// disturb clients that are already downloading packs or waiting on the form.
func (s *Server) ReloadPacks(dir string) (int, error) {
	if s == nil {
		return 0, errors.New("limbo is not running")
	}
	packs, resolved, err := loadResourcePacks(dir)
	if err != nil {
		return 0, err
	}
	s.packs.Store(&packs)
	if s.logf != nil {
		if resolved == "" {
			s.logf("[packs] limbo 资源包已重载：0 个")
		} else {
			s.logf("[packs] limbo 资源包已重载：%d 个（%s）", len(packs), resolved)
		}
	}
	return len(packs), nil
}

// Start loads resource packs and starts serving limbo connections.
func Start(ctx context.Context, opts Options) (*Server, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(opts.Listen) == "" {
		return nil, errors.New("limbo listen address is required")
	}
	if opts.Logf == nil {
		opts.Logf = log.Printf
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.PacksMode == "" {
		opts.PacksMode = "netease"
	}

	host, port, err := splitTarget(opts.Target)
	if err != nil {
		return nil, err
	}
	formData, menuTargets, err := buildFormPlan(opts.FormTitle, opts.FormContent, opts.FormButton, host, port, opts.FormTargets)
	if err != nil {
		return nil, err
	}
	packs, resolvedDir, err := loadResourcePacks(opts.PacksDir)
	if err != nil {
		return nil, err
	}
	if resolvedDir != "" {
		encrypted := 0
		for _, pack := range packs {
			if pack.Encrypted() {
				encrypted++
			}
			opts.Logf("resource pack: %s v%s (%d bytes)", pack.UUID(), pack.Version(), pack.Len())
		}
		opts.Logf("loaded %d resource pack(s) from %s (%d encrypted)", len(packs), resolvedDir, encrypted)
	} else {
		opts.Logf("no resource pack directory found; starting without resource packs")
	}

	s := &Server{
		done:    make(chan struct{}),
		closing: make(chan struct{}),
		logf:    opts.Logf,
	}
	s.packs.Store(&packs)

	var packChunkSeen atomic.Bool
	cfg := minecraft.ListenConfig{
		AuthenticationDisabled: true,
		// Bound the pre-login and idle connections limbo will hold. CubeDock
		// starts one limbo for all rooms, so the limit must cover several rooms.
		MaximumPlayers:            256,
		AllowUnknownPackets:       true,
		AllowInvalidPackets:       true,
		ResourcePacks:             packs,
		TexturePacksRequired:      opts.PacksRequired && len(packs) > 0,
		ResourcePackForceDownload: opts.PacksMode != "standard",
		StatusProvider:            minecraft.NewStatusProvider("CubeDock Limbo", "CubeDock"),
		ErrorLog:                  opts.Logger,
		FetchResourcePacks: func(login.IdentityData, login.ClientData, []*resource.Pack) []*resource.Pack {
			current := s.packs.Load()
			if current == nil {
				return nil
			}
			return *current
		},
		PacketFunc: func(h packet.Header, payload []byte, src, dst net.Addr) {
			switch h.PacketID {
			case packet.IDResourcePacksInfo:
				opts.Logf("[packs] sent ResourcePacksInfo")
			case packet.IDResourcePackClientResponse:
				if len(payload) > 0 {
					opts.Logf("[packs] client response=%d", payload[0])
				}
			case packet.IDResourcePackDataInfo:
				opts.Logf("[packs] sent ResourcePackDataInfo")
			case packet.IDResourcePackChunkRequest:
				if packChunkSeen.CompareAndSwap(false, true) {
					opts.Logf("[packs] client started downloading")
				}
			case packet.IDResourcePackStack:
				opts.Logf("[packs] sent ResourcePackStack")
			}
		},
	}
	listener, err := cfg.Listen("raknet", opts.Listen)
	if err != nil {
		return nil, err
	}
	s.listener = listener
	opts.Logf("limbo listening on %s; target=%s; packs-mode=%s", opts.Listen,
		net.JoinHostPort(host, strconv.Itoa(int(port))), opts.PacksMode)
	go s.acceptLoop(host, port, opts.PacksSettle, opts.AutoTransfer, formData, menuTargets)
	go func() {
		select {
		case <-ctx.Done():
			_ = s.Close()
		case <-s.done:
		}
	}()
	return s, nil
}

// Done closes when the listener stops accepting connections.
func (s *Server) Done() <-chan struct{} { return s.done }

// Close stops the listener. It is safe to call more than once.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		close(s.closing)
		s.closeErr = s.listener.Close()
	})
	return s.closeErr
}

func (s *Server) acceptLoop(host string, port uint16, packSettle time.Duration, autoTransfer bool, formData []byte, targets []formTarget) {
	defer close(s.done)
	for {
		c, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.closing:
				return
			default:
				s.logf("accept: %v", err)
				// Close the listener so the socket is not left bound after
				// the server reports done; the supervisor may restart it.
				_ = s.Close()
				return
			}
		}
		conn, ok := c.(*minecraft.Conn)
		if !ok {
			_ = c.Close()
			continue
		}
		go serve(conn, host, port, s.hasPacks(), packSettle, autoTransfer, formData, targets, s.logf)
	}
}

// loadResourcePacks reads every pack in dir. When dir is empty it searches the
// limbo executable directory first, then the working directory, so the
// launcher's bin/packs layout works without extra configuration. An explicitly
// configured directory with no packs is allowed and yields an empty pack list:
// a backend server may simply ship no resource packs, and limbo must still be
// able to start and show its form. The returned path is empty when no packs
// directory was found.
func loadResourcePacks(dir string) ([]*resource.Pack, string, error) {
	dir = strings.TrimSpace(dir)
	explicit := dir != ""
	if explicit {
		resolved, err := filepath.Abs(dir)
		if err != nil {
			return nil, "", fmt.Errorf("解析资源包目录失败: %w", err)
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return nil, "", fmt.Errorf("资源包目录 %s 不可用: %w", resolved, err)
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("资源包路径 %s 不是目录", resolved)
		}
		dir = resolved
	} else {
		resolved, found := findPacksDir()
		if !found {
			return nil, "", nil
		}
		dir = resolved
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", fmt.Errorf("读取资源包目录失败: %w", err)
	}
	packs := make([]*resource.Pack, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(dir, name)
		pack, err := resource.ReadPath(path)
		if err != nil {
			return nil, "", fmt.Errorf("读取资源包 %s 失败: %w", name, err)
		}
		packs = append(packs, pack)
	}
	return packs, dir, nil
}

func findPacksDir() (string, bool) {
	candidates := make([]string, 0, 2)
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "packs"))
	}
	candidates = append(candidates, "packs")
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, true
		}
	}
	// Create the default directory so users have a place to drop packs.
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "packs")
		if err := os.MkdirAll(dir, 0755); err == nil {
			return dir, true
		}
	}
	return "", false
}

func splitTarget(target string) (string, uint16, error) {
	if target == "" {
		return "", 0, nil
	}
	host, portText, err := net.SplitHostPort(target)
	if err != nil || host == "" {
		return "", 0, fmt.Errorf("target must be host:port")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("invalid target port")
	}
	return host, uint16(port), nil
}

// formTarget is one resolved transfer destination for a form button.
type formTarget struct {
	name string
	host string
	port uint16
}

// resolveFormTarget parses one configured menu target into its host:port pair.
func resolveFormTarget(target FormTarget) (formTarget, error) {
	address := strings.TrimSpace(target.Address)
	if address == "" {
		return formTarget{}, fmt.Errorf("转服菜单目标 %q 缺少地址", strings.TrimSpace(target.Name))
	}
	host, port, err := splitTarget(address)
	if err != nil {
		return formTarget{}, fmt.Errorf("转服菜单目标 %q 的地址无效: %w", strings.TrimSpace(target.Name), err)
	}
	name := strings.TrimSpace(target.Name)
	if name == "" {
		name = address
	}
	return formTarget{name: name, host: host, port: port}, nil
}

// buildFormPlan resolves the form payload and the transfer destination for
// every button index (S3). With zero FormTargets the verified single-button
// form transfers to the primary target (host, port); with exactly one target
// the same single-button form transfers to that target; with two or more
// targets each target gets a button labelled with its name and the disconnect
// button stays last. The returned targets map index-for-index onto the form
// buttons; indices beyond the transfer targets are the disconnect button.
func buildFormPlan(title, content, button, host string, port uint16, formTargets []FormTarget) ([]byte, []formTarget, error) {
	if len(formTargets) <= 1 {
		formData, err := buildSimpleForm(title, content, button)
		if err != nil {
			return nil, nil, err
		}
		target := formTarget{host: host, port: port}
		if len(formTargets) == 1 {
			resolved, err := resolveFormTarget(formTargets[0])
			if err != nil {
				return nil, nil, err
			}
			target = resolved
		}
		return formData, []formTarget{target}, nil
	}
	labels := make([]string, 0, len(formTargets)+1)
	targets := make([]formTarget, 0, len(formTargets))
	for _, configured := range formTargets {
		resolved, err := resolveFormTarget(configured)
		if err != nil {
			return nil, nil, err
		}
		labels = append(labels, resolved.name)
		targets = append(targets, resolved)
	}
	labels = append(labels, "断开连接")
	formData, err := buildMenuForm(title, content, labels)
	if err != nil {
		return nil, nil, err
	}
	return formData, targets, nil
}

// buildMenuForm builds one Bedrock SimpleForm (ModalFormRequest type "form")
// from an explicit button list.
func buildMenuForm(title, content string, labels []string) ([]byte, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "CubeDock Limbo"
	}
	content = strings.TrimSpace(content)
	if content == "" {
		content = "点击下方按钮进入服务器。"
	}
	buttons := make([]map[string]string, 0, len(labels))
	for _, label := range labels {
		buttons = append(buttons, map[string]string{"text": label})
	}
	return json.Marshal(map[string]any{
		"type":    "form",
		"title":   title,
		"content": content,
		"buttons": buttons,
	})
}

// buildSimpleForm builds the verified single-button form plus the disconnect
// button. With no menu targets its bytes are the locked default (golden test).
func buildSimpleForm(title, content, button string) ([]byte, error) {
	button = strings.TrimSpace(button)
	if button == "" {
		button = "进入服务器"
	}
	return buildMenuForm(title, content, []string{button, "断开连接"})
}

func serve(conn *minecraft.Conn, host string, port uint16, hasPacks bool, packSettle time.Duration, autoTransfer bool, formData []byte, targets []formTarget, logf func(string, ...any)) {
	defer conn.Close()
	if logf == nil {
		logf = log.Printf
	}
	data := minecraft.GameData{
		WorldName:                    "CubeDock Limbo",
		WorldSeed:                    0,
		Difficulty:                   0,
		EntityUniqueID:               1,
		EntityRuntimeID:              1,
		PlayerGameMode:               1,
		PlayerPosition:               mgl32.Vec3{0.5, spawnY, 0.5},
		Dimension:                    0,
		WorldSpawn:                   protocol.BlockPos{0, bedrockY, 0},
		WorldGameMode:                1,
		BaseGameVersion:              "1.21.130",
		ChunkRadius:                  1,
		PlayerPermissions:            1,
		ServerAuthoritativeInventory: true,
	}
	if err := conn.StartGameTimeout(data, time.Minute); err != nil {
		logf("start game: %v", err)
		return
	}
	if hasPacks {
		logf("[packs] resource pack stage completed for %s", conn.RemoteAddr())
	}
	if autoTransfer {
		if host == "" {
			logf("auto transfer requested but no target configured; showing form")
		} else {
			// The client must finish spawning before it accepts Transfer;
			// sending it earlier disconnects the client. Do not wait for
			// PacksSettle here: cached clients do not need it.
			if err := conn.WritePacket(&packet.Transfer{
				Address:     host,
				Port:        port,
				ReloadWorld: false,
			}); err != nil {
				logf("auto transfer: %v", err)
				return
			}
			_ = conn.Flush()
			logf("auto transferred to %s", net.JoinHostPort(host, strconv.Itoa(int(port))))
			return
		}
	}
	if err := sendEmptyChunk(conn); err != nil {
		logf("empty chunk: %v", err)
		return
	}
	if err := conn.WritePacket(&packet.NetworkChunkPublisherUpdate{
		Position: protocol.BlockPos{0, bedrockY, 0},
		Radius:   16,
	}); err != nil {
		logf("chunk publisher: %v", err)
		return
	}
	if err := conn.WritePacket(&packet.UpdateBlock{
		Position:          protocol.BlockPos{0, bedrockY, 0},
		NewBlockRuntimeID: bedrockRuntim,
		Flags:             packet.BlockUpdateNetwork,
		Layer:             0,
	}); err != nil {
		logf("bedrock block: %v", err)
		return
	}
	if hasPacks && packSettle > 0 {
		logf("resource packs accepted by %s; waiting %s before showing the form", conn.RemoteAddr(), packSettle)
		time.Sleep(packSettle)
	}

	formID := uint32(1)
	sendForm := func() error {
		return conn.WritePacket(&packet.ModalFormRequest{FormID: formID, FormData: formData})
	}
	if err := sendForm(); err != nil {
		logf("send form: %v", err)
		return
	}

	formDeadline := time.Now().Add(formTotalTimeout)
	reopens := 0
	reopen := func(reason string) bool {
		reopens++
		if reopens > formMaxReopens {
			logf("%s; reopen limit (%d) reached, closing connection", reason, formMaxReopens)
			return false
		}
		logf("%s; reopening", reason)
		time.Sleep(time.Second)
		formID++
		if err := sendForm(); err != nil {
			logf("resend form: %v", err)
			return false
		}
		return true
	}

	for {
		wait, ok := formReadTimeout(time.Now(), formDeadline, formIdleTimeout)
		if !ok {
			logf("form stage exceeded %s; closing connection", formTotalTimeout)
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(wait))
		pk, err := conn.ReadPacket()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				if time.Now().After(formDeadline) {
					logf("form stage exceeded %s; closing connection", formTotalTimeout)
				} else {
					logf("form response timed out after %s; closing connection", formIdleTimeout)
				}
			}
			return
		}
		response, ok := pk.(*packet.ModalFormResponse)
		if !ok || response.FormID != formID {
			continue
		}
		data, ok := response.ResponseData.Value()
		if !ok {
			// Closing the form is treated as accidental; reopen it after a
			// short pause so the player can still choose an action.
			if !reopen("form closed without selection") {
				return
			}
			continue
		}
		var selected int
		if json.Unmarshal(data, &selected) != nil {
			if !reopen("form selection invalid: " + string(data)) {
				return
			}
			continue
		}
		switch {
		case selected >= 0 && selected < len(targets):
			target := targets[selected]
			if target.host == "" {
				logf("form accepted; no transfer target configured")
				return
			}
			// The verified timing stays: Transfer is sent right after the
			// client has spawned (StartGameTimeout above), ReloadWorld=false.
			if err := conn.WritePacket(&packet.Transfer{
				Address:     target.host,
				Port:        target.port,
				ReloadWorld: false,
			}); err != nil {
				logf("send transfer: %v", err)
				return
			}
			logf("form accepted; transferred to %s", net.JoinHostPort(target.host, strconv.Itoa(int(target.port))))
			return
		case selected == len(targets):
			_ = conn.WritePacket(&packet.Disconnect{
				Reason:                  packet.DisconnectReasonUserLeaveGameAttempted,
				HideDisconnectionScreen: true,
				Message:                 "已断开连接",
			})
			_ = conn.Flush()
			logf("player chose disconnect from limbo form")
			time.Sleep(200 * time.Millisecond)
			return
		default:
			if !reopen(fmt.Sprintf("unknown form selection %d", selected)) {
				return
			}
		}
	}
}

// formReadTimeout returns how long to wait for the next form response: the
// idle timeout clamped to the remaining time before the form stage deadline.
// ok is false once the stage deadline has passed.
func formReadTimeout(now, stageDeadline time.Time, idle time.Duration) (time.Duration, bool) {
	remaining := stageDeadline.Sub(now)
	if remaining <= 0 {
		return 0, false
	}
	if idle > remaining {
		return remaining, true
	}
	return idle, true
}

func sendEmptyChunk(conn *minecraft.Conn) error {
	// Geyser's empty chunk payload: empty biome storage + empty subchunk markers.
	const subChunks = 24
	payload := []byte{0x01, 0x00}
	for i := 0; i < subChunks-1; i++ {
		payload = append(payload, 0xff)
	}
	payload = append(payload, 0x00)
	return conn.WritePacket(&packet.LevelChunk{
		Position:      protocol.ChunkPos{0, 0},
		Dimension:     0,
		SubChunkCount: 0,
		CacheEnabled:  false,
		RawPayload:    payload,
	})
}
