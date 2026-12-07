package ppv2

import (
	"bytes"
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

func TestHeaderIPv4(t *testing.T) {
	header, err := Header(net.ParseIP("203.0.113.7"), 54321, net.ParseIP("198.51.100.9"), 19132)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x0D, 0x0A, 0x0D, 0x0A, 0x00, 0x0D, 0x0A, 0x51, 0x55, 0x49, 0x54, 0x0A,
		0x21, 0x12, 0x00, 0x0C,
		203, 0, 113, 7,
		198, 51, 100, 9,
		0xD4, 0x31,
		0x4A, 0xBC,
	}
	if !bytes.Equal(header, want) {
		t.Fatalf("header = %x, want %x", header, want)
	}
}

func TestHeaderIPv6(t *testing.T) {
	header, err := Header(net.ParseIP("2001:db8::1"), 1000, net.ParseIP("2001:db8::2"), 19132)
	if err != nil {
		t.Fatal(err)
	}
	if len(header) != 52 {
		t.Fatalf("header length = %d, want 52", len(header))
	}
	if header[12] != 0x21 || header[13] != 0x22 {
		t.Fatalf("version/family = %02x/%02x", header[12], header[13])
	}
	if got := int(header[14])<<8 | int(header[15]); got != 36 {
		t.Fatalf("address length = %d, want 36", got)
	}
	if !bytes.HasPrefix(header[16:], net.ParseIP("2001:db8::1").To16()) {
		t.Fatalf("source address mismatch: %x", header[16:32])
	}
}

func TestHeaderFamilyMismatch(t *testing.T) {
	if _, err := Header(net.ParseIP("127.0.0.1"), 1, net.ParseIP("2001:db8::2"), 2); err == nil {
		t.Fatal("expected family mismatch error")
	}
}

func TestHeaderInvalidPort(t *testing.T) {
	if _, err := Header(net.ParseIP("127.0.0.1"), 0, net.ParseIP("127.0.0.1"), 2); err == nil {
		t.Fatal("expected invalid port error")
	}
}

// udpPeer starts a UDP listener and returns its address plus a channel that
// yields each received datagram.
func udpPeer(t *testing.T) (*net.UDPAddr, <-chan []byte) {
	t.Helper()
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	received := make(chan []byte, 8)
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := listener.ReadFromUDP(buf)
			if err != nil {
				return
			}
			packet := append([]byte(nil), buf[:n]...)
			received <- packet
			if bytes.HasSuffix(packet, []byte("hello")) {
				_, _ = listener.WriteToUDP([]byte("ok"), addr)
			}
		}
	}()
	return listener.LocalAddr().(*net.UDPAddr), received
}

func TestDialerPrependsFirstDatagramThenStops(t *testing.T) {
	peer, received := udpPeer(t)
	endpoint := Endpoint{IP: net.ParseIP("127.0.0.1"), Port: 12345, Kind: "srflx"}

	dialer := &Dialer{Endpoint: endpoint}
	conn, err := dialer.DialContext(context.Background(), "udp", peer.String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	first := <-received
	if !bytes.HasPrefix(first, Signature[:]) {
		t.Fatalf("first datagram missing PROXY header: %x", first)
	}
	if !bytes.HasSuffix(first, []byte("hello")) {
		t.Fatalf("first datagram missing payload: %x", first)
	}

	reply := make([]byte, 64)
	if _, err := conn.Read(reply); err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Write([]byte("world")); err != nil {
		t.Fatal(err)
	}
	second := <-received
	if !bytes.Equal(second, []byte("world")) {
		t.Fatalf("second datagram should be headerless, got %x", second)
	}
}

func TestDialerRefreshesHeaderAfterInterval(t *testing.T) {
	peer, received := udpPeer(t)
	endpoint := Endpoint{IP: net.ParseIP("127.0.0.1"), Port: 12345, Kind: "host"}

	var mu sync.Mutex
	now := time.Unix(0, 0)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	dialer := &Dialer{Endpoint: endpoint, Now: clock, Refresh: 20 * time.Minute}
	conn, err := dialer.DialContext(context.Background(), "udp", peer.String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if first := <-received; !bytes.HasPrefix(first, Signature[:]) {
		t.Fatalf("first datagram missing header: %x", first)
	}
	reply := make([]byte, 64)
	if _, err := conn.Read(reply); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("plain")); err != nil {
		t.Fatal(err)
	}
	if second := <-received; !bytes.Equal(second, []byte("plain")) {
		t.Fatalf("second datagram should be headerless: %x", second)
	}

	mu.Lock()
	now = now.Add(21 * time.Minute)
	mu.Unlock()

	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if refreshed := <-received; !bytes.HasPrefix(refreshed, Signature[:]) {
		t.Fatalf("refreshed datagram missing header: %x", refreshed)
	}
}

func TestDialerSelfUsesLocalAddressAsSource(t *testing.T) {
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	type datagram struct {
		packet []byte
		from   *net.UDPAddr
	}
	received := make(chan datagram, 1)
	go func() {
		buf := make([]byte, 1024)
		n, addr, err := listener.ReadFromUDP(buf)
		if err != nil {
			return
		}
		received <- datagram{packet: append([]byte(nil), buf[:n]...), from: addr}
	}()

	dialer := &Dialer{Self: true}
	conn, err := dialer.DialContext(context.Background(), "udp", listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	got := <-received
	if len(got.packet) < 28 {
		t.Fatalf("datagram too short: %x", got.packet)
	}
	if !bytes.HasPrefix(got.packet, Signature[:]) || got.packet[13] != 0x12 {
		t.Fatalf("missing UDP4 header: %x", got.packet)
	}
	srcPort := int(got.packet[24])<<8 | int(got.packet[25])
	dstPort := int(got.packet[26])<<8 | int(got.packet[27])
	if srcPort != got.from.Port || dstPort != got.from.Port {
		t.Fatalf("ports src=%d dst=%d, want %d", srcPort, dstPort, got.from.Port)
	}
	if !net.IP(got.packet[16:20]).Equal(got.from.IP) || !net.IP(got.packet[20:24]).Equal(got.from.IP) {
		t.Fatalf("addresses src=%v dst=%v, want %v", net.IP(got.packet[16:20]), net.IP(got.packet[20:24]), got.from.IP)
	}
}
