package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	dnsx "example.com/dnstt-go/internal/dns"
	"example.com/dnstt-go/internal/protocol"
)

func TestConfigValidation(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Validate() == nil {
		t.Fatal("expected missing config to fail")
	}
	cfg.Domain = "t.example"
	cfg.Resolvers = []dnsx.Resolver{{Address: "127.0.0.1:53"}}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	cases := []struct {
		name string
		mut  func(*Config)
	}{
		{"no domain", func(c *Config) { c.Domain = "" }},
		{"no resolvers", func(c *Config) { c.Resolvers = nil }},
		{"empty resolver", func(c *Config) { c.Resolvers = []dnsx.Resolver{{Address: ""}} }},
		{"bad resolver scheme", func(c *Config) { c.Resolvers = []dnsx.Resolver{{Address: "ftp://x"}} }},
		{"duplicate resolver", func(c *Config) {
			c.Resolvers = []dnsx.Resolver{{Address: "1.1.1.1"}, {Address: "1.1.1.1"}}
		}},
		{"negative resolver timeout", func(c *Config) {
			c.Resolvers = []dnsx.Resolver{{Address: "1.1.1.1", Timeout: -time.Second}}
		}},
		{"zero max outstanding", func(c *Config) { c.MaxOutstanding = 0 }},
		{"too many outstanding", func(c *Config) { c.MaxOutstanding = 1025 }},
		{"negative interval", func(c *Config) { c.QueryInterval = -time.Millisecond }},
		{"negative timeout", func(c *Config) { c.QueryTimeout = -time.Millisecond }},
		{"negative max interval", func(c *Config) { c.MaxQueryInterval = -time.Millisecond }},
		{"compression enabled", func(c *Config) { c.EnableCompress = true }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := DefaultConfig()
			c.Domain = "t.example"
			c.Resolvers = []dnsx.Resolver{{Address: "127.0.0.1:53"}}
			tc.mut(&c)
			if err := c.Validate(); err == nil {
				t.Fatalf("expected validation error for %+v", c)
			}
		})
	}
}

func TestNewRejectsNilAdapter(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Domain = "t.example"
	cfg.Resolvers = []dnsx.Resolver{{Address: "127.0.0.1:53"}}
	if _, err := New(cfg, nil); err == nil {
		t.Fatal("expected nil adapter to be rejected")
	}
}

// fakeAdapter is a legacy Adapter that only implements Dial.
type fakeAdapter struct {
	dial   func(ctx context.Context, ex protocol.DNSExchanger, cfg protocol.Config) (net.Conn, error)
	closed bool
}

func (f *fakeAdapter) Dial(ctx context.Context, ex protocol.DNSExchanger, cfg protocol.Config) (net.Conn, error) {
	return f.dial(ctx, ex, cfg)
}
func (f *fakeAdapter) Close() error { f.closed = true; return nil }

func newTestClient(t *testing.T, adapter protocol.Adapter) *Client {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Domain = "t.example"
	cfg.Resolvers = []dnsx.Resolver{{Address: "127.0.0.1:53"}}
	c, err := New(cfg, adapter)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLegacyAdapterConnectAndSession(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	adapter := &fakeAdapter{dial: func(ctx context.Context, ex protocol.DNSExchanger, cfg protocol.Config) (net.Conn, error) {
		if ex == nil {
			return nil, errors.New("nil exchanger")
		}
		if cfg.Domain != "t.example" || cfg.MaxOutstanding != 16 {
			return nil, errors.New("unexpected protocol config")
		}
		return a, nil
	}}
	c := newTestClient(t, adapter)
	defer c.Close()

	conn, err := c.Connect(context.Background(), strings.Repeat("00", 32))
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = b.Write([]byte("hi"))
	}()
	buf := make([]byte, 2)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "hi" {
		t.Fatalf("read=%q err=%v", buf, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}

	// A second connection via the legacy adapter wraps a single stream in a
	// legacySession; only one stream may be opened.
	c2, s2 := net.Pipe()
	defer s2.Close()
	adapter.dial = func(context.Context, protocol.DNSExchanger, protocol.Config) (net.Conn, error) {
		return c2, nil
	}
	c3 := newTestClient(t, adapter)
	defer c3.Close()
	sess, err := c3.ConnectSession(context.Background(), strings.Repeat("00", 32))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sess.OpenStream(); err != nil {
		t.Fatalf("first OpenStream: %v", err)
	}
	if _, err := sess.OpenStream(); err == nil {
		t.Fatal("second OpenStream on legacy session should fail")
	}
	if sess.Stats() != (protocol.Stats{}) {
		t.Fatalf("legacy stats should be zero: %+v", sess.Stats())
	}
	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.OpenStream(); err == nil {
		t.Fatal("OpenStream after Close should fail")
	}
	if err := sess.Close(); err != nil {
		t.Fatalf("second Close should be nil: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sess.OpenStreamContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context error, got %v", err)
	}
}

func TestConnectErrorsAndClose(t *testing.T) {
	adapter := &fakeAdapter{dial: func(context.Context, protocol.DNSExchanger, protocol.Config) (net.Conn, error) {
		return nil, errors.New("dial failed")
	}}
	c := newTestClient(t, adapter)
	if _, err := c.ConnectSession(context.Background(), strings.Repeat("00", 32)); err == nil {
		t.Fatal("expected dial error")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if !adapter.closed {
		t.Fatal("adapter not closed")
	}
	if _, err := c.ConnectSession(context.Background(), strings.Repeat("00", 32)); err == nil {
		t.Fatal("expected closed client error")
	}
	if err := c.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestResolverManagement(t *testing.T) {
	adapter := &fakeAdapter{dial: func(context.Context, protocol.DNSExchanger, protocol.Config) (net.Conn, error) {
		return nil, errors.New("unused")
	}}
	c := newTestClient(t, adapter)
	defer c.Close()

	if err := c.AddResolver(dnsx.Resolver{Address: "https://dns.example/dns-query"}); err != nil {
		t.Fatalf("add valid: %v", err)
	}
	if err := c.AddResolver(dnsx.Resolver{Address: "ftp://bad"}); err == nil {
		t.Fatal("add invalid resolver should fail")
	}
	if err := c.AddResolver(dnsx.Resolver{Address: "https://dns.example/dns-query"}); err == nil {
		t.Fatal("duplicate add should fail")
	}
	if !c.RemoveResolver("https://dns.example/dns-query") {
		t.Fatal("remove should succeed")
	}
	if c.RemoveResolver("missing") {
		t.Fatal("removing missing should return false")
	}
	b, _ := json.Marshal(c.ResolverHealth())
	if string(b) != "{}" {
		t.Fatalf("expected no health records before any exchange, got %s", b)
	}
	c.ResetResolverHealth()
}

func TestConnectWithTimeout(t *testing.T) {
	adapter := &fakeAdapter{dial: func(ctx context.Context, _ protocol.DNSExchanger, _ protocol.Config) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	c := newTestClient(t, adapter)
	defer c.Close()
	start := time.Now()
	_, err := c.ConnectWithTimeout(context.Background(), strings.Repeat("00", 32), 40*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v want deadline exceeded", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("timeout not enforced: %v", time.Since(start))
	}
}
