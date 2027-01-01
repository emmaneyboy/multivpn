package dns

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func makeQuery(id uint16, payload string) []byte {
	q := make([]byte, 12+len(payload))
	binary.BigEndian.PutUint16(q[0:2], id)
	q[2] = 0x01 // RD
	copy(q[12:], payload)
	return q
}

func makeResponse(q []byte, tc bool) []byte {
	r := append([]byte(nil), q...)
	if len(r) >= 4 {
		r[2] = 0x81 // QR=1, RD=1
		if tc {
			r[2] |= 0x02
		}
	}
	return r
}

func startFakeUDPServer(t *testing.T, handle func(query []byte, addr *net.UDPAddr, pc *net.UDPConn)) string {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pc.Close() })
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := pc.ReadFromUDP(buf)
			if err != nil {
				return
			}
			q := append([]byte(nil), buf[:n]...)
			handle(q, addr, pc)
		}
	}()
	return pc.LocalAddr().String()
}

func TestManagedUDPConcurrentDemux(t *testing.T) {
	addr := startFakeUDPServer(t, func(q []byte, addr *net.UDPAddr, pc *net.UDPConn) {
		if len(q) < 12 {
			return
		}
		resp := makeResponse(q, false)
		resp = append(resp, []byte("echo:")...)
		resp = append(resp, q[2:]...)
		_, _ = pc.WriteToUDP(resp, addr)
	})
	p := NewPool([]Resolver{{Address: addr, Timeout: 2 * time.Second}}, nil)
	defer p.Close()

	const n = 40
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			q := makeQuery(uint16(1000+i), fmt.Sprintf("payload-%d", i))
			resp, err := p.Exchange(context.Background(), q)
			if err != nil {
				errCh <- fmt.Errorf("query %d: %w", i, err)
				return
			}
			if binary.BigEndian.Uint16(resp[:2]) != uint16(1000+i) {
				errCh <- fmt.Errorf("query %d: mismatched id", i)
				return
			}
			if !strings.Contains(string(resp), fmt.Sprintf("payload-%d", i)) {
				errCh <- fmt.Errorf("query %d: mismatched payload", i)
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
	h := p.Snapshot()[addr]
	if h.Successes != n || h.Failures != 0 {
		t.Fatalf("health=%+v", h)
	}
}

func TestUDPTruncationFallsBackToTCP(t *testing.T) {
	// Bind TCP first, then UDP on the same numeric port.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	addr := ln.Addr().String()
	udpAddr, _ := net.ResolveUDPAddr("udp4", addr)
	pc, err := net.ListenUDP("udp4", udpAddr)
	if err != nil {
		t.Skipf("cannot bind same port UDP/TCP: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })

	go func() {
		buf := make([]byte, 65535)
		for {
			n, a, err := pc.ReadFromUDP(buf)
			if err != nil {
				return
			}
			q := append([]byte(nil), buf[:n]...)
			_, _ = pc.WriteToUDP(makeResponse(q, true), a)
		}
	}()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var hdr [2]byte
				if _, err := io.ReadFull(c, hdr[:]); err != nil {
					return
				}
				q := make([]byte, binary.BigEndian.Uint16(hdr[:]))
				if _, err := io.ReadFull(c, q); err != nil {
					return
				}
				resp := append(makeResponse(q, false), []byte("full-tcp")...)
				binary.BigEndian.PutUint16(hdr[:], uint16(len(resp)))
				_, _ = c.Write(append(hdr[:], resp...))
			}(c)
		}
	}()

	p := NewPool([]Resolver{{Address: addr, Timeout: time.Second}}, nil)
	defer p.Close()
	resp, err := p.Exchange(context.Background(), makeQuery(42, "q"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(resp), "full-tcp") {
		t.Fatalf("expected TCP fallback response, got %q", resp)
	}
	if isTruncated(resp) {
		t.Fatal("fallback response should not be truncated")
	}
}

func TestUDPTruncationFallbackFailureReturnsError(t *testing.T) {
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, a, err := pc.ReadFromUDP(buf)
			if err != nil {
				return
			}
			q := append([]byte(nil), buf[:n]...)
			_, _ = pc.WriteToUDP(makeResponse(q, true), a)
		}
	}()
	p := NewPool([]Resolver{{Address: pc.LocalAddr().String(), Timeout: 500 * time.Millisecond}}, nil)
	defer p.Close()
	_, err = p.Exchange(context.Background(), makeQuery(7, "q"))
	if err == nil || !strings.Contains(err.Error(), "TCP fallback") {
		t.Fatalf("expected TCP fallback error, got %v", err)
	}
}

