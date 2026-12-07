// Package ppv2 implements the HAProxy PROXY Protocol v2 header for UDP
// upstream connections.
//
// Nukkit-MOT (and similar servers with UDP PPv2 support) expect the binary
// header prepended to a datagram that still carries the RakNet payload. The
// server strips the header in place, replaces the source address with the
// player address from the header, and remembers a proxy→player mapping for
// later headerless datagrams from the same proxy socket.
//
// The Dialer below therefore prepends the header until the upstream sends
// anything back (which proves the header was accepted), then refreshes it
// periodically so the server-side mapping never expires.
package ppv2

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// Signature is the fixed 12-byte PROXY protocol v2 signature.
var Signature = [12]byte{0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A}

const (
	versionCommandProxy = 0x21 // version 2, PROXY command
	familyUDP4          = 0x12 // AF_INET, SOCK_DGRAM
	familyUDP6          = 0x22 // AF_INET6, SOCK_DGRAM

	ipv4AddrLen = 12
	ipv6AddrLen = 36

	// DefaultRefresh keeps the server-side proxy→player mapping alive. Nukkit
	// expires the mapping after 31 minutes of inactivity.
	DefaultRefresh = 20 * time.Minute
)

// Endpoint identifies the player address advertised to the upstream.
type Endpoint struct {
	IP   net.IP
	Port int
	// Kind is the ICE candidate type (host/srflx/prflx) for diagnostics.
	Kind string
}

// Header builds a PROXY v2 PROXY command header for a UDP flow. src is the
// player address, dst is the proxy's outbound socket address. Both addresses
// must use the same family.
func Header(src net.IP, srcPort int, dst net.IP, dstPort int) ([]byte, error) {
	if src == nil || dst == nil {
		return nil, errors.New("PROXY v2 地址为空")
	}
	if srcPort < 1 || srcPort > 65535 || dstPort < 1 || dstPort > 65535 {
		return nil, errors.New("PROXY v2 端口无效")
	}

	src4, dst4 := src.To4(), dst.To4()
	switch {
	case src4 != nil && dst4 != nil:
		return buildHeader(familyUDP4, ipv4AddrLen, src4, dst4, srcPort, dstPort, 4), nil
	case src4 == nil && dst4 == nil:
		src16, dst16 := src.To16(), dst.To16()
		if src16 == nil || dst16 == nil {
			return nil, errors.New("PROXY v2 IPv6 地址无效")
		}
		return buildHeader(familyUDP6, ipv6AddrLen, src16, dst16, srcPort, dstPort, 16), nil
	default:
		return nil, errors.New("PROXY v2 源/目的地址族不一致")
	}
}

func buildHeader(family byte, addrLen int, src, dst []byte, srcPort, dstPort, width int) []byte {
	header := make([]byte, 16+addrLen)
	copy(header[:12], Signature[:])
	header[12] = versionCommandProxy
	header[13] = family
	binary.BigEndian.PutUint16(header[14:16], uint16(addrLen))
	offset := 16
	copy(header[offset:offset+width], src)
	offset += width
	copy(header[offset:offset+width], dst)
	offset += width
	binary.BigEndian.PutUint16(header[offset:offset+2], uint16(srcPort))
	offset += 2
	binary.BigEndian.PutUint16(header[offset:offset+2], uint16(dstPort))
	return header
}

// Dialer wraps an upstream UDP dialer and prepends the PROXY header to the
// first datagram(s) of each connection.
type Dialer struct {
	Endpoint Endpoint
	// Self advertises the dialer's own local address as both source and
	// destination. It is used for management connections (upstream ping,
	// resource-pack probe/pull) when the upstream whitelists CubeDock's IP.
	Self bool
	// Logf receives low-volume diagnostics; it never receives the player IP.
	Logf func(string)
	// Refresh overrides DefaultRefresh; tests may set it.
	Refresh time.Duration
	// Now overrides the clock; tests may set it.
	Now func() time.Time
	// Dial overrides the underlying UDP dialer; tests may set it.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
}

// DialContext dials the upstream and returns a connection that sends the
// PROXY header according to the rules documented on package ppv2.
func (d *Dialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dial := d.Dial
	if dial == nil {
		dialer := &net.Dialer{}
		dial = dialer.DialContext
	}
	conn, err := dial(ctx, network, address)
	if err != nil {
		return nil, err
	}
	local, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("PROXY v2 需要 UDP 连接，实际为 %T", conn.LocalAddr())
	}
	srcIP, srcPort := d.Endpoint.IP, d.Endpoint.Port
	kind := d.Endpoint.Kind
	if d.Self || srcIP == nil {
		srcIP, srcPort = local.IP, local.Port
		kind = "self"
	}
	header, err := Header(srcIP, srcPort, local.IP, local.Port)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	now := d.Now
	if now == nil {
		now = time.Now
	}
	refresh := d.Refresh
	if refresh <= 0 {
		refresh = DefaultRefresh
	}
	if d.Logf != nil {
		if d.Self {
			d.Logf("已准备 PROXY v2 头（管理连接）")
		} else {
			d.Logf(fmt.Sprintf("已准备 PROXY v2 头（玩家候选=%s）", kind))
		}
	}
	return &headerConn{
		Conn:    conn,
		header:  header,
		now:     now,
		refresh: refresh,
		logf:    d.Logf,
	}, nil
}

type headerConn struct {
	net.Conn

	mu         sync.Mutex
	header     []byte
	confirmed  bool
	lastHeader time.Time
	now        func() time.Time
	refresh    time.Duration
	logf       func(string)
}

// Write prepends the header until the upstream has answered, then only once
// per refresh interval.
func (c *headerConn) Write(b []byte) (int, error) {
	c.mu.Lock()
	need := !c.confirmed || c.now().Sub(c.lastHeader) >= c.refresh
	var payload []byte
	if need {
		payload = make([]byte, 0, len(c.header)+len(b))
		payload = append(payload, c.header...)
		payload = append(payload, b...)
		c.lastHeader = c.now()
	}
	c.mu.Unlock()

	if !need {
		return c.Conn.Write(b)
	}
	written, err := c.Conn.Write(payload)
	if err != nil {
		return 0, err
	}
	if written != len(payload) {
		return 0, io.ErrShortWrite
	}
	return len(b), nil
}

// Read marks the header as accepted as soon as the upstream sends anything.
func (c *headerConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if n > 0 {
		c.mu.Lock()
		first := !c.confirmed
		c.confirmed = true
		c.mu.Unlock()
		if first && c.logf != nil {
			c.logf("上游已响应，PROXY v2 头已生效")
		}
	}
	return n, err
}
