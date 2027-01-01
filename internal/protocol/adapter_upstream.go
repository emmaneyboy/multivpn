package protocol

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"www.bamsoftware.com/git/dnstt.git/dns"
	"www.bamsoftware.com/git/dnstt.git/noise"

	"example.com/dnstt-go/internal/upstreamclient"
)

// UpstreamAdapter wraps the pinned upstream dnstt client implementation. It
// owns only adapter lifecycle state; all protocol behavior comes from the
// upstream-derived packages.
type UpstreamAdapter struct {
	mu       sync.Mutex
	closed   bool
	sessions map[*upstreamSession]struct{}
}

// NewUpstreamAdapter creates an adapter backed by the pinned upstream client.
func NewUpstreamAdapter() *UpstreamAdapter {
	return &UpstreamAdapter{sessions: make(map[*upstreamSession]struct{})}
}

// DialSession establishes an upstream-compatible session over exchange. The
// exchange only ever sees opaque DNS wire queries and responses; all dnstt
// encoding, padding, handshake, KCP, Noise, and smux behavior is upstream code.
func (a *UpstreamAdapter) DialSession(ctx context.Context, exchange DNSExchanger, cfg Config) (Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if exchange == nil {
		return nil, errors.New("DNS exchanger is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg = cfg.withDefaults()

	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil, ErrAdapterClosed
	}
	a.mu.Unlock()

	pubkey, err := noise.DecodeKey(cfg.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("invalid server public key: %w", err)
	}
	domain, err := dns.ParseName(cfg.Domain)
	if err != nil {
		return nil, fmt.Errorf("invalid tunnel domain: %w", err)
	}

	pc := newPacketConn(exchange, cfg)
	sess, err := upstreamclient.DialSession(ctx, upstreamclient.SessionConfig{
		Pubkey:     pubkey,
		Domain:     domain,
		Transport:  pc,
		RemoteAddr: pc.LocalAddr(),
		Logf:       cfg.Logger,
	})
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	us := &upstreamSession{sess: sess, pc: pc, adapter: a}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		_ = us.Close()
		return nil, ErrAdapterClosed
	}
	a.sessions[us] = struct{}{}
	a.mu.Unlock()
	return us, nil
}

// Dial implements the original Adapter contract. It establishes a session and
// opens its first smux stream, returning that stream as a net.Conn. Closing the
// returned connection closes both the stream and the underlying session. Use
// DialSession to multiplex multiple streams over one session.
func (a *UpstreamAdapter) Dial(ctx context.Context, exchange DNSExchanger, cfg Config) (net.Conn, error) {
	sess, err := a.DialSession(ctx, exchange, cfg)
	if err != nil {
		return nil, err
	}
	stream, err := sess.OpenStream()
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	return &sessionConn{sess: sess, stream: stream}, nil
}

// Close closes all active sessions and prevents new dials.
func (a *UpstreamAdapter) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	sessions := make([]*upstreamSession, 0, len(a.sessions))
	for s := range a.sessions {
		sessions = append(sessions, s)
	}
	a.sessions = nil
	a.mu.Unlock()
	for _, s := range sessions {
		_ = s.Close()
	}
	return nil
}

func (a *UpstreamAdapter) unregister(s *upstreamSession) {
	a.mu.Lock()
	delete(a.sessions, s)
	a.mu.Unlock()
}

type upstreamSession struct {
	sess      *upstreamclient.Session
	pc        *packetConn
	adapter   *UpstreamAdapter
	closeOnce sync.Once
}

func (s *upstreamSession) OpenStream() (net.Conn, error) {
	if s == nil || s.sess == nil {
		return nil, errors.New("session is closed")
	}
	return s.sess.OpenStream()
}

func (s *upstreamSession) OpenStreamContext(ctx context.Context) (net.Conn, error) {
	if s == nil || s.sess == nil {
		return nil, errors.New("session is closed")
	}
	return s.sess.OpenStreamContext(ctx)
}

func (s *upstreamSession) Close() error {
	if s == nil {
		return nil
	}
	var firstErr error
	s.closeOnce.Do(func() {
		if s.sess != nil {
			if err := s.sess.Close(); err != nil {
				firstErr = err
			}
		}
		if s.pc != nil {
			_ = s.pc.Close()
		}
		if s.adapter != nil {
			s.adapter.unregister(s)
		}
	})
	return firstErr
}

func (s *upstreamSession) Stats() Stats {
	if s == nil || s.pc == nil {
		return Stats{}
	}
	return s.pc.stats()
}

// sessionConn adapts a multiplexed stream plus its owning session to the
// legacy net.Conn view of Adapter.Dial.
type sessionConn struct {
	sess      Session
	stream    net.Conn
	closeOnce sync.Once
}

func (c *sessionConn) Read(p []byte) (int, error)  { return c.stream.Read(p) }
func (c *sessionConn) Write(p []byte) (int, error) { return c.stream.Write(p) }
func (c *sessionConn) Close() error {
	var firstErr error
	c.closeOnce.Do(func() {
		if err := c.stream.Close(); err != nil {
			firstErr = err
		}
		if c.sess != nil {
			if err := c.sess.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	})
	return firstErr
}
func (c *sessionConn) LocalAddr() net.Addr                { return c.stream.LocalAddr() }
func (c *sessionConn) RemoteAddr() net.Addr               { return c.stream.RemoteAddr() }
func (c *sessionConn) SetDeadline(t time.Time) error      { return c.stream.SetDeadline(t) }
func (c *sessionConn) SetReadDeadline(t time.Time) error  { return c.stream.SetReadDeadline(t) }
func (c *sessionConn) SetWriteDeadline(t time.Time) error { return c.stream.SetWriteDeadline(t) }

var (
	_ SessionAdapter = (*UpstreamAdapter)(nil)
	_ net.Conn       = (*sessionConn)(nil)
)