func TestManagedUDPMalformedAndTimeout(t *testing.T) {
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		for {
			buf := make([]byte, 2048)
			_, a, err := pc.ReadFromUDP(buf)
			if err != nil {
				return
			}
			// Reply with a too-short datagram (no usable DNS ID/header).
			_, _ = pc.WriteToUDP([]byte{1}, a)
		}
	}()
	// Querying a socket that answers only garbage should time out, not
	// panic or busy loop.
	p := NewPool([]Resolver{{Address: pc.LocalAddr().String(), Timeout: 60 * time.Millisecond}}, nil)
	defer p.Close()
	_, err = p.Exchange(context.Background(), makeQuery(9, "q"))
	if err == nil {
		t.Fatal("expected timeout error")
	}
	h := p.Snapshot()[pc.LocalAddr().String()]
	if h.Timeouts != 1 {
		t.Fatalf("expected one timeout, health=%+v", h)
	}
}

func TestDoHTransport(t *testing.T) {
	var sawMethod, sawAccept, sawCT, sawUA atomic.Value
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawMethod.Store(r.Method)
		sawAccept.Store(r.Header.Get("Accept"))
		sawCT.Store(r.Header.Get("Content-Type"))
		sawUA.Store(r.Header.Get("User-Agent"))
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/ok":
			w.Header().Set("Content-Type", "application/dns-message")
			_, _ = w.Write(makeResponse(body, false))
		case "/badct":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("nope"))
		case "/500":
			http.Error(w, "fail", http.StatusInternalServerError)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	tlsCfg := srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	p := NewPoolWithOptions([]Resolver{{Address: srv.URL + "/ok", Timeout: 2 * time.Second}}, nil, PoolOptions{TLSConfig: tlsCfg})
	defer p.Close()
	q := makeQuery(123, "doh")
	resp, err := p.Exchange(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp) != string(makeResponse(q, false)) {
		t.Fatalf("resp=%q want %q", resp, makeResponse(q, false))
	}
	if sawMethod.Load() != http.MethodPost || sawAccept.Load() != "application/dns-message" ||
		sawCT.Load() != "application/dns-message" {
		t.Fatalf("headers method=%v accept=%v ct=%v", sawMethod.Load(), sawAccept.Load(), sawCT.Load())
	}
	if ua, _ := sawUA.Load().(string); ua != "" {
		t.Fatalf("User-Agent=%q want empty", ua)
	}
	for _, path := range []string{"/badct", "/500"} {
		p2 := NewPoolWithOptions([]Resolver{{Address: srv.URL + path, Timeout: time.Second}}, nil, PoolOptions{TLSConfig: tlsCfg})
		_, err := p2.Exchange(context.Background(), q)
		_ = p2.Close()
		if err == nil {
			t.Fatalf("path %s should fail", path)
		}
	}
}

func makeTLSCert(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func TestDoTPersistentConnection(t *testing.T) {
	cert := makeTLSCert(t)
	ln, err := tls.Listen("tcp4", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var accepts atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			go func(c net.Conn) {
				defer c.Close()
				for {
					var hdr [2]byte
					if _, err := io.ReadFull(c, hdr[:]); err != nil {
						return
					}
					q := make([]byte, binary.BigEndian.Uint16(hdr[:]))
					if _, err := io.ReadFull(c, q); err != nil {
						return
					}
					resp := makeResponse(q, false)
					binary.BigEndian.PutUint16(hdr[:], uint16(len(resp)))
					if _, err := c.Write(append(hdr[:], resp...)); err != nil {
						return
					}
				}
			}(c)
		}
	}()

	roots := x509.NewCertPool()
	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots.AddCert(parsed)
	p := NewPoolWithOptions([]Resolver{{Address: "tls://" + ln.Addr().String(), Timeout: 2 * time.Second}}, nil,
		PoolOptions{TLSConfig: &tls.Config{RootCAs: roots}})
	defer p.Close()
	for i := 0; i < 3; i++ {
		q := makeQuery(uint16(300+i), "dot")
		resp, err := p.Exchange(context.Background(), q)
		if err != nil {
			t.Fatalf("exchange %d: %v", i, err)
		}
		if string(resp) != string(makeResponse(q, false)) {
			t.Fatalf("exchange %d mismatch", i)
		}
	}
	if got := accepts.Load(); got != 1 {
		t.Fatalf("expected a reused TLS connection, accepts=%d", got)
	}
}

