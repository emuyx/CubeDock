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

// pullOp owns the raw NetEase connection of one pack pull or probe operation.
// Every operation gets its own state, so pull and probe for different profiles
// can run concurrently without sharing a connection or disconnecting each
// other (T2).
type pullOp struct {
	mu   sync.Mutex
	conn *nemcraknet.Conn
}

// setConn records the raw NetEase connection just dialed by this operation.
func (o *pullOp) setConn(conn *nemcraknet.Conn) {
	o.mu.Lock()
	o.conn = conn
	o.mu.Unlock()
}

// takeConn returns and clears the recorded raw NetEase connection so the
// puller can send a RakNet DisconnectNotification before closing.
func (o *pullOp) takeConn() *nemcraknet.Conn {
	o.mu.Lock()
	defer o.mu.Unlock()
	conn := o.conn
	o.conn = nil
	return conn
}

// sendDisconnect writes a RakNet DisconnectNotification (0x15) on this
// operation's connection. It is a no-op once the connection was taken or the
// operation never dialed.
func (o *pullOp) sendDisconnect() {
	raw := o.takeConn()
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
// gophertunnel network interface. It is used only by the pack puller/probe.
type neteaseV8 struct {
	logger   *slog.Logger
	upstream nemcraknet.UpstreamDialer
	op       *pullOp
}

func (n neteaseV8) DialContext(ctx context.Context, address string) (net.Conn, error) {
	dialer := nemcraknet.Dialer{UpstreamDialer: n.upstream}
	conn, err := dialer.DialContext(ctx, address)
	if err == nil && n.op != nil {
		n.op.setConn(conn)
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
