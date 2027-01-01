// This file is derived from the upstream dnstt client run() and main()
// functions (www.bamsoftware.com/git/dnstt.git, commit
// 0c5c52a57d899c05428c116898941761a2ed83c2, dnstt-client/main.go), CC0 1.0.
// The session setup sequence is preserved verbatim, including the KCP options,
// MTU derivation, Noise handshake, and smux configuration. The only change is
// that the local TCP listener loop is removed so callers (the Go embedding API
// and Android bridge) can open smux streams directly, and that dialing accepts
// a context for deterministic cancellation.

package upstreamclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/xtaci/kcp-go/v5"
	"github.com/xtaci/smux"
	"www.bamsoftware.com/git/dnstt.git/dns"
	"www.bamsoftware.com/git/dnstt.git/noise"
	"www.bamsoftware.com/git/dnstt.git/turbotunnel"
)

// smux streams will be closed after this much time without receiving data.
const idleTimeout = 2 * time.Minute

// dnsNameCapacity returns the number of bytes remaining for encoded data after
// including domain in a DNS name.
func dnsNameCapacity(domain dns.Name) int {
	// Names must be 255 octets or shorter in total length.
	// https://tools.ietf.org/html/rfc1035#section-2.3.4
	capacity := 255
	// Subtract the length of the null terminator.
	capacity -= 1
	for _, label := range domain {
		// Subtract the length of the label and the length octet.
		capacity -= len(label) + 1
	}
	// Each label may be up to 63 bytes long and requires 64 bytes to
	// encode.
	capacity = capacity * 63 / 64
	// Base32 expands every 5 bytes to 8.
	capacity = capacity * 5 / 8
	return capacity
}

// EffectiveMTU returns the KCP payload MTU derived from the tunnel domain by
// the upstream client formula.
func EffectiveMTU(domain dns.Name) int {
	return dnsNameCapacity(domain) - 8 - 1 - numPadding - 1
}

// SessionConfig holds parameters for DialSession.
type SessionConfig struct {
	// Pubkey is the server's Noise public key (32 bytes).
	Pubkey []byte
	// Domain is the tunnel DNS zone.
	Domain dns.Name
	// Transport exchanges opaque DNS wire messages. It must be safe for
	// concurrent use.
	Transport net.PacketConn
	// RemoteAddr is the net.Addr passed to Transport.WriteTo and expected
	// from Transport.ReadFrom. For DNS transports it is typically a dummy
	// address.
	RemoteAddr net.Addr
	// Logf is optional diagnostic logging. It must never be used for
	// payloads, keys, or credentials.
	Logf func(format string, args ...interface{})
}

// Session is a live dnstt session: a Noise-protected KCP connection carrying a
// smux stream multiplexer. Each smux stream corresponds to a TCP connection
// opened by the unmodified dnstt server to its configured upstream address.
type Session struct {
	smux      *smux.Session
	kcp       *kcp.UDPSession
	dnsConn   *DNSPacketConn
	transport net.PacketConn
	closeOnce sync.Once
}

