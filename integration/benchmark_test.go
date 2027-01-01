package integration_test

import (
	"context"
	"errors"
	"io"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"example.com/dnstt-go/internal/client"
	"example.com/dnstt-go/internal/dns"
	"example.com/dnstt-go/internal/protocol"
	"example.com/dnstt-go/pkg/api"
)

func warmupEcho(addr string, payload []byte) error {
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write(payload); err != nil {
		return err
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(c, buf); err != nil {
		return err
	}
	if string(buf) != string(payload) {
		return errors.New("warmup echo mismatch")
	}
	return nil
}

func runEchoBenchmark(b *testing.B, addr string, payload []byte) {
	b.Helper()
	if err := warmupEcho(addr, payload); err != nil {
		b.Fatalf("warmup echo: %v", err)
	}
	buf := make([]byte, len(payload))
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err != nil {
			b.Fatal(err)
		}
		_ = c.SetDeadline(time.Now().Add(10 * time.Second))
		if _, err := c.Write(payload); err != nil {
			_ = c.Close()
			b.Fatal(err)
		}
		if _, err := io.ReadFull(c, buf); err != nil {
			_ = c.Close()
			b.Fatal(err)
		}
		_ = c.Close()
	}
	b.StopTimer()
}

// BenchmarkTunnelEchoGo measures one new forwarded TCP connection + 512-byte
// echo round trip through this project against the unmodified upstream server.
func BenchmarkTunnelEchoGo(b *testing.B) {
	echo := startEchoServer(b)
	srv := startUpstreamServer(b, echo.Addr())
	h, err := api.New(api.Options{
		Domain:           srv.domain,
		PublicKey:        srv.pubHex,
		Resolvers:        []string{srv.udpAddr},
		MaxOutstanding:   8,
		QueryTimeoutMs:   5000,
		ConnectTimeoutMs: 15000,
	})
	if err != nil {
		b.Fatal(err)
	}
	defer h.Close()
	if err := h.Start(); err != nil {
		b.Fatalf("Start: %v", err)
	}
	addr, err := h.StartLocalListener("127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	waitTCP(b, addr, 3*time.Second)
	payload := make([]byte, 512)
	for i := range payload {
		payload[i] = byte(i)
	}
	runEchoBenchmark(b, addr, payload)
}

// BenchmarkTunnelEchoUpstreamClient measures the same workload using the
// unmodified upstream dnstt-client binary, server, resolver, and echo service.
func BenchmarkTunnelEchoUpstreamClient(b *testing.B) {
	echo := startEchoServer(b)
	srv := startUpstreamServer(b, echo.Addr())
	ensureBuilt(b)
	localAddr := freeTCPAddr(b)
	cmd := exec.Command(clientBin, "-udp", srv.udpAddr, "-pubkey", srv.pubHex, srv.domain, localAddr)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		b.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	waitTCP(b, localAddr, 5*time.Second)
	payload := make([]byte, 512)
	for i := range payload {
		payload[i] = byte(i)
	}
	runEchoBenchmark(b, localAddr, payload)
}

// TestInteropCancelDuringHandshake verifies context cancellation aborts a
// stalled handshake promptly and leaves the client able to establish a valid
// session afterward.
func TestInteropCancelDuringHandshake(t *testing.T) {
	echo := startEchoServer(t)
	srv := startUpstreamServer(t, echo.Addr())
	dead := freeUDPAddr(t)

	cfg := client.DefaultConfig()
	cfg.Domain = srv.domain
	cfg.Resolvers = []dns.Resolver{{Address: dead, Timeout: 5 * time.Second}}
	cfg.MaxOutstanding = 4
	cfg.QueryTimeout = 5 * time.Second
	c, err := client.New(cfg, protocol.NewUpstreamAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	_, err = c.ConnectSession(ctx, srv.pubHex)
	cancel()
	if err == nil {
		t.Fatal("expected handshake to be cancelled")
	}
	if !errors.Is(err, context.Canceled) && !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("expected cancellation error, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancel took too long: %v", elapsed)
	}

	cfg2 := client.DefaultConfig()
	cfg2.Domain = srv.domain
	cfg2.Resolvers = []dns.Resolver{{Address: srv.udpAddr, Timeout: 2 * time.Second}}
	cfg2.MaxOutstanding = 4
	c2, err := client.New(cfg2, protocol.NewUpstreamAdapter())
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()
	sess, err := c2.ConnectSession(ctx2, srv.pubHex)
	if err != nil {
		t.Fatalf("connect after cancellation: %v", err)
	}
	defer sess.Close()
	if err := echoOverSessionStream(sess, "after-cancel"); err != nil {
		t.Fatal(err)
	}
}
