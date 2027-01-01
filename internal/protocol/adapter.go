// Package protocol defines the compatibility boundary to the upstream dnstt
// implementation. The only production implementation wraps the pinned upstream
// client extracted from third_party/dnstt.
package protocol

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	upstreamdns "www.bamsoftware.com/git/dnstt.git/dns"
	"www.bamsoftware.com/git/dnstt.git/noise"

	"example.com/dnstt-go/internal/upstreamclient"
)

var (
	ErrNotImplemented = errors.New("dnstt protocol adapter is not implemented")
	ErrAdapterClosed  = errors.New("dnstt protocol adapter is closed")
)

// Config contains protocol settings. Keep protocol-specific values owned by
// the upstream implementation; do not duplicate or reinterpret its wire format.
type Config struct {
	Domain    string
	PublicKey string

	// MaxOutstanding bounds concurrent DNS exchanges. Zero uses the default
	// (16).
	MaxOutstanding int
	// QueryTimeout bounds one DNS exchange made by the adapter. Zero uses
	// the default (20s). Per-resolver timeouts may be shorter.
	QueryTimeout time.Duration
	// QueryInterval is an optional minimum spacing between DNS exchanges.
	// Zero disables fixed pacing. It never changes upstream polling or KCP
	// retransmission semantics; it only delays client-side sends.
	QueryInterval time.Duration
	// AdaptivePacing enables AIMD-style spacing between DNS exchanges. It
	// is disabled by default and is a client-side pacing aid only.
	AdaptivePacing bool
	// MaxQueryInterval caps AdaptivePacing. Zero selects a default.
	MaxQueryInterval time.Duration
	// Logger receives diagnostic messages. It must not log payloads, keys,
	// or credentials. Nil disables logging.
	Logger func(format string, args ...interface{})
}

// Validate checks protocol configuration without changing wire semantics.
func (c Config) Validate() error {
	if c.Domain == "" {
		return errors.New("tunnel domain is required")
	}
	domain, err := upstreamdns.ParseName(c.Domain)
	if err != nil {
		return fmt.Errorf("invalid tunnel domain: %w", err)
	}
	if len(domain) == 0 {
		return errors.New("tunnel domain is required")
	}
	if mtu := upstreamclient.EffectiveMTU(domain); mtu < 80 {
		return fmt.Errorf("tunnel domain %q leaves only %d bytes for payload (minimum 80)", c.Domain, mtu)
	}
	if c.PublicKey == "" {
		return errors.New("server public key is required")
	}
	if _, err := noise.DecodeKey(c.PublicKey); err != nil {
		return fmt.Errorf("invalid server public key: %w", err)
	}
	if c.MaxOutstanding < 0 {
		return errors.New("max outstanding must not be negative")
	}
	if c.MaxOutstanding > 1024 {
		return errors.New("max outstanding must not exceed 1024")
	}
	if c.QueryTimeout < 0 {
		return errors.New("query timeout must not be negative")
	}
	if c.QueryInterval < 0 {
		return errors.New("query interval must not be negative")
	}
	if c.MaxQueryInterval < 0 {
		return errors.New("max query interval must not be negative")
	}
	return nil
}

func (c Config) withDefaults() Config {
	if c.MaxOutstanding == 0 {
		c.MaxOutstanding = 16
	}
	if c.QueryTimeout == 0 {
		c.QueryTimeout = 20 * time.Second
	}
	return c
}

// Adapter is the only component allowed to know the dnstt wire protocol.
// Implementations must preserve the exact upstream handshake, encoding,
// cryptography, packet framing, and retransmission behavior.
type Adapter interface {
	// Dial establishes a tunnel session using the supplied DNS exchange and
	// returns a net.Conn backed by a smux stream on that session.
	Dial(ctx context.Context, exchange DNSExchanger, cfg Config) (net.Conn, error)
	// Close releases adapter-owned resources.
	Close() error
}

// DNSExchanger is the minimal DNS transport surface exposed to the adapter.
// The adapter/upstream implementation determines the query and response
// semantics; this interface must not rewrite DNS messages.
type DNSExchanger interface {
	Exchange(ctx context.Context, wireQuery []byte) ([]byte, error)
}

// Stats are observable transport counters for one session. They describe
// client-side DNS exchanges and never include payload contents.
type Stats struct {
	QueriesQueued     uint64
	QueriesAttempted  uint64
	ResponsesReceived uint64
	ExchangeErrors    uint64
	Timeouts          uint64
	QueueDropped      uint64
	ResponseDropped   uint64
	BytesQuery        uint64
	BytesResponse     uint64
	LastRTT           time.Duration
	AvgRTT            time.Duration
	PacerInterval     time.Duration
	MaxInFlight       int64
}

// Session is a protocol session that can open multiple streams. The dnstt
// server forwards each stream to its configured upstream TCP address.
type Session interface {
	OpenStream() (net.Conn, error)
	OpenStreamContext(ctx context.Context) (net.Conn, error)
	Close() error
	Stats() Stats
}

// SessionAdapter is implemented by adapters that support the session-oriented
// API used by the Android bridge.
type SessionAdapter interface {
	Adapter
	DialSession(ctx context.Context, exchange DNSExchanger, cfg Config) (Session, error)
}

// Unavailable is retained for callers that used the original scaffold type.
type Unavailable struct{}

func (Unavailable) Dial(context.Context, DNSExchanger, Config) (net.Conn, error) {
	return nil, ErrNotImplemented
}
func (Unavailable) Close() error { return nil }

// PacketConn is implemented by the adapter's DNS exchange transport for
// advanced callers that need the upstream net.PacketConn seam.
type PacketConn interface {
	net.PacketConn
}