// DialSession establishes a dnstt session with the unmodified upstream server.
// It performs the exact upstream Noise_NK_25519_ChaChaPoly_BLAKE2s handshake
// over a KCP connection whose packets are carried by the upstream
// DNSPacketConn DNS encoding.
func DialSession(ctx context.Context, cfg SessionConfig) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(cfg.Pubkey) != noise.KeyLen {
		return nil, fmt.Errorf("public key must be %d bytes", noise.KeyLen)
	}
	if len(cfg.Domain) == 0 {
		return nil, errors.New("tunnel domain is required")
	}
	if cfg.Transport == nil {
		return nil, errors.New("DNS transport is required")
	}
	if cfg.RemoteAddr == nil {
		return nil, errors.New("remote address is required")
	}
	logf := cfg.Logf
	if logf == nil {
		logf = func(string, ...interface{}) {}
	}

	mtu := EffectiveMTU(cfg.Domain) // clientid + padding length prefix + padding + data length prefix
	if mtu < 80 {
		return nil, fmt.Errorf("domain %s leaves only %d bytes for payload", cfg.Domain, mtu)
	}

	dnsConn := NewDNSPacketConn(cfg.Transport, cfg.RemoteAddr, cfg.Domain)
	dnsConn.SetLogger(logf)

	cleanup := func() {
		_ = dnsConn.Close()
	}

	// Open a KCP conn on the PacketConn.
	conn, err := kcp.NewConn2(cfg.RemoteAddr, nil, 0, 0, dnsConn)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("opening KCP conn: %v", err)
	}
	cleanupKCP := func() {
		_ = conn.Close()
		cleanup()
	}
	// Permit coalescing the payloads of consecutive sends.
	conn.SetStreamMode(true)
	// Disable the dynamic congestion window (limit only by the maximum of
	// local and remote static windows).
	conn.SetNoDelay(
		0, // default nodelay
		0, // default interval
		0, // default resend
		1, // nc=1 => congestion window off
	)
	conn.SetWindowSize(turbotunnel.QueueSize/2, turbotunnel.QueueSize/2)
	if rc := conn.SetMtu(mtu); !rc {
		cleanupKCP()
		return nil, errors.New("KCP rejected calculated MTU")
	}

	// Cancel a blocked handshake deterministically when the context ends.
	handshakeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-handshakeDone:
		}
	}()

	// Put a Noise channel on top of the KCP conn.
	rw, err := noise.NewClient(conn, cfg.Pubkey)
	if err != nil {
		close(handshakeDone)
		cleanupKCP()
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("noise handshake: %w", ctxErr)
		}
		return nil, err
	}

	// Start a smux session on the Noise channel.
	smuxConfig := smux.DefaultConfig()
	smuxConfig.Version = 2
	smuxConfig.KeepAliveTimeout = idleTimeout
	smuxConfig.MaxStreamBuffer = 1 * 1024 * 1024 // default is 65536
	sess, err := smux.Client(rw, smuxConfig)
	if err != nil {
		close(handshakeDone)
		cleanupKCP()
		return nil, fmt.Errorf("opening smux session: %v", err)
	}
	close(handshakeDone)

	if err := ctx.Err(); err != nil {
		_ = sess.Close()
		cleanupKCP()
		return nil, err
	}

	return &Session{
		smux:      sess,
		kcp:       conn,
		dnsConn:   dnsConn,
		transport: cfg.Transport,
	}, nil
}

// OpenStream opens a new multiplexed stream. The unmodified server connects
// each stream to its configured upstream TCP address.
func (s *Session) OpenStream() (net.Conn, error) {
	if s == nil || s.smux == nil {
		return nil, errors.New("session is not initialized")
	}
	return s.smux.OpenStream()
}

// OpenStreamContext is OpenStream with context cancellation for the caller.
// smux's OpenStream does not block on the network, but this method still
// observes an already-cancelled context.
func (s *Session) OpenStreamContext(ctx context.Context) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.OpenStream()
}

// NumStreams returns the number of active streams in the session.
func (s *Session) NumStreams() int {
	if s == nil || s.smux == nil {
		return 0
	}
	return s.smux.NumStreams()
}

// IsClosed reports whether the underlying smux session is closed.
func (s *Session) IsClosed() bool {
	if s == nil || s.smux == nil {
		return true
	}
	return s.smux.IsClosed()
}

// LocalAddr returns the session's local address (the random dnstt ClientID).
func (s *Session) LocalAddr() net.Addr {
	if s == nil || s.dnsConn == nil {
		return nil
	}
	return s.dnsConn.LocalAddr()
}

// Close tears down the smux session, KCP connection, and DNS transport. It is
// safe to call multiple times.
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	var firstErr error
	s.closeOnce.Do(func() {
		if s.smux != nil {
			if err := s.smux.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		if s.kcp != nil {
			_ = s.kcp.Close()
		}
		if s.dnsConn != nil {
			_ = s.dnsConn.Close()
		} else if s.transport != nil {
			_ = s.transport.Close()
		}
	})
	return firstErr
}

// Compile-time check that the upstream-derived DNSPacketConn still satisfies
// the net.PacketConn contract used by KCP.
var _ net.PacketConn = (*DNSPacketConn)(nil)
