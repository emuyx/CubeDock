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

// PackInfo is one resource pack advertised by the backend server.
type PackInfo struct {
	UUID    string `json:"uuid"`
	Version string `json:"version"`
}

// PackList is the result of a pack probe. Complete is false when the probe
// timed out after receiving only a partial list; incomplete lists must not be
// used to compare missing/extra packs or mark a profile as checked (T3).
type PackList struct {
	Infos    []PackInfo
	Complete bool
}

// ProbePacks logs into the backend server as a bot, records the advertised
// resource pack UUID/version list and disconnects before downloading or
// entering the world.
func ProbePacks(ctx context.Context, upstream, name, uid, network string) (PackList, error) {
	return ProbePacksWithDialer(ctx, upstream, name, uid, network, nil)
}

// ProbePacksWithDialer is ProbePacks with a custom UDP dialer for the NetEase
// v8 transport (used to prepend a PROXY protocol header).
func ProbePacksWithDialer(ctx context.Context, upstream, name, uid, network string, upstreamDialer nemcraknet.UpstreamDialer) (PackList, error) {
	upstream = strings.TrimSpace(upstream)
	if upstream == "" {
		return PackList{}, errors.New("探测资源包需要后端服地址")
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
	op := &pullOp{}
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
				// The timer is bound to this operation's connection, so it can
				// never disconnect a concurrent pull or probe.
				timerMu.Lock()
				if disconnectTimer != nil {
					disconnectTimer.Stop()
				}
				disconnectTimer = time.AfterFunc(2*time.Second, op.sendDisconnect)
				timerMu.Unlock()
			}
			return false
		},
		OnResourcePacksComplete: func(*minecraft.Conn) error {
			op.sendDisconnect()
			return errPacksPulled
		},
		DisconnectOnUnknownPackets: false,
		DisconnectOnInvalidPackets: false,
		ErrorLog:                   logger,
	}
	if upstreamDialer != nil || network == "netease-v8" {
		dialer.Network = neteaseV8{logger: logger, upstream: upstreamDialer, op: op}
	}
	probeCtx, cancel := context.WithTimeout(ctx, packProbeLimit)
	defer cancel()
	conn, err := dialer.DialContext(probeCtx, network, upstream)
	if err != nil && !errors.Is(err, errPacksPulled) {
		if probeCtx.Err() != nil && len(infos) > 0 {
			log.Printf("[packs] 探测超时，仅收到 %d 个资源包（列表不完整）", len(infos))
			return PackList{Infos: infos, Complete: false}, nil
		}
		return PackList{}, fmt.Errorf("登录后端服探测资源包失败: %w", err)
	}
	if conn != nil {
		op.sendDisconnect()
		_ = conn.Close()
	}
	log.Printf("[packs] 探测完成：后端服广告 %d 个资源包", len(infos))
	return PackList{Infos: infos, Complete: true}, nil
}
