package core

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Happy2018new/nemc-tan-lobby-solver/core/nethernet"
	nemcraknet "github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"
	"github.com/Happy2018new/nemc-tan-lobby-solver/core/webrtc"
	goraknet "github.com/sandertv/go-raknet"

	"github.com/emuyx/cubedock/internal/bridge"
	"github.com/emuyx/cubedock/internal/config"
	"github.com/emuyx/cubedock/internal/ppv2"
)

type limboProcess struct {
	cleanup func()
	done    chan struct{}
	once    sync.Once
	reload  func(dir string) (int, error)
}

// limboGroup tracks one profile's limbo process and how many running rooms use
// it. The process is stopped only after the last reference is released.
type limboGroup struct {
	process  LimboHandle
	refs     int
	starting bool
	wait     chan struct{}
	err      error
}

func safeProfileID(id string) string {
	var builder strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			builder.WriteRune(r)
		default:
			builder.WriteByte('_')
		}
	}
	value := builder.String()
	if value == "" || value == "." || value == ".." {
		return "default"
	}
	return value
}

// ProfilePacksDir returns the resource pack directory for one profile. An
// explicit directory wins; otherwise packs live under the data directory so
// different upstream servers do not mix their packs.
func ProfilePacksDir(dataDir string, profile config.Profile) string {
	if dir := strings.TrimSpace(profile.LimboPacksDir); dir != "" {
		if absolute, err := filepath.Abs(dir); err == nil {
			return absolute
		}
		return dir
	}
	return filepath.Join(dataDir, "packs", safeProfileID(profile.ID))
}

// EnsureLimboPacksDir creates the profile's resource pack directory.
func EnsureLimboPacksDir(dataDir string, profile config.Profile) (string, error) {
	dir := ProfilePacksDir(dataDir, profile)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return dir, fmt.Errorf("创建资源包目录 %s 失败: %w", dir, err)
	}
	return dir, nil
}

func dialUpstream(ctx context.Context, profile config.Profile, player *ppv2.Endpoint, logf func(string)) (relayStream, error) {
	if profile.ConnectionMode == config.ConnectionTransfer {
		return goraknet.DialContext(ctx, profile.LimboUpstream)
	}
	if player != nil {
		dialer := &ppv2.Dialer{Endpoint: *player, Logf: logf}
		return (&nemcraknet.Dialer{UpstreamDialer: dialer}).DialContext(ctx, profile.Upstream)
	}
	return nemcraknet.DialContext(ctx, profile.Upstream)
}

// playerPPv2Endpoint resolves the player address to advertise in the PROXY v2
// header. It returns ok=false when no trustworthy address exists; callers must
// then continue without PPv2 rather than dropping the player.
//
// The selected ICE candidate is authoritative. If it is a TURN relay, the
// relay address is not the player, so we fall back to the player's own
// server-reflexive/peer-reflexive/host candidates. Those are real addresses
// learned for this peer, just not the path currently carrying media.
func playerPPv2Endpoint(remote net.Addr) (ppv2.Endpoint, string, bool) {
	addr, ok := remote.(*nethernet.Addr)
	if !ok {
		return ppv2.Endpoint{}, "非 NetherNet 连接", false
	}
	if addr.SelectedCandidate != nil {
		if endpoint, ok := endpointFromCandidate(addr.SelectedCandidate); ok {
			return endpoint, "", true
		}
	}
	for _, want := range []webrtc.ICECandidateType{
		webrtc.ICECandidateTypeSrflx,
		webrtc.ICECandidateTypePrflx,
		webrtc.ICECandidateTypeHost,
	} {
		for index := range addr.Candidates {
			candidate := &addr.Candidates[index]
			if candidate.Typ != want {
				continue
			}
			endpoint, ok := endpointFromCandidate(candidate)
			if !ok {
				continue
			}
			endpoint.Kind = want.String() + "-fallback"
			return endpoint, "选中候选为 TURN 中继，已回退到 " + want.String() + " 候选", true
		}
	}
	return ppv2.Endpoint{}, "选中候选为 TURN 中继且没有可用的直连候选", false
}

func endpointFromCandidate(candidate *webrtc.ICECandidate) (ppv2.Endpoint, bool) {
	switch candidate.Typ {
	case webrtc.ICECandidateTypeHost, webrtc.ICECandidateTypeSrflx, webrtc.ICECandidateTypePrflx:
	default:
		return ppv2.Endpoint{}, false
	}
	ip := net.ParseIP(candidate.Address)
	if ip == nil || candidate.Port == 0 {
		return ppv2.Endpoint{}, false
	}
	return ppv2.Endpoint{IP: ip, Port: int(candidate.Port), Kind: candidate.Typ.String()}, true
}

