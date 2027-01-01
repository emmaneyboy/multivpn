package client

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	dnsx "example.com/dnstt-go/internal/dns"
	"example.com/dnstt-go/internal/protocol"
)

type Client struct {
	cfg     Config
	adapter protocol.Adapter
	pool    *dnsx.Pool

	mu     sync.Mutex
	closed bool
}

func New(cfg Config, adapter protocol.Adapter) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if adapter == nil {
		return nil, errors.New("protocol adapter is required")
	}
	// nil exchange selects the managed DNS transports (UDP with TCP
	// fallback, TCP, DoT, DoH) based on each resolver's address/transport.
	pool := dnsx.NewPool(cfg.Resolvers, nil)
	return &Client{cfg: cfg, adapter: adapter, pool: pool}, nil
}

func (c *Client) protocolConfig(publicKey string) protocol.Config {
	return protocol.Config{
		Domain:           c.cfg.Domain,
		PublicKey:        publicKey,
		MaxOutstanding:   c.cfg.MaxOutstanding,
		QueryTimeout:     c.cfg.QueryTimeout,
		QueryInterval:    c.cfg.QueryInterval,
		AdaptivePacing:   c.cfg.AdaptivePacing,
		MaxQueryInterval: c.cfg.MaxQueryInterval,
		Logger:           c.cfg.Logger,
	}
}

// Connect asks the upstream adapter to establish a protocol-compatible
// session. The adapter owns all dnstt-specific behavior.
func (c *Client) Connect(ctx context.Context, publicKey string) (net.Conn, error) {
	if err := c.checkOpen(); err != nil {
		return nil, err
	}
	if sa, ok := c.adapter.(protocol.SessionAdapter); ok {
		sess, err := sa.DialSession(ctx, c.pool, c.protocolConfig(publicKey))
		if err != nil {
			return nil, err
		}
		stream, err := sess.OpenStreamContext(ctx)
		if err != nil {
			_ = sess.Close()
			return nil, err
		}
		return &clientConn{sess: sess, stream: stream}, nil
	}
	return c.adapter.Dial(ctx, c.pool, c.protocolConfig(publicKey))
}

// ConnectSession establishes a reusable dnstt session that can open multiple
// multiplexed streams. When the configured adapter only supports the legacy
// single-connection Adapter interface, the returned session wraps one
// connection.
func (c *Client) ConnectSession(ctx context.Context, publicKey string) (protocol.Session, error) {
	if err := c.checkOpen(); err != nil {
		return nil, err
	}
	cfg := c.protocolConfig(publicKey)
	if sa, ok := c.adapter.(protocol.SessionAdapter); ok {
		return sa.DialSession(ctx, c.pool, cfg)
	}
	conn, err := c.adapter.Dial(ctx, c.pool, cfg)
	if err != nil {
		return nil, err
	}
	return &legacySession{conn: conn}, nil
}

// ConnectWithTimeout is ConnectSession with a dial timeout if ctx has none.
func (c *Client) ConnectWithTimeout(ctx context.Context, publicKey string, timeout time.Duration) (protocol.Session, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	return c.ConnectSession(ctx, publicKey)
}

func (c *Client) checkOpen() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("client is closed")
	}
	return nil
}

// ExchangeDNS resolves an opaque DNS wire query through the configured
// resolver pool. The Android VPN data plane uses it for user DNS queries
// intercepted from the TUN interface; the same resolvers also carry the dnstt
// tunnel itself and health/cooldown tracking is shared.
func (c *Client) ExchangeDNS(ctx context.Context, query []byte) ([]byte, error) {
	if err := c.checkOpen(); err != nil {
		return nil, err
	}
	return c.pool.Exchange(ctx, query)
}

// ResolverHealth returns a snapshot of resolver latency, success rate,
// timeouts, consecutive failures, and cooldowns.
func (c *Client) ResolverHealth() map[string]dnsx.Health {
	return c.pool.Snapshot()
}

// AddResolver adds a resolver to the live pool after validation.
func (c *Client) AddResolver(r dnsx.Resolver) error {
	if _, _, err := dnsx.NormalizeResolver(r); err != nil {
		return err
	}
	return c.pool.AddResolver(r)
}

// RemoveResolver removes a resolver by address from the live pool.
func (c *Client) RemoveResolver(address string) bool {
	return c.pool.RemoveResolver(address)
}

// ResetResolverHealth clears resolver cooldowns and health counters.
func (c *Client) ResetResolverHealth() {
	c.pool.ResetHealth()
}

// Close closes all sessions through the adapter and releases DNS transport
// resources. It is safe to call more than once.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()
	err := c.adapter.Close()
	_ = c.pool.Close()
	return err
}

type clientConn struct {
	sess      protocol.Session
	stream    net.Conn
	closeOnce sync.Once
}

func (c *clientConn) Read(p []byte) (int, error)  { return c.stream.Read(p) }
func (c *clientConn) Write(p []byte) (int, error) { return c.stream.Write(p) }
func (c *clientConn) Close() error {
	var first error
	c.closeOnce.Do(func() {
		first = c.stream.Close()
		if err := c.sess.Close(); err != nil && first == nil {
			first = err
		}
	})
	return first
}
func (c *clientConn) LocalAddr() net.Addr                { return c.stream.LocalAddr() }
func (c *clientConn) RemoteAddr() net.Addr               { return c.stream.RemoteAddr() }
func (c *clientConn) SetDeadline(t time.Time) error      { return c.stream.SetDeadline(t) }
func (c *clientConn) SetReadDeadline(t time.Time) error  { return c.stream.SetReadDeadline(t) }
func (c *clientConn) SetWriteDeadline(t time.Time) error { return c.stream.SetWriteDeadline(t) }

type legacySession struct {
	mu     sync.Mutex
	conn   net.Conn
	used   bool
	closed bool
}

func (s *legacySession) OpenStream() (net.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.conn == nil {
		return nil, errors.New("session is closed")
	}
	if s.used {
		return nil, errors.New("adapter does not support multiple streams")
	}
	s.used = true
	return s.conn, nil
}
func (s *legacySession) OpenStreamContext(ctx context.Context) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.OpenStream()
}
func (s *legacySession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}
func (s *legacySession) Stats() protocol.Stats { return protocol.Stats{} }

var _ net.Conn = (*clientConn)(nil)
var _ protocol.Session = (*legacySession)(nil)
