package lib

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net"
	"sync"
	"time"

	nemcraknet "github.com/Happy2018new/nemc-tan-lobby-solver/core/raknet"
	"github.com/sandertv/gophertunnel/minecraft"
)

var (
	pullConnMu  sync.Mutex
	pullConn    *nemcraknet.Conn
	pullConnGen uint64
)

// resetPullConn invalidates the connection recorded by a previous pull/probe
// operation so a delayed disconnect timer from that operation cannot affect
// the next one.
func resetPullConn() {
	pullConnMu.Lock()
	pullConnGen++
	pullConn = nil
	pullConnMu.Unlock()
}

func currentPullGen() uint64 {
	pullConnMu.Lock()
	defer pullConnMu.Unlock()
	return pullConnGen
}

// takePullConn returns the most recent raw NetEase connection so the puller can
// send a RakNet DisconnectNotification before closing. When gen is non-zero it
// must still match the current generation; stale timers get nil.
func takePullConn(gen uint64) *nemcraknet.Conn {
	pullConnMu.Lock()
	defer pullConnMu.Unlock()
	if gen != 0 && pullConnGen != gen {
		return nil
	}
	conn := pullConn
	pullConn = nil
	return conn
}

// sendPullDisconnect disconnects the connection owned by the current operation.
func sendPullDisconnect() {
	sendPullDisconnectGen(0)
}

// sendPullDisconnectGen writes a RakNet DisconnectNotification (0x15) on the
// connection of the given generation. gen == 0 means the current operation.
func sendPullDisconnectGen(gen uint64) {
	raw := takePullConn(gen)
	if raw == nil {
		return
	}
	if _, err := raw.Write([]byte{0x15}); err != nil {
		log.Printf("[packs] 发送 RakNet 断开包失败: %v", err)
		return
	}
	log.Printf("[packs] 已向服务器发送 RakNet 断开包")
	time.Sleep(300 * time.Millisecond)
}

// neteaseV8 adapts CubeDock's vendored NetEase RakNet v8 client to the
// gophertunnel network interface. It is used only by the pack puller.
type neteaseV8 struct {
	logger   *slog.Logger
	upstream nemcraknet.UpstreamDialer
}

func (n neteaseV8) DialContext(ctx context.Context, address string) (net.Conn, error) {
	dialer := nemcraknet.Dialer{UpstreamDialer: n.upstream}
	conn, err := dialer.DialContext(ctx, address)
	if err == nil {
		pullConnMu.Lock()
		pullConn = conn
		pullConnMu.Unlock()
	}
	return conn, err
}

func (n neteaseV8) PingContext(context.Context, string) ([]byte, error) {
	// NetEase v8 has no compatible RakNet ping in the vendored client; the
	// dialer falls back to DialContext when PingContext fails.
	return nil, errors.New("netease v8 ping is not supported")
}

func (n neteaseV8) Listen(string) (minecraft.NetworkListener, error) {
	return nil, errors.New("netease v8 listener is not supported")
}

func init() {
	minecraft.RegisterNetwork("netease-v8", func(logger *slog.Logger) minecraft.Network {
		return neteaseV8{logger: logger}
	})
}