// playerEndpointInfo describes the player's NetherNet path for the observation
// snapshot (S1: endpoint_kind) and returns the best-effort player IP for the
// history directory (S2). When the selected candidate is a TURN relay, kind is
// "relay" and no IP is returned: the relay address is not the player, so the
// history records the source as unknown instead.
func playerEndpointInfo(remote net.Addr) (kind string, ip net.IP) {
	addr, ok := remote.(*nethernet.Addr)
	if !ok {
		return "", nil
	}
	if selected := addr.SelectedCandidate; selected != nil {
		switch selected.Typ {
		case webrtc.ICECandidateTypeRelay:
			return "relay", nil
		case webrtc.ICECandidateTypeHost, webrtc.ICECandidateTypeSrflx, webrtc.ICECandidateTypePrflx:
			return selected.Typ.String(), net.ParseIP(selected.Address)
		default:
			return "", nil
		}
	}
	// No candidate was selected: fall back to the best direct candidate, the
	// same order playerPPv2Endpoint uses.
	for _, want := range []webrtc.ICECandidateType{
		webrtc.ICECandidateTypeSrflx,
		webrtc.ICECandidateTypePrflx,
		webrtc.ICECandidateTypeHost,
	} {
		for index := range addr.Candidates {
			candidate := &addr.Candidates[index]
			if candidate.Typ != want {
				continue
			}
			ip := net.ParseIP(candidate.Address)
			if ip == nil || candidate.Port == 0 {
				continue
			}
			return want.String() + "-fallback", ip
		}
	}
	return "", nil
}

// candidateSummary describes the remote ICE candidates for debug logs. It is
// only called when PPv2 is enabled and Debug mode is on.
func candidateSummary(remote net.Addr) string {
	addr, ok := remote.(*nethernet.Addr)
	if !ok {
		return "非 NetherNet"
	}
	selected := "none"
	if addr.SelectedCandidate != nil {
		selected = fmt.Sprintf("%s %s:%d", addr.SelectedCandidate.Typ, addr.SelectedCandidate.Address, addr.SelectedCandidate.Port)
	}
	parts := make([]string, 0, len(addr.Candidates))
	for _, candidate := range addr.Candidates {
		parts = append(parts, fmt.Sprintf("%s %s:%d", candidate.Typ, candidate.Address, candidate.Port))
	}
	return fmt.Sprintf("selected=%s candidates=[%s]", selected, strings.Join(parts, ", "))
}

// relayStream is the subset of relay.Stream used by dialUpstream.
type relayStream = interface {
	ReadPacket() ([]byte, error)
	Write([]byte) (int, error)
	Close() error
}

// managementPPv2Dialer returns a self-address PPv2 dialer for connections that
// CubeDock itself makes to the upstream (ping, resource-pack probe/pull).
func managementPPv2Dialer(profile config.Profile) nemcraknet.UpstreamDialer {
	if !profile.ProxyProtocolV2 {
		return nil
	}
	return &ppv2.Dialer{Self: true}
}

func upstreamAddress(profile config.Profile) string {
	if profile.ConnectionMode == config.ConnectionTransfer {
		return profile.LimboUpstream
	}
	return profile.Upstream
}

func upstreamDescription(profile config.Profile) string {
	if profile.ConnectionMode == config.ConnectionTransfer {
		return fmt.Sprintf("limbo %s → %s", profile.LimboUpstream, profile.Upstream)
	}
	return profile.Upstream
}

func pingUpstream(ctx context.Context, profile config.Profile) (string, error) {
	if profile.ConnectionMode == config.ConnectionTransfer {
		// go-raknet's PingContext may wait indefinitely on a silent endpoint.
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if _, err := goraknet.PingContext(pingCtx, profile.LimboUpstream); err != nil {
			return "", err
		}
		return "limbo", nil
	}
	if profile.ProxyProtocolV2 {
		dialer := nemcraknet.Dialer{UpstreamDialer: &ppv2.Dialer{Self: true}}
		return bridge.PingServerWithDialer(ctx, profile.Upstream, dialer)
	}
	return bridge.PingServer(ctx, profile.Upstream)
}

// Done closes when the embedded limbo server exits.
func (p *limboProcess) Done() <-chan struct{} {
	if p == nil {
		return nil
	}
	return p.done
}

// Stop shuts the embedded limbo server down.
func (p *limboProcess) Stop() { p.stop() }

func (p *limboProcess) stop() {
	if p == nil {
		return
	}
	p.once.Do(func() {
		if p.cleanup != nil {
			p.cleanup()
		}
		if p.done != nil {
			select {
			case <-p.done:
			case <-time.After(3 * time.Second):
			}
		}
	})
}
