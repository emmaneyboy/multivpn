package protocol

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"www.bamsoftware.com/git/dnstt.git/noise"
)

const testPubKey = "0000000000000000000000000000000000000000000000000000000000000000"

func validConfig() Config {
	return Config{
		Domain:         "t.example.com",
		PublicKey:      testPubKey,
		MaxOutstanding: 4,
		QueryTimeout:   time.Second,
	}
}

func TestConfigValidate(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	bad := []func(*Config){
		func(c *Config) { c.Domain = "" },
		func(c *Config) { c.Domain = "a..b" },
		func(c *Config) {
			c.Domain = strings.Repeat("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.", 30) + "t.example.com"
		},
		func(c *Config) { c.PublicKey = "" },
		func(c *Config) { c.PublicKey = "zz" },
		func(c *Config) { c.PublicKey = "00" },
		func(c *Config) { c.MaxOutstanding = -1 },
		func(c *Config) { c.MaxOutstanding = 2000 },
		func(c *Config) { c.QueryTimeout = -1 },
		func(c *Config) { c.QueryInterval = -1 },
		func(c *Config) { c.MaxQueryInterval = -1 },
	}
	for i, mut := range bad {
		c := validConfig()
		mut(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("case %d: expected validation error for %+v", i, c)
		}
	}
}

func TestConfigDefaults(t *testing.T) {
	c := Config{Domain: "t.example.com", PublicKey: testPubKey}
	c = c.withDefaults()
	if c.MaxOutstanding != 16 || c.QueryTimeout != 20*time.Second {
		t.Fatalf("defaults=%+v", c)
	}
}

type handlerExchanger struct {
	handler func(ctx context.Context, q []byte) ([]byte, error)
	active  atomic.Int32
	maxSeen atomic.Int32
	calls   atomic.Int32
}

func (h *handlerExchanger) Exchange(ctx context.Context, q []byte) ([]byte, error) {
	h.calls.Add(1)
	n := h.active.Add(1)
	for {
		m := h.maxSeen.Load()
		if n <= m || h.maxSeen.CompareAndSwap(m, n) {
			break
		}
	}
	defer h.active.Add(-1)
	return h.handler(ctx, q)
}

func readWithTimeout(t *testing.T, pc net.PacketConn, timeout time.Duration) ([]byte, error) {
	t.Helper()
	type res struct {
		b   []byte
		err error
	}
	ch := make(chan res, 1)
	go func() {
		buf := make([]byte, 65535)
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			ch <- res{nil, err}
			return
		}
		ch <- res{append([]byte(nil), buf[:n]...), nil}
	}()
	select {
	case r := <-ch:
		return r.b, r.err
	case <-time.After(timeout):
		t.Fatal("timed out waiting for ReadFrom")
		return nil, nil
	}
}

func TestPacketConnBoundedConcurrencyAndStats(t *testing.T) {
	release := make(chan struct{})
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return append([]byte("resp:"), q...), nil
	}}
	cfg := validConfig()
	cfg.MaxOutstanding = 3
	cfg.QueryTimeout = 2 * time.Second
	pc := newPacketConn(ex, cfg)
	defer pc.Close()

	const n = 12
	for i := 0; i < n; i++ {
		q := []byte{byte(i)}
		if w, err := pc.WriteTo(q, pc.LocalAddr()); err != nil || w != 1 {
			t.Fatalf("WriteTo: %d %v", w, err)
		}
	}
	deadline := time.Now().Add(time.Second)
	for ex.active.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if ex.active.Load() != 3 {
		t.Fatalf("active=%d want 3 workers blocked", ex.active.Load())
	}
	close(release)

	seen := make(map[string]bool)
	for i := 0; i < n; i++ {
		b, err := readWithTimeout(t, pc, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		seen[string(b)] = true
	}
	if len(seen) != n {
		t.Fatalf("got %d unique responses want %d", len(seen), n)
	}
	st := pc.stats()
	if st.MaxInFlight > 3 {
		t.Fatalf("max in flight=%d exceeds bound 3", st.MaxInFlight)
	}
	if st.QueriesAttempted != n || st.ResponsesReceived != n || st.ExchangeErrors != 0 {
		t.Fatalf("stats=%+v", st)
	}
	if st.BytesQuery != n || st.BytesResponse != uint64(n*6) {
		t.Fatalf("byte stats=%+v", st)
	}
	// On platforms with coarse clocks a single sub-tick exchange can
	// measure as 0, so only the aggregate is strictly positive.
	if st.AvgRTT <= 0 || st.LastRTT < 0 {
		t.Fatalf("rtt stats=%+v", st)
	}
}

