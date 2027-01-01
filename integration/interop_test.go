package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"www.bamsoftware.com/git/dnstt.git/noise"

	"example.com/dnstt-go/internal/client"
	"example.com/dnstt-go/internal/dns"
	"example.com/dnstt-go/internal/protocol"
	"example.com/dnstt-go/pkg/api"
)

// TestInteropUnmodifiedServerSession connects to an unmodified upstream
// dnstt-server through the Go client's session API and verifies bidirectional
// data and multiplexed streams.
func TestInteropUnmodifiedServerSession(t *testing.T) {
	echo := startEchoServer(t)
	srv := startUpstreamServer(t, echo.Addr())

	cfg := client.DefaultConfig()
	cfg.Domain = srv.domain
	cfg.Resolvers = []dns.Resolver{{Address: srv.udpAddr, Timeout: 2 * time.Second}}
	cfg.QueryTimeout = 5 * time.Second
	cfg.MaxOutstanding = 8

	adapter := protocol.NewUpstreamAdapter()
	c, err := client.New(cfg, adapter)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		start := time.Now()
		_ = c.Close()
		t.Logf("client.Close took %v", time.Since(start))
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	connectStart := time.Now()
	sess, err := c.ConnectSession(ctx, srv.pubHex)
	t.Logf("ConnectSession took %v", time.Since(connectStart))
	if err != nil {
		t.Fatalf("ConnectSession: %v\nserver log:\n%s", err, srv.logText())
	}
	defer sess.Close()

	// Two concurrent streams share one KCP/Noise/smux session.
	errCh := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func(i int) {
			errCh <- echoOverSessionStream(sess, fmt.Sprintf("interop-stream-%d-%d", i, time.Now().UnixNano()))
		}(i)
	}
	for i := 0; i < 2; i++ {
		if err := <-errCh; err != nil {
			t.Fatalf("stream echo: %v", err)
		}
	}
	t.Logf("stream echo complete at %v", time.Since(connectStart))

	st := sess.Stats()
	if st.QueriesAttempted == 0 || st.ResponsesReceived == 0 {
		t.Fatalf("expected DNS transport statistics, got %+v", st)
	}
	health := c.ResolverHealth()
	if h := health[srv.udpAddr]; h.Successes == 0 {
		t.Fatalf("expected resolver successes, got %+v", health)
	}
	closeStart := time.Now()
	if err := sess.Close(); err != nil {
		t.Fatalf("session close: %v", err)
	}
	t.Logf("sess.Close took %v", time.Since(closeStart))
	if _, err := sess.OpenStream(); err == nil {
		t.Fatal("OpenStream after Close should fail")
	}
}

func echoOverSessionStream(sess protocol.Session, msg string) error {
	stream, err := sess.OpenStream()
	if err != nil {
		return err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(8 * time.Second))
	if _, err := stream.Write([]byte(msg)); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(stream, buf); err != nil {
		return fmt.Errorf("read: %w", err)
	}
	if string(buf) != msg {
		return fmt.Errorf("echo mismatch: got %q want %q", buf, msg)
	}
	return nil
}

