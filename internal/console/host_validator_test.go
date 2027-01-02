package console

import (
	"net"
	"testing"
	"time"
)

func TestHostValidatorRefreshesAfterNetworkChange(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	current := []net.IP{net.ParseIP("192.168.1.10")}
	calls := 0
	validator := &HostValidator{
		port:      8765,
		lanAccess: true,
		ttl:       hostCacheTTL,
		minGap:    hostRefreshMinGap,
		now:       func() time.Time { return now },
		address: func() []net.IP {
			calls++
			return append([]net.IP(nil), current...)
		},
	}

	if !validator.Allowed("127.0.0.1:8765") || !validator.Allowed("localhost:8765") {
		t.Fatal("loopback hosts must be allowed")
	}
	if !validator.Allowed("192.168.1.10:8765") {
		t.Fatal("current LAN address was rejected")
	}
	if validator.Allowed("192.168.1.10:9999") {
		t.Fatal("wrong port was accepted")
	}
	if validator.Allowed("evil.example:8765") {
		t.Fatal("unknown host was accepted")
	}

	// DHCP hands out a new address; the next request refreshes on the miss
	// without waiting for the cache TTL or restarting the console.
	now = now.Add(2 * time.Second)
	current = []net.IP{net.ParseIP("192.168.1.20")}
	if !validator.Allowed("192.168.1.20:8765") {
		t.Fatal("new LAN address was rejected after network change")
	}
	if validator.Allowed("192.168.1.10:8765") {
		t.Fatal("stale LAN address was still accepted")
	}
	if calls < 2 {
		t.Fatalf("interface lookup calls = %d, want refresh", calls)
	}
}

func TestHostValidatorRateLimitsRefreshOnMisses(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	calls := 0
	validator := &HostValidator{
		port:      8765,
		lanAccess: true,
		ttl:       hostCacheTTL,
		minGap:    hostRefreshMinGap,
		now:       func() time.Time { return now },
		address: func() []net.IP {
			calls++
			return []net.IP{net.ParseIP("192.168.1.10")}
		},
	}
	validator.Allowed("192.168.1.10:8765") // initial load
	before := calls
	for i := 0; i < 20; i++ {
		if validator.Allowed("bad-host:8765") {
			t.Fatal("unknown host was accepted")
		}
	}
	if calls != before {
		t.Fatalf("interface lookups = %d, want no refresh within the minimum gap", calls-before)
	}
	// After the gap, a miss refreshes once more.
	now = now.Add(hostRefreshMinGap)
	validator.Allowed("bad-host:8765")
	if calls != before+1 {
		t.Fatalf("interface lookups = %d, want one refresh after the gap", calls-before)
	}
}

func TestHostValidatorLoopbackOnlyRejectsLAN(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	calls := 0
	validator := NewHostValidator(8765, false)
	validator.now = func() time.Time { return now }
	validator.address = func() []net.IP {
		calls++
		return []net.IP{net.ParseIP("192.168.1.10")}
	}
	if !validator.Allowed("127.0.0.1:8765") || !validator.Allowed("localhost:8765") {
		t.Fatal("loopback hosts must be allowed")
	}
	if validator.Allowed("192.168.1.10:8765") {
		t.Fatal("LAN host was accepted without lan_access")
	}
	if calls != 0 {
		t.Fatalf("loopback-only validator enumerated interfaces (%d calls)", calls)
	}
}
