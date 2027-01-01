package upstreamclient

import (
	"context"
	"strings"
	"testing"

	"www.bamsoftware.com/git/dnstt.git/dns"
)

func TestEffectiveMTU(t *testing.T) {
	name, err := dns.ParseName("t.example.com")
	if err != nil {
		t.Fatal(err)
	}
	mtu := EffectiveMTU(name)
	if mtu < 80 {
		t.Fatalf("effective MTU too small: %d", mtu)
	}
	if mtu != dnsNameCapacity(name)-8-1-numPadding-1 {
		t.Fatalf("unexpected MTU formula result: %d", mtu)
	}
	// Longer domain must not yield a larger MTU.
	deep, err := dns.ParseName(strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + ".t.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if EffectiveMTU(deep) >= mtu {
		t.Fatalf("deeper domain MTU %d should be smaller than %d", EffectiveMTU(deep), mtu)
	}
}

func TestDialSessionValidation(t *testing.T) {
	ctx := context.Background()
	name, _ := dns.ParseName("t.example.com")
	if _, err := DialSession(ctx, SessionConfig{}); err == nil {
		t.Fatal("expected empty config error")
	}
	if _, err := DialSession(ctx, SessionConfig{Domain: name}); err == nil {
		t.Fatal("expected missing key error")
	}
	if _, err := DialSession(ctx, SessionConfig{Pubkey: make([]byte, 32), Domain: name, RemoteAddr: dummyAddr{}}); err == nil {
		t.Fatal("expected missing transport error")
	}
	if _, err := DialSession(ctx, SessionConfig{Pubkey: make([]byte, 32), Domain: name, Transport: nil, RemoteAddr: nil}); err == nil {
		t.Fatal("expected validation error")
	}
	// Too-deep domain leaves <80 bytes for the payload.
	deepParts := make([]string, 0, 8)
	for i := 0; i < 8; i++ {
		deepParts = append(deepParts, strings.Repeat("x", 40))
	}
	deep, err := dns.ParseName(strings.Join(deepParts, "."))
	if err == nil {
		if _, err := DialSession(ctx, SessionConfig{Pubkey: make([]byte, 32), Domain: deep, RemoteAddr: dummyAddr{}, Transport: &testPacketConn{}}); err == nil {
			t.Fatal("expected deep domain to be rejected")
		}
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := DialSession(cancelled, SessionConfig{}); err == nil {
		t.Fatal("expected cancelled context error")
	}
}