// TestInteropAPIHandleLocalForwarder exercises the gomobile-facing API and
// its bounded local TCP forwarder against the unmodified server.
func TestInteropAPIHandleLocalForwarder(t *testing.T) {
	echo := startEchoServer(t)
	srv := startUpstreamServer(t, echo.Addr())

	h, err := api.New(api.Options{
		Domain:           srv.domain,
		PublicKey:        srv.pubHex,
		Resolvers:        []string{srv.udpAddr},
		MaxOutstanding:   8,
		QueryTimeoutMs:   5000,
		ConnectTimeoutMs: 15000,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if err := h.Start(); err != nil {
		t.Fatalf("Start: %v\nserver log:\n%s", err, srv.logText())
	}
	var state struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(h.State()), &state); err != nil || state.State != "connected" {
		t.Fatalf("state = %s (err %v)", h.State(), err)
	}
	listenAddr, err := h.StartLocalListener("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	waitTCP(t, listenAddr, 3*time.Second)

	msg := "hello through api forwarder"
	if err := tcpEcho(listenAddr, msg, 8*time.Second); err != nil {
		t.Fatalf("tcp echo: %v\nhandle logs:\n%s\nstats:\n%s\nserver log:\n%s", err, h.Logs(), h.StatsJSON(), srv.logText())
	}

	// Bridge stream API (used by JNI/gomobile UIs).
	id, err := h.OpenStream()
	if err != nil {
		t.Fatalf("OpenStream: %v", err)
	}
	if _, err := h.WriteStream(id, []byte("bridge")); err != nil {
		t.Fatalf("WriteStream: %v", err)
	}
	got, err := h.ReadStream(id, 64)
	if err != nil || string(got) != "bridge" {
		t.Fatalf("ReadStream = %q, %v", got, err)
	}
	if err := h.CloseStream(id); err != nil {
		t.Fatal(err)
	}

	var stats map[string]interface{}
	if err := json.Unmarshal([]byte(h.StatsJSON()), &stats); err != nil {
		t.Fatalf("StatsJSON: %v", err)
	}
	if stats["queriesAttempted"].(float64) == 0 {
		t.Fatalf("stats missing queries: %s", h.StatsJSON())
	}
	if h.Logs() == "" {
		t.Fatal("expected diagnostic logs")
	}

	// Stop and reconnect on the same configured handle.
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.State(), `"stopped"`) {
		t.Fatalf("state after Stop: %s", h.State())
	}
	if err := h.Start(); err != nil {
		t.Fatalf("reconnect Start: %v", err)
	}
	listenAddr2, err := h.StartLocalListener("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	waitTCP(t, listenAddr2, 3*time.Second)
	if err := tcpEcho(listenAddr2, "after reconnect", 8*time.Second); err != nil {
		t.Fatalf("echo after reconnect: %v", err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Start(); err == nil {
		t.Fatal("Start after Close should fail")
	}
}

func tcpEcho(addr, msg string, timeout time.Duration) error {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.Write([]byte(msg)); err != nil {
		return err
	}
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(c, buf); err != nil {
		return err
	}
	if string(buf) != msg {
		return fmt.Errorf("mismatch: got %q want %q", buf, msg)
	}
	return nil
}

// TestInteropWrongKeyThenGoodKey verifies a wrong server key fails promptly
// and does not break the unmodified server for a subsequent valid session.
func TestInteropWrongKeyThenGoodKey(t *testing.T) {
	echo := startEchoServer(t)
	srv := startUpstreamServer(t, echo.Addr())

	wrongPriv, err := noise.GeneratePrivkey()
	if err != nil {
		t.Fatal(err)
	}
	wrongPub := noise.EncodeKey(noise.PubkeyFromPrivkey(wrongPriv))

	cfg := client.DefaultConfig()
	cfg.Domain = srv.domain
	cfg.Resolvers = []dns.Resolver{{Address: srv.udpAddr, Timeout: 1 * time.Second}}
	cfg.MaxOutstanding = 4
	c, err := client.New(cfg, protocol.NewUpstreamAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_, err = c.ConnectSession(ctx, wrongPub)
	cancel()
	if err == nil {
		t.Fatal("expected handshake with wrong public key to fail")
	}
	if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "deadline") {
		t.Fatalf("expected deadline/cancellation error, got %v", err)
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	sess, err := c.ConnectSession(ctx2, srv.pubHex)
	if err != nil {
		t.Fatalf("valid session after wrong key failed: %v\nserver log:\n%s", err, srv.logText())
	}
	defer sess.Close()
	if err := echoOverSessionStream(sess, "valid-after-wrong-key"); err != nil {
		t.Fatal(err)
	}
}

// TestInteropResolverFailoverLive configures a dead UDP resolver ahead of the
// live server and verifies sequential failover still establishes the tunnel.
func TestInteropResolverFailoverLive(t *testing.T) {
	echo := startEchoServer(t)
	srv := startUpstreamServer(t, echo.Addr())
	deadAddr := freeUDPAddr(t) // closed UDP port

	cfg := client.DefaultConfig()
	cfg.Domain = srv.domain
	cfg.Resolvers = []dns.Resolver{
		{Address: deadAddr, Timeout: 150 * time.Millisecond},
		{Address: srv.udpAddr, Timeout: 2 * time.Second},
	}
	cfg.MaxOutstanding = 4
	c, err := client.New(cfg, protocol.NewUpstreamAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	sess, err := c.ConnectSession(ctx, srv.pubHex)
	if err != nil {
		t.Fatalf("failover session failed: %v\nserver log:\n%s", err, srv.logText())
	}
	defer sess.Close()
	if err := echoOverSessionStream(sess, "failover-works"); err != nil {
		t.Fatal(err)
	}
	health := c.ResolverHealth()
	if health[deadAddr].Failures == 0 {
		t.Fatalf("expected failures on dead resolver, got %+v", health)
	}
	if health[srv.udpAddr].Successes == 0 {
		t.Fatalf("expected successes on live resolver, got %+v", health)
	}
}

// TestInteropUpstreamClientBaseline runs the unmodified upstream dnstt-client
// against the same unmodified server, proving the harness and pinned revision
// baseline work on this platform.
func TestInteropUpstreamClientBaseline(t *testing.T) {
	echo := startEchoServer(t)
	srv := startUpstreamServer(t, echo.Addr())
	ensureBuilt(t)

	localAddr := freeTCPAddr(t)
	cmd := exec.Command(clientBin, "-udp", srv.udpAddr, "-pubkey", srv.pubHex, srv.domain, localAddr)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
	})
	waitTCP(t, localAddr, 5*time.Second)
	if err := tcpEcho(localAddr, "upstream-baseline", 8*time.Second); err != nil {
		t.Fatalf("upstream client echo: %v", err)
	}
}
