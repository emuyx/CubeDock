package lib

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	nemcraknet "github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
)

// packProbeLimit bounds a single probe. A backend that never sends a pack
// stack must not hold a room start-open forever.
const packProbeLimit = 25 * time.Second

// pullOpMu serializes pack pull and probe logins because both use the shared
// raw NetEase connection used for the early disconnect.
var pullOpMu sync.Mutex

// PackInfo is one resource pack advertised by the backend server.
type PackInfo struct {
	UUID    string `json:"uuid"`
	Version string `json:"version"`
}

// ProbePacks logs into the backend server as a bot, records the advertised
// resource pack UUID/version list and disconnects before downloading or
// entering the world.
func ProbePacks(ctx context.Context, upstream, name, uid, network string) ([]PackInfo, error) {
	return ProbePacksWithDialer(ctx, upstream, name, uid, network, nil)
}

// ProbePacksWithDialer is ProbePacks with a custom UDP dialer for the NetEase
// v8 transport (used to prepend a PROXY protocol header).
func ProbePacksWithDialer(ctx context.Context, upstream, name, uid, network string, upstreamDialer nemcraknet.UpstreamDialer) ([]PackInfo, error) {
	pullOpMu.Lock()
	defer pullOpMu.Unlock()
	resetPullConn()

	upstream = strings.TrimSpace(upstream)
	if upstream == "" {
		return nil, errors.New("探测资源包需要后端服地址")
	}
	if network == "" {
		network = "netease-v8"
	}
	name = uniqueBotName(botDisplayName(name))
	uid = strings.TrimSpace(uid)
	if uid == "" {
		uid = "1000000000"
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	var infos []PackInfo
	seen := make(map[string]bool)
	add := func(id uuid.UUID, version string) {
		key := strings.ToLower(id.String()) + "\x00" + version
		if seen[key] {
			return
		}
		seen[key] = true
		infos = append(infos, PackInfo{UUID: id.String(), Version: version})
	}

	var timerMu sync.Mutex
	var disconnectTimer *time.Timer
	stopTimer := func() {
		timerMu.Lock()
		if disconnectTimer != nil {
			disconnectTimer.Stop()
		}
		timerMu.Unlock()
	}
	defer stopTimer()
	dialer := minecraft.Dialer{
		IdentityData: login.IdentityData{
			Identity:    uuid.NewString(),
			DisplayName: name,
			NetEaseUID:  uid,
			NetEaseUUID: uuid.NewString(),
		},
		DownloadResourcePack: func(id uuid.UUID, version string, current, total int) bool {
			add(id, version)
			if total > 0 && current+1 >= total {
				// Do not rely on the backend sending a stack after we decline
				// every download; disconnect shortly after the last entry.
				// Capture the connection generation so a delayed timer can
				// never disconnect a later pull/probe operation.
				gen := currentPullGen()
				timerMu.Lock()
				if disconnectTimer != nil {
					disconnectTimer.Stop()
				}
				disconnectTimer = time.AfterFunc(2*time.Second, func() {
					sendPullDisconnectGen(gen)
				})
				timerMu.Unlock()
			}
			return false
		},
		OnResourcePacksComplete: func(*minecraft.Conn) error {
			sendPullDisconnect()
			return errPacksPulled
		},
		DisconnectOnUnknownPackets: false,
		DisconnectOnInvalidPackets: false,
		ErrorLog:                   logger,
	}
	if upstreamDialer != nil {
		dialer.Network = neteaseV8{logger: logger, upstream: upstreamDialer}
	}
	probeCtx, cancel := context.WithTimeout(ctx, packProbeLimit)
	defer cancel()
	conn, err := dialer.DialContext(probeCtx, network, upstream)
	if err != nil && !errors.Is(err, errPacksPulled) {
		if probeCtx.Err() != nil && len(infos) > 0 {
			return infos, nil
		}
		return nil, fmt.Errorf("登录后端服探测资源包失败: %w", err)
	}
	if conn != nil {
		sendPullDisconnect()
		_ = conn.Close()
	}
	log.Printf("[packs] 探测完成：后端服广告 %d 个资源包", len(infos))
	return infos, nil
}