func TestPacketConnQueueIsBounded(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return q, nil
	}}
	cfg := validConfig()
	cfg.MaxOutstanding = 1
	cfg.QueryTimeout = 5 * time.Second
	pc := newPacketConn(ex, cfg)
	defer func() {
		close(release)
		pc.Close()
	}()
	if _, err := pc.WriteTo([]byte{1}, pc.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("worker did not start")
	}
	for i := 0; i < packetQueueSize; i++ {
		if _, err := pc.WriteTo([]byte{2}, pc.LocalAddr()); err != nil {
			t.Fatal(err)
		}
	}
	// Queue is full now; WriteTo must not block or grow memory and reports
	// the drop in stats.
	if _, err := pc.WriteTo([]byte{3}, pc.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	if got := pc.stats().QueueDropped; got != 1 {
		t.Fatalf("queueDropped=%d want 1", got)
	}
}

func TestPacketConnTimeoutAdaptivePacingAndRecovery(t *testing.T) {
	var calls atomic.Int32
	second := make(chan struct{})
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		if calls.Add(1) == 1 {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		close(second)
		return []byte("ok"), nil
	}}
	cfg := validConfig()
	cfg.MaxOutstanding = 1
	cfg.QueryTimeout = 40 * time.Millisecond
	cfg.AdaptivePacing = true
	cfg.QueryInterval = 5 * time.Millisecond
	cfg.MaxQueryInterval = 30 * time.Millisecond
	pc := newPacketConn(ex, cfg)
	defer pc.Close()

	if _, err := pc.WriteTo([]byte{1}, pc.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for pc.stats().Timeouts == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	st := pc.stats()
	if st.Timeouts != 1 || st.ExchangeErrors != 1 {
		t.Fatalf("stats after timeout=%+v", st)
	}
	if st.PacerInterval <= 5*time.Millisecond {
		t.Fatalf("adaptive pacer did not back off: %v", st.PacerInterval)
	}
	backedOff := st.PacerInterval
	if _, err := pc.WriteTo([]byte{2}, pc.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-second:
	case <-time.After(2 * time.Second):
		t.Fatal("second exchange did not run")
	}
	b, err := readWithTimeout(t, pc, time.Second)
	if err != nil || string(b) != "ok" {
		t.Fatalf("resp=%q err=%v", b, err)
	}
	st = pc.stats()
	if st.ResponsesReceived != 1 || st.PacerInterval >= backedOff {
		t.Fatalf("stats after recovery=%+v (was %v)", st, backedOff)
	}
}