func TestNormalizeResolver(t *testing.T) {
	tests := []struct {
		in        Resolver
		wantKind  string
		wantEnd   string
		wantError bool
	}{
		{Resolver{Address: "8.8.8.8"}, TransportUDP, "8.8.8.8:53", false},
		{Resolver{Address: "8.8.8.8:5353"}, TransportUDP, "8.8.8.8:5353", false},
		{Resolver{Address: "[2001:4860:4860::8888]"}, TransportUDP, "[2001:4860:4860::8888]:53", false},
		{Resolver{Address: "[2001:4860:4860::8888]:53"}, TransportUDP, "[2001:4860:4860::8888]:53", false},
		{Resolver{Address: "udp://1.1.1.1:53"}, TransportUDP, "1.1.1.1:53", false},
		{Resolver{Address: "tcp://1.1.1.1"}, TransportTCP, "1.1.1.1:53", false},
		{Resolver{Address: "tls://dns.example"}, TransportTLS, "dns.example:853", false},
		{Resolver{Address: "dot://dns.example:8853"}, TransportTLS, "dns.example:8853", false},
		{Resolver{Address: "https://dns.example/dns-query"}, TransportHTTPS, "https://dns.example/dns-query", false},
		{Resolver{Address: "dns.example:53", Transport: "dot"}, TransportTLS, "dns.example:53", false},
		{Resolver{Address: ""}, "", "", true},
		{Resolver{Address: "ftp://x"}, "", "", true},
		{Resolver{Address: "https://"}, "", "", true},
		{Resolver{Address: "1.1.1.1:53", Transport: "udp"}, TransportUDP, "1.1.1.1:53", false},
		{Resolver{Address: "1.1.1.1:53", Transport: "tcp"}, TransportTCP, "1.1.1.1:53", false},
		{Resolver{Address: "1.1.1.1:53", Transport: "bogus"}, "", "", true},
	}
	for _, tc := range tests {
		kind, end, err := NormalizeResolver(tc.in)
		if tc.wantError {
			if err == nil {
				t.Errorf("NormalizeResolver(%+v) succeeded (%s, %s), want error", tc.in, kind, end)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeResolver(%+v): %v", tc.in, err)
			continue
		}
		if kind != tc.wantKind || end != tc.wantEnd {
			t.Errorf("NormalizeResolver(%+v) = (%s, %s), want (%s, %s)", tc.in, kind, end, tc.wantKind, tc.wantEnd)
		}
	}
}

func TestUDPExchangeStateless(t *testing.T) {
	addr := startFakeUDPServer(t, func(q []byte, a *net.UDPAddr, pc *net.UDPConn) {
		_, _ = pc.WriteToUDP(makeResponse(q, false), a)
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	resp, err := UDPExchange(ctx, addr, makeQuery(5, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytesEqual(resp, makeResponse(makeQuery(5, "x"), false)) {
		t.Fatalf("payload mismatch: %v", resp)
	}
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func tcpConnPair(t *testing.T, server func(net.Conn)) net.Conn {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		server(c)
	}()
	c, err := net.Dial("tcp4", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Close()
		<-done
	})
	return c
}

func TestStreamRoundTrip(t *testing.T) {
	c1 := tcpConnPair(t, func(c net.Conn) {
		var hdr [2]byte
		if _, err := io.ReadFull(c, hdr[:]); err != nil {
			return
		}
		q := make([]byte, binary.BigEndian.Uint16(hdr[:]))
		_, _ = io.ReadFull(c, q)
		resp := makeResponse(q, false)
		binary.BigEndian.PutUint16(hdr[:], uint16(len(resp)))
		_, _ = c.Write(append(hdr[:], resp...))
		// Keep the connection alive until the client closes so Windows does
		// not surface a reset on the client's completed write.
		var sink [1]byte
		_, _ = c.Read(sink[:])
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	resp, err := streamRoundTrip(ctx, c1, makeQuery(1, "pipe"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytesEqual(resp, makeResponse(makeQuery(1, "pipe"), false)) {
		t.Fatalf("mismatch")
	}

	// Truncated response must error.
	d1 := tcpConnPair(t, func(c net.Conn) {
		var hdr [2]byte
		_, _ = io.ReadFull(c, hdr[:])
		q := make([]byte, binary.BigEndian.Uint16(hdr[:]))
		_, _ = io.ReadFull(c, q)
		// Deliberately send a short, truncated response and close.
		_, _ = c.Write([]byte{0, 10, 1, 2})
	})
	if _, err := streamRoundTrip(context.Background(), d1, makeQuery(2, "x")); err == nil {
		t.Fatal("expected truncated stream error")
	}
}
