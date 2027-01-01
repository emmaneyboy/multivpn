package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"example.com/dnstt-go/internal/auth"
	"example.com/dnstt-go/internal/protocol"
)

func TestParseResolvers(t *testing.T) {
	got := ParseResolvers(" 8.8.8.8 , 1.1.1.1\nhttps://dns.example/dns-query;tls://dns.example\r\n")
	want := []string{"8.8.8.8", "1.1.1.1", "https://dns.example/dns-query", "tls://dns.example"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if got := ParseResolvers(" , ; \n"); len(got) != 0 {
		t.Fatalf("empty input yielded %v", got)
	}
}

func TestHandleValidation(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("empty options should fail")
	}
	h, err := NewHandle()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Configure("", "", "", 0, 0, false, 0); err == nil {
		t.Fatal("empty configure should fail")
	}
	if err := h.Configure("t.example", "nothex", "8.8.8.8", 4, 0, false, 0); err == nil {
		t.Fatal("invalid key should fail")
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "", 4, 0, false, 0); err == nil {
		t.Fatal("missing resolver should fail")
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 4, -1, false, 0); err == nil {
		t.Fatal("negative interval should fail")
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 4, 0, false, 0); err != nil {
		t.Fatalf("valid configure: %v", err)
	}
	if err := h.Start(); err == nil {
		t.Fatal("Start with zero public key should fail")
	}
	if _, err := h.StartLocalListener(""); err == nil {
		t.Fatal("listener should require connected tunnel")
	}
	if err := h.AddResolver("ftp://invalid"); err == nil {
		t.Fatal("invalid resolver should be rejected")
	}
	if err := h.AddResolver("https://dns.example/dns-query"); err != nil {
		t.Fatalf("valid add resolver: %v", err)
	}
	if !h.RemoveResolver("https://dns.example/dns-query") {
		t.Fatal("remove resolver should succeed")
	}
	if id, err := h.OpenStream(); err == nil || id != 0 {
		t.Fatalf("OpenStream without session = %d, %v", id, err)
	}
	if _, err := h.WriteStream(1, []byte("x")); err == nil {
		t.Fatal("WriteStream unknown id should fail")
	}
	if _, err := h.ReadStream(1, 10); err == nil {
		t.Fatal("ReadStream unknown id should fail")
	}
	if err := h.CloseStream(1); err != nil {
		t.Fatalf("CloseStream unknown id: %v", err)
	}
	_ = h.StatsJSON()
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 4, 0, false, 0); err == nil {
		t.Fatal("configure after Close should fail")
	}
	if err := h.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}

func TestHandleStateAndLogs(t *testing.T) {
	h, err := NewHandle()
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]interface{}
	if err := json.Unmarshal([]byte(h.State()), &state); err != nil {
		t.Fatal(err)
	}
	if state["state"] != "stopped" || state["configured"] != false {
		t.Fatalf("state=%s", h.State())
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 0, 0, false, 0); err != nil {
		t.Fatal(err)
	}
	h.log("info", "hello %s", "world")
	if !strings.Contains(h.Logs(), "hello world") {
		t.Fatalf("logs=%q", h.Logs())
	}
	var entries []map[string]string
	if err := json.Unmarshal([]byte(h.LogsJSON()), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0]["level"] != "info" || entries[0]["message"] != "hello world" {
		t.Fatalf("entries=%v", entries)
	}
	h.ClearLogs()
	if h.Logs() != "" {
		t.Fatalf("logs not cleared: %q", h.Logs())
	}
	if h.LogsJSON() != "[]" {
		t.Fatalf("empty logs json=%s", h.LogsJSON())
	}
	// Log ring stays bounded and drops oldest entries.
	for i := 0; i < 400; i++ {
		h.log("info", "entry %d", i)
	}
	lines := strings.Split(h.Logs(), "\n")
	if len(lines) > 256 {
		t.Fatalf("log ring exceeded bound: %d lines", len(lines))
	}
	if !strings.Contains(lines[len(lines)-1], "entry 399") {
		t.Fatalf("last line=%q", lines[len(lines)-1])
	}
	_ = h.Close()
}

func TestHandleStatsJSONEmpty(t *testing.T) {
	h, _ := NewHandle()
	defer h.Close()
	var v map[string]interface{}
	if err := json.Unmarshal([]byte(h.StatsJSON()), &v); err != nil {
		t.Fatalf("StatsJSON invalid: %v", err)
	}
	if v["state"] != "stopped" {
		t.Fatalf("stats=%s", h.StatsJSON())
	}
	if h.ResolverHealthJSON() != `{"resolvers":null}` {
		t.Fatalf("health json=%s", h.ResolverHealthJSON())
	}
	if h.LogsJSON() != "[]" {
		t.Fatalf("logs json=%s", h.LogsJSON())
	}
	if h.ActiveLocalConns() != 0 {
		t.Fatal("expected zero local conns")
	}
}

type pipeSession struct {
	serverConn net.Conn
	clientConn net.Conn
}

func (p *pipeSession) OpenStream() (net.Conn, error)                       { return p.clientConn, nil }
func (p *pipeSession) OpenStreamContext(context.Context) (net.Conn, error) { return p.clientConn, nil }
func (p *pipeSession) Close() error                                        { return p.clientConn.Close() }
func (p *pipeSession) Stats() protocol.Stats                               { return protocol.Stats{} }

func TestHandleSetAuthAndLocalListenerAuth(t *testing.T) {
	h, err := NewHandle()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()

	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 4, 0, false, 0); err != nil {
		t.Fatal(err)
	}
	if err := h.SetAuth("password", "alice", "", "", ""); err == nil {
		t.Fatal("expected error for password auth without password")
	}
	if err := h.SetAuth("password", "alice", "top-secret-pw", "", ""); err != nil {
		t.Fatalf("valid SetAuth failed: %v", err)
	}
	if strings.Contains(h.Logs(), "top-secret-pw") {
		t.Fatalf("logs leaked password: %q", h.Logs())
	}

	c, s := net.Pipe()
	defer s.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := newLocalListener(ln, &pipeSession{serverConn: s, clientConn: c}, auth.Config{
		Method:   auth.MethodPassword,
		Username: "alice",
		Password: "top-secret-pw",
	}, nil)
	go l.serve()
	defer l.Close()

	serverDone := make(chan error, 1)
	go func() {
		req, err := auth.VerifyStream(context.Background(), s, func(r auth.Request) error {
			if r.Method == auth.MethodPassword && auth.ConstantTimeEqual(r.Username, "alice") && auth.ConstantTimeEqual(r.Credential, "top-secret-pw") {
				return nil
			}
			return errors.New("denied")
		})
		if err != nil {
			serverDone <- err
			return
		}
		if req.Username != "alice" {
			serverDone <- errors.New("unexpected user")
			return
		}
		buf := make([]byte, 5)
		if _, err := io.ReadFull(s, buf); err != nil {
			serverDone <- err
			return
		}
		_, err = s.Write(buf)
		serverDone <- err
	}()

	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 5)
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read echo failed: %v", err)
	}
	if string(reply) != "hello" {
		t.Fatalf("got %q, want %q", reply, "hello")
	}
	if err := <-serverDone; err != nil {
		t.Fatalf("server error: %v", err)
	}
}