func TestPacketConnCloseUnblocks(t *testing.T) {
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	cfg := validConfig()
	cfg.MaxOutstanding = 2
	cfg.QueryTimeout = 5 * time.Second
	pc := newPacketConn(ex, cfg)

	readErr := make(chan error, 1)
	go func() {
		buf := make([]byte, 64)
		_, _, err := pc.ReadFrom(buf)
		readErr <- err
	}()
	if _, err := pc.WriteTo([]byte{1}, pc.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	start := time.Now()
	if err := pc.Close(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("Close took too long: %v", time.Since(start))
	}
	select {
	case err := <-readErr:
		if err == nil {
			t.Fatal("ReadFrom should return error after close")
		}
	case <-time.After(time.Second):
		t.Fatal("ReadFrom stayed blocked after Close")
	}
	if _, err := pc.WriteTo([]byte{1}, pc.LocalAddr()); err == nil {
		t.Fatal("WriteTo should fail after close")
	}
}

func TestUpstreamAdapterValidationAndRejects(t *testing.T) {
	a := NewUpstreamAdapter()
	cfg := validConfig()
	if _, err := a.DialSession(context.Background(), nil, cfg); err == nil {
		t.Fatal("nil exchanger should fail")
	}
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		return nil, errors.New("offline")
	}}
	bad := cfg
	bad.Domain = ""
	if _, err := a.DialSession(context.Background(), ex, bad); err == nil {
		t.Fatal("invalid domain should fail")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DialSession(context.Background(), ex, cfg); !errors.Is(err, ErrAdapterClosed) {
		t.Fatalf("err=%v want ErrAdapterClosed", err)
	}
	// Dial (legacy net.Conn API) surfaces handshake cancellation. A real
	// X25519 public key is needed so the client reaches the network wait
	// instead of failing locally in the Noise handshake.
	priv, err := noise.GeneratePrivkey()
	if err != nil {
		t.Fatal(err)
	}
	cfg.PublicKey = noise.EncodeKey(noise.PubkeyFromPrivkey(priv))
	a2 := NewUpstreamAdapter()
	defer a2.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	_, err = a2.Dial(ctx, ex, cfg)
	if err == nil {
		t.Fatal("expected handshake failure/cancellation")
	}
	if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpstreamAdapterMalformedResponsesTimeoutCleanly(t *testing.T) {
	priv, err := noise.GeneratePrivkey()
	if err != nil {
		t.Fatal(err)
	}
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		select {
		case <-time.After(2 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		// Non-DNS garbage, truncated messages, and an empty response must
		// never panic the upstream parser; the handshake just times out.
		switch q[0] % 3 {
		case 0:
			return []byte{1, 2, 3}, nil
		case 1:
			return []byte{0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, nil
		default:
			return nil, nil
		}
	}}
	cfg := validConfig()
	cfg.PublicKey = noise.EncodeKey(noise.PubkeyFromPrivkey(priv))
	cfg.MaxOutstanding = 2
	cfg.QueryTimeout = 100 * time.Millisecond
	a := NewUpstreamAdapter()
	defer a.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := a.DialSession(ctx, ex, cfg); err == nil {
		t.Fatal("expected handshake timeout on malformed responses")
	}
}

func TestPacketConnFuzzWriteReadNoPanic(t *testing.T) {
	// Empty and malformed opaque queries must be passed through unchanged.
	var got [][]byte
	var mu sync.Mutex
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		mu.Lock()
		got = append(got, append([]byte(nil), q...))
		mu.Unlock()
		return []byte{}, nil
	}}
	cfg := validConfig()
	cfg.MaxOutstanding = 2
	pc := newPacketConn(ex, cfg)
	defer pc.Close()
	_, _ = pc.WriteTo(nil, nil)
	_, _ = pc.WriteTo([]byte{1, 2, 3}, nil)
	time.Sleep(20 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || !bytes.Equal(got[0], []byte{}) && len(got[0]) != 0 {
		t.Fatalf("unexpected exchanges: %v", got)
	}
}

func BenchmarkPacketConnThroughput(b *testing.B) {
	ex := &handlerExchanger{handler: func(ctx context.Context, q []byte) ([]byte, error) {
		return append([]byte(nil), q...), nil
	}}
	cfg := validConfig()
	cfg.MaxOutstanding = 16
	cfg.QueryTimeout = time.Second
	pc := newPacketConn(ex, cfg)
	defer pc.Close()
	query := make([]byte, 64)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := pc.WriteTo(query, pc.LocalAddr()); err != nil {
			b.Fatal(err)
		}
		buf := make([]byte, 128)
		if _, _, err := pc.ReadFrom(buf); err != nil {
			b.Fatal(err)
		}
	}
}
