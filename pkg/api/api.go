// Package api is a small stable surface for embedding the client in an
// Android application through gomobile or a JNI bridge. All exported methods
// use gomobile-compatible scalar, string, or byte-slice types.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"www.bamsoftware.com/git/dnstt.git/noise"

	"example.com/dnstt-go/internal/auth"
	"example.com/dnstt-go/internal/client"
	"example.com/dnstt-go/internal/dns"
	"example.com/dnstt-go/internal/protocol"
	"example.com/dnstt-go/internal/socks5"
	"example.com/dnstt-go/internal/vpn"
)

// Options configures a Handle. It is retained from the original scaffold and
// extended with optional pacing, timeout, and stream-level auth controls.
type Options struct {
	Domain           string
	Resolvers        []string
	PublicKey        string
	MaxOutstanding   int
	QueryIntervalMs  int
	AdaptivePacing   bool
	QueryTimeoutMs   int
	ConnectTimeoutMs int
	// Optional stream-level client authentication run inside the encrypted
	// dnstt Noise NK tunnel. Leave AuthMode empty or "none" for unmodified
	// upstream dnstt-server compatibility. Password, AuthToken, and ClientKey
	// are sensitive and never logged.
	AuthMode  string
	Username  string
	Password  string
	AuthToken string
	ClientKey string
}

// Handle is the embedding API used by the Android application. It owns the
// tunnel session lifecycle, resolver pool health, bounded stream handles, log
// ring, and optional local TCP forwarder.
type Handle struct {
	mu      sync.RWMutex
	client  *client.Client
	cfg     client.Config
	options Options
	authCfg auth.Config

	state      string
	lastError  string
	closed     bool
	starting   bool
	cancelDial context.CancelFunc
	stopMu     sync.Mutex

	session     protocol.Session
	connectedAt time.Time
	stoppedAt   time.Time

	streamsMu sync.Mutex
	streams   map[int64]net.Conn
	nextID    atomic.Int64
	local     *localListener

	vpnEngine *vpn.Engine
	vpnAuth   socks5.Credentials

	logs *logRing
}

// New creates a configured Handle from Options. The tunnel is not started
// until Start is called.
func New(options Options) (*Handle, error) {
	h, err := NewHandle()
	if err != nil {
		return nil, err
	}
	if err := h.configure(options); err != nil {
		return nil, err
	}
	return h, nil
}

// NewHandle creates an unconfigured Handle suitable for gomobile. Call
// Configure before Start.
func NewHandle() (*Handle, error) {
	return &Handle{
		state:   "stopped",
		streams: make(map[int64]net.Conn),
		logs:    newLogRing(256),
	}, nil
}

// Configure sets domain, public key, DNS resolvers, and optional pacing.
// resolversCSV may contain commas or newlines between resolver addresses or
// URLs (https://..., tls://..., tcp://..., udp://..., or host:port).
func (h *Handle) Configure(domain, publicKey, resolversCSV string, maxOutstanding, queryIntervalMs int, adaptivePacing bool, queryTimeoutMs int) error {
	return h.configure(Options{
		Domain:          domain,
		PublicKey:       publicKey,
		Resolvers:       ParseResolvers(resolversCSV),
		MaxOutstanding:  maxOutstanding,
		QueryIntervalMs: queryIntervalMs,
		AdaptivePacing:  adaptivePacing,
		QueryTimeoutMs:  queryTimeoutMs,
	})
}

func (h *Handle) configure(options Options) error {
	if h == nil {
		return errors.New("handle is nil")
	}
	if options.MaxOutstanding == 0 {
		options.MaxOutstanding = 16
	}
	if _, err := noise.DecodeKey(options.PublicKey); err != nil {
		return fmt.Errorf("invalid server public key: %w", err)
	}
	cfg := client.DefaultConfig()
	cfg.Domain = options.Domain
	cfg.MaxOutstanding = options.MaxOutstanding
	if options.QueryIntervalMs < 0 || options.QueryTimeoutMs < 0 || options.ConnectTimeoutMs < 0 {
		return errors.New("timeouts and intervals must not be negative")
	}
	if options.QueryIntervalMs > 0 {
		cfg.QueryInterval = time.Duration(options.QueryIntervalMs) * time.Millisecond
	}
	cfg.AdaptivePacing = options.AdaptivePacing
	if options.QueryTimeoutMs > 0 {
		cfg.QueryTimeout = time.Duration(options.QueryTimeoutMs) * time.Millisecond
	}
	for _, address := range options.Resolvers {
		address = strings.TrimSpace(address)
		if address == "" {
			continue
		}
		cfg.Resolvers = append(cfg.Resolvers, dns.Resolver{Address: address})
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	authCfg := auth.Config{
		Method:    options.AuthMode,
		Username:  options.Username,
		Password:  options.Password,
		Token:     options.AuthToken,
		ClientKey: options.ClientKey,
	}
	if err := authCfg.Validate(); err != nil {
		return err
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errors.New("handle is closed")
	}
	if h.state == "connecting" || h.state == "connected" {
		return errors.New("cannot reconfigure while a tunnel is active")
	}
	cfg.Logger = h.logf
	c, err := client.New(cfg, protocol.NewUpstreamAdapter())
	if err != nil {
		return err
	}
	if h.client != nil {
		_ = h.client.Close()
	}
	h.client = c
	h.cfg = cfg
	h.options = options
	h.authCfg = authCfg
	h.lastError = ""
	h.state = "stopped"
	return nil
}

// ParseResolvers splits a comma/newline separated resolver list.
func ParseResolvers(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ';'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if v := strings.TrimSpace(f); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// SetConnectTimeoutMs configures the handshake timeout used by Start. Zero
// restores the default (30 seconds). It must be called while stopped.
func (h *Handle) SetConnectTimeoutMs(ms int) error {
	if h == nil {
		return errors.New("handle is nil")
	}
	if ms < 0 {
		return errors.New("connect timeout must not be negative")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errors.New("handle is closed")
	}
	if h.state == "connecting" || h.state == "connected" {
		return errors.New("cannot change timeout while a tunnel is active")
	}
	h.options.ConnectTimeoutMs = ms
	return nil
}

// SetVpnSocks5Auth configures optional RFC 1929 username/password credentials
// used by the full-device VPN data plane when opening SOCKS5 CONNECT streams
// to the dnstt-server's upstream SOCKS5 proxy. Both fields must be empty (no
// authentication) or both non-empty. Credentials are never logged.
func (h *Handle) SetVpnSocks5Auth(username, password string) error {
	if h == nil {
		return errors.New("handle is nil")
	}
	creds := socks5.Credentials{Username: username, Password: password}
	if err := creds.Validate(); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errors.New("handle is closed")
	}
	if h.vpnEngine != nil {
		return errors.New("cannot change VPN proxy credentials while the data plane is active")
	}
	h.vpnAuth = creds
	if creds.Enabled() {
		h.log("info", "VPN SOCKS5 proxy credentials configured")
	}
	return nil
}

// StartTun attaches an Android VpnService TUN file descriptor to the connected
// tunnel and starts full-device packet forwarding. The descriptor must be a
// detached file descriptor owned by the caller; on return (success or error)
// the Handle owns and closes it. mtu == 0 selects the default 1280. The upstream
// dnstt-server must forward streams to a SOCKS5 proxy; TCP and DNS are carried
// through the tunnel.
func (h *Handle) StartTun(fd int, mtu int) error {
	if h == nil {
		return errors.New("handle is nil")
	}
	if fd < 0 {
		return errors.New("invalid TUN file descriptor")
	}
	file := os.NewFile(uintptr(fd), "dnstt-tun")
	if file == nil {
		return errors.New("unable to wrap TUN file descriptor")
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = file.Close()
		return errors.New("handle is closed")
	}
	if h.state != "connected" || h.session == nil || h.client == nil {
		h.mu.Unlock()
		_ = file.Close()
		return errors.New("tunnel is not connected")
	}
	if h.vpnEngine != nil {
		h.mu.Unlock()
		_ = file.Close()
		return errors.New("VPN data plane is already running")
	}
	if mtu == 0 {
		mtu = 1280
	}
	eng, err := vpn.New(vpn.Config{
		TUN:            file,
		MTU:            mtu,
		Session:        h.session,
		DNSExchange:    h.client.ExchangeDNS,
		Socks5Username: h.vpnAuth.Username,
		Socks5Password: h.vpnAuth.Password,
		Logger:         h.logf,
	})
	if err != nil {
		h.mu.Unlock()
		_ = file.Close()
		return err
	}
	h.vpnEngine = eng
	// Start under h.mu so Stop cannot detach and stop the engine before its
	// reader and timer goroutines have been launched.
	eng.Start()
	h.mu.Unlock()

	h.log("info", "VPN data plane started (MTU %d)", mtu)
	return nil
}

// SetAuth configures optional stream-level client authentication run inside the
// encrypted dnstt tunnel. Supported modes are "", "none", "auto", "password",
// "token", "pubkey", and "socks5". It must be called while stopped. Credentials
// are never logged.
func (h *Handle) SetAuth(mode, username, password, token, clientKey string) error {
	if h == nil {
		return errors.New("handle is nil")
	}
	authCfg := auth.Config{
		Method:    mode,
		Username:  username,
		Password:  password,
		Token:     token,
		ClientKey: clientKey,
	}
	if err := authCfg.Validate(); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errors.New("handle is closed")
	}
	if h.state == "connecting" || h.state == "connected" {
		return errors.New("cannot change auth while a tunnel is active")
	}
	h.authCfg = authCfg
	h.options.AuthMode = mode
	h.options.Username = username
	h.options.Password = password
	h.options.AuthToken = token
	h.options.ClientKey = clientKey
	h.log("info", "stream auth configured (%s)", authCfg.RedactedString())
	return nil
}

// Start establishes the dnstt session. It blocks until the handshake finishes
// or the connect timeout/context is cancelled.
func (h *Handle) Start() error {
	if h == nil {
		return errors.New("handle is nil")
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return errors.New("handle is closed")
	}
	if h.client == nil {
		h.mu.Unlock()
		return errors.New("handle is not configured")
	}
	if h.starting || h.state == "connecting" || h.state == "connected" {
		h.mu.Unlock()
		return errors.New("tunnel is already active or connecting")
	}
	publicKey := h.options.PublicKey
	if publicKey == "" {
		h.mu.Unlock()
		return errors.New("server public key is required")
	}
	c := h.client
	domain := h.options.Domain
	timeout := 30 * time.Second
	if h.options.ConnectTimeoutMs > 0 {
		timeout = time.Duration(h.options.ConnectTimeoutMs) * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	h.cancelDial = cancel
	h.starting = true
	h.state = "connecting"
	h.lastError = ""
	h.mu.Unlock()

	h.log("info", "connecting to tunnel domain %s", domain)
	sess, err := c.ConnectSession(ctx, publicKey)

	h.mu.Lock()
	ctxErr := ctx.Err()
	cancel()
	stopped := errors.Is(ctxErr, context.Canceled)
	h.starting = false
	h.cancelDial = nil
	if err != nil {
		if h.closed || stopped {
			h.state = "stopped"
			h.lastError = ""
		} else {
			h.state = "error"
			h.lastError = err.Error()
		}
		h.mu.Unlock()
		h.log("error", "connect failed: %v", sanitizeErr(err))
		return err
	}
	if h.closed || stopped {
		h.mu.Unlock()
		_ = sess.Close()
		if h.closed {
			return errors.New("handle is closed")
		}
		return errors.New("tunnel stopped")
	}
	old := h.session
	h.session = sess
	h.connectedAt = time.Now()
	h.state = "connected"
	h.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	h.log("info", "tunnel connected")
	return nil
}

// Stop closes the active session and local listener, returning to stopped.
func (h *Handle) Stop() error {
	if h == nil {
		return nil
	}
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	return h.stopLocked()
}

func (h *Handle) stopLocked() error {
	h.mu.Lock()
	if h.cancelDial != nil {
		h.cancelDial()
		h.cancelDial = nil
	}
	sess := h.session
	h.session = nil
	local := h.local
	h.local = nil
	eng := h.vpnEngine
	h.vpnEngine = nil
	wasActive := h.state == "connected" || h.state == "connecting"
	h.state = "stopped"
	h.stoppedAt = time.Now()
	h.lastError = ""
	h.mu.Unlock()

	// Close the session before waiting on the data plane: smux stream Close
	// can otherwise block on the session's write path for up to its 30-second
	// control-frame timeout while the engine keeps its TUN reader alive.
	if eng != nil {
		eng.BeginStop()
	}
	var err error
	if sess != nil {
		err = sess.Close()
	}
	if eng != nil {
		eng.Stop()
	}
	if local != nil {
		local.Close()
	}
	h.closeAllStreams()
	if wasActive {
		h.log("info", "tunnel stopped")
	}
	return err
}

// Close stops the tunnel and permanently closes the Handle. It is safe to call
// concurrently with Stop and other Close calls; all of them are serialized.
func (h *Handle) Close() error {
	if h == nil {
		return nil
	}
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	h.mu.Unlock()
	err := h.stopLocked()
	h.mu.Lock()
	c := h.client
	h.client = nil
	h.mu.Unlock()
	if c != nil {
		if cerr := c.Close(); err == nil {
			err = cerr
		}
	}
	return err
}

// State returns a JSON object with the current state and error message.
func (h *Handle) State() string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	v := struct {
		State       string `json:"state"`
		Domain      string `json:"domain"`
		Error       string `json:"error"`
		Config      bool   `json:"configured"`
		ConnectedAt string `json:"connectedAt"`
		VPNActive   bool   `json:"vpnActive"`
	}{
		State:     h.state,
		Domain:    h.options.Domain,
		Error:     h.lastError,
		Config:    h.client != nil,
		VPNActive: h.vpnEngine != nil,
	}
	if !h.connectedAt.IsZero() && h.state == "connected" {
		v.ConnectedAt = h.connectedAt.Format(time.RFC3339)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// StatsJSON returns connection, DNS transport, and resolver health statistics.
func (h *Handle) StatsJSON() string {
	h.mu.RLock()
	c := h.client
	sess := h.session
	state := h.state
	connectedAt := h.connectedAt
	opts := h.options
	eng := h.vpnEngine
	h.mu.RUnlock()

	type resolverStat struct {
		Address     string  `json:"address"`
		Transport   string  `json:"transport"`
		Successes   int     `json:"successes"`
		Failures    int     `json:"failures"`
		Timeouts    int     `json:"timeouts"`
		Consecutive int     `json:"consecutiveErrors"`
		SuccessRate float64 `json:"successRate"`
		LastRTTMs   float64 `json:"lastRttMs"`
		AvgRTTMs    float64 `json:"avgRttMs"`
		CooldownMs  int64   `json:"cooldownMs"`
	}
	type statsView struct {
		State             string         `json:"state"`
		Domain            string         `json:"domain"`
		UptimeMs          int64          `json:"uptimeMs"`
		QueriesQueued     uint64         `json:"queriesQueued"`
		QueriesAttempted  uint64         `json:"queriesAttempted"`
		ResponsesReceived uint64         `json:"responsesReceived"`
		ExchangeErrors    uint64         `json:"exchangeErrors"`
		Timeouts          uint64         `json:"timeouts"`
		QueueDropped      uint64         `json:"queueDropped"`
		ResponseDropped   uint64         `json:"responseDropped"`
		BytesQuery        uint64         `json:"bytesQuery"`
		BytesResponse     uint64         `json:"bytesResponse"`
		LastRTTMs         float64        `json:"lastRttMs"`
		AvgRTTMs          float64        `json:"avgRttMs"`
		PacerIntervalMs   float64        `json:"pacerIntervalMs"`
		MaxInFlight       int64          `json:"maxInFlight"`
		ActiveStreams     int            `json:"activeStreams"`
		ActiveLocalConns  int            `json:"activeLocalConns"`
		ActiveConnections int            `json:"activeConnections"`
		VPNActive         bool           `json:"vpnActive"`
		Resolvers         []resolverStat `json:"resolvers"`
	}
	v := statsView{
		State:  state,
		Domain: opts.Domain,
	}
	if !connectedAt.IsZero() && state == "connected" {
		v.UptimeMs = time.Since(connectedAt).Milliseconds()
	}
	if sess != nil {
		st := sess.Stats()
		v.QueriesQueued = st.QueriesQueued
		v.QueriesAttempted = st.QueriesAttempted
		v.ResponsesReceived = st.ResponsesReceived
		v.ExchangeErrors = st.ExchangeErrors
		v.Timeouts = st.Timeouts
		v.QueueDropped = st.QueueDropped
		v.ResponseDropped = st.ResponseDropped
		v.BytesQuery = st.BytesQuery
		v.BytesResponse = st.BytesResponse
		v.LastRTTMs = float64(st.LastRTT) / float64(time.Millisecond)
		v.AvgRTTMs = float64(st.AvgRTT) / float64(time.Millisecond)
		v.PacerIntervalMs = float64(st.PacerInterval) / float64(time.Millisecond)
		v.MaxInFlight = st.MaxInFlight
	}
	h.streamsMu.Lock()
	v.ActiveStreams = len(h.streams)
	h.streamsMu.Unlock()
	h.mu.RLock()
	if h.local != nil {
		v.ActiveLocalConns = h.local.Active()
	}
	h.mu.RUnlock()
	if eng != nil {
		v.VPNActive = true
		v.ActiveConnections = eng.ActiveConns()
	} else {
		v.ActiveConnections = v.ActiveLocalConns
	}
	if c != nil {
		now := time.Now()
		for address, hs := range c.ResolverHealth() {
			rs := resolverStat{
				Address:     address,
				Successes:   hs.Successes,
				Failures:    hs.Failures,
				Timeouts:    hs.Timeouts,
				Consecutive: hs.ConsecutiveErr,
				SuccessRate: hs.SuccessRate(),
				LastRTTMs:   float64(hs.LastRTT) / float64(time.Millisecond),
				AvgRTTMs:    float64(hs.AvgRTT) / float64(time.Millisecond),
			}
			if !hs.CooldownUntil.IsZero() && hs.CooldownUntil.After(now) {
				rs.CooldownMs = hs.CooldownUntil.Sub(now).Milliseconds()
			}
			v.Resolvers = append(v.Resolvers, rs)
		}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ResolverHealthJSON returns resolver health as a JSON array.
func (h *Handle) ResolverHealthJSON() string {
	var view struct {
		Resolvers []resolverJSON `json:"resolvers"`
	}
	h.mu.RLock()
	c := h.client
	h.mu.RUnlock()
	if c != nil {
		now := time.Now()
		for address, hs := range c.ResolverHealth() {
			r := resolverJSON{
				Address:     address,
				Successes:   hs.Successes,
				Failures:    hs.Failures,
				Timeouts:    hs.Timeouts,
				Consecutive: hs.ConsecutiveErr,
				SuccessRate: hs.SuccessRate(),
				LastRTTMs:   float64(hs.LastRTT) / float64(time.Millisecond),
				AvgRTTMs:    float64(hs.AvgRTT) / float64(time.Millisecond),
			}
			if !hs.CooldownUntil.IsZero() && hs.CooldownUntil.After(now) {
				r.CooldownMs = hs.CooldownUntil.Sub(now).Milliseconds()
			}
			view.Resolvers = append(view.Resolvers, r)
		}
	}
	b, _ := json.Marshal(view)
	return string(b)
}

type resolverJSON struct {
	Address     string  `json:"address"`
	Successes   int     `json:"successes"`
	Failures    int     `json:"failures"`
	Timeouts    int     `json:"timeouts"`
	Consecutive int     `json:"consecutiveErrors"`
	SuccessRate float64 `json:"successRate"`
	LastRTTMs   float64 `json:"lastRttMs"`
	AvgRTTMs    float64 `json:"avgRttMs"`
	CooldownMs  int64   `json:"cooldownMs"`
}

// AddResolver adds a resolver to the live pool.
func (h *Handle) AddResolver(address string) error {
	h.mu.RLock()
	c := h.client
	h.mu.RUnlock()
	if c == nil {
		return errors.New("handle is not configured")
	}
	err := c.AddResolver(dns.Resolver{Address: strings.TrimSpace(address)})
	if err == nil {
		h.log("info", "resolver added: %s", address)
	}
	return err
}

// RemoveResolver removes a resolver from the live pool.
func (h *Handle) RemoveResolver(address string) bool {
	h.mu.RLock()
	c := h.client
	h.mu.RUnlock()
	if c == nil {
		return false
	}
	removed := c.RemoveResolver(address)
	if removed {
		h.log("info", "resolver removed: %s", address)
	}
	return removed
}

// ResetResolverHealth clears resolver health counters and cooldowns.
func (h *Handle) ResetResolverHealth() {
	h.mu.RLock()
	c := h.client
	h.mu.RUnlock()
	if c != nil {
		c.ResetResolverHealth()
		h.log("info", "resolver health reset")
	}
}

// --- Diagnostic logs ---

func (h *Handle) logf(format string, args ...interface{}) {
	h.log("info", format, args...)
}

func (h *Handle) log(level, format string, args ...interface{}) {
	if h == nil || h.logs == nil {
		return
	}
	h.logs.add(level, fmt.Sprintf(format, args...))
}

// Logs returns newline-separated log lines (oldest first).
func (h *Handle) Logs() string {
	if h == nil || h.logs == nil {
		return ""
	}
	return h.logs.text()
}

// LogsJSON returns logs as a JSON array of {time, level, message}.
func (h *Handle) LogsJSON() string {
	if h == nil || h.logs == nil {
		return "[]"
	}
	return h.logs.json()
}

// ClearLogs clears the bounded log ring.
func (h *Handle) ClearLogs() {
	if h != nil && h.logs != nil {
		h.logs.clear()
	}
}

func sanitizeErr(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if len(s) > 512 {
		s = s[:512] + "..."
	}
	return s
}

// --- Stream bridge for Kotlin / gomobile ---

const maxBridgeStreams = 256

// OpenStream opens a multiplexed tunnel stream and returns a handle id. Each
// stream is forwarded by the unmodified server to its configured upstream TCP
// address.
func (h *Handle) OpenStream() (int64, error) {
	h.mu.RLock()
	sess := h.session
	state := h.state
	authCfg := h.authCfg
	h.mu.RUnlock()
	if sess == nil || state != "connected" {
		return 0, errors.New("tunnel is not connected")
	}
	h.streamsMu.Lock()
	if len(h.streams) >= maxBridgeStreams {
		h.streamsMu.Unlock()
		return 0, errors.New("too many open streams")
	}
	h.streamsMu.Unlock()
	conn, err := sess.OpenStream()
	if err != nil {
		return 0, err
	}
	if authCfg.Enabled() {
		if err := auth.AuthenticateStream(context.Background(), conn, authCfg); err != nil {
			_ = conn.Close()
			h.log("error", "bridge stream auth failed (%s): %v", authCfg.RedactedString(), sanitizeErr(err))
			return 0, err
		}
	}
	id := h.nextID.Add(1)
	h.streamsMu.Lock()
	if len(h.streams) >= maxBridgeStreams {
		h.streamsMu.Unlock()
		_ = conn.Close()
		return 0, errors.New("too many open streams")
	}
	h.streams[id] = conn
	h.streamsMu.Unlock()
	return id, nil
}

func (h *Handle) stream(id int64) (net.Conn, error) {
	h.streamsMu.Lock()
	defer h.streamsMu.Unlock()
	conn, ok := h.streams[id]
	if !ok {
		return nil, errors.New("unknown stream id")
	}
	return conn, nil
}

// ReadStream reads up to max bytes from a bridge stream. max <= 0 defaults to
// 4096 and is capped at 65536.
func (h *Handle) ReadStream(id int64, max int) ([]byte, error) {
	conn, err := h.stream(id)
	if err != nil {
		return nil, err
	}
	if max <= 0 {
		max = 4096
	}
	if max > 65536 {
		max = 65536
	}
	buf := make([]byte, max)
	n, err := conn.Read(buf)
	if n > 0 {
		if err == io.EOF {
			return buf[:n], nil
		}
		return buf[:n], err
	}
	if err == nil {
		err = io.EOF
	}
	return nil, err
}

// WriteStream writes data to a bridge stream.
func (h *Handle) WriteStream(id int64, data []byte) (int, error) {
	conn, err := h.stream(id)
	if err != nil {
		return 0, err
	}
	return conn.Write(data)
}

// CloseStream closes and removes a bridge stream.
func (h *Handle) CloseStream(id int64) error {
	h.streamsMu.Lock()
	conn, ok := h.streams[id]
	if ok {
		delete(h.streams, id)
	}
	h.streamsMu.Unlock()
	if !ok {
		return nil
	}
	return conn.Close()
}

// CloseAllStreams closes every bridge stream.
func (h *Handle) CloseAllStreams() {
	h.closeAllStreams()
}

func (h *Handle) closeAllStreams() {
	h.streamsMu.Lock()
	conns := make([]net.Conn, 0, len(h.streams))
	for id, c := range h.streams {
		conns = append(conns, c)
		delete(h.streams, id)
	}
	h.streamsMu.Unlock()
	for _, c := range conns {
		_ = c.Close()
	}
}

// --- Local TCP forwarder ---

// StartLocalListener starts a bounded local TCP listener that forwards every
// accepted connection through a new tunnel stream to the server's configured
// upstream address. It returns the bound address. Only one listener may be
// active per Handle.
func (h *Handle) StartLocalListener(address string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.state != "connected" || h.session == nil {
		return "", errors.New("tunnel is not connected")
	}
	if h.local != nil {
		return "", errors.New("local listener is already running")
	}
	if strings.TrimSpace(address) == "" {
		address = "127.0.0.1:0"
	}
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return "", err
	}
	l := newLocalListener(ln, h.session, h.authCfg, h.logf)
	h.local = l
	go l.serve()
	h.log("info", "local TCP forwarder listening on %s", ln.Addr().String())
	return ln.Addr().String(), nil
}

// StopLocalListener stops the local TCP forwarder and closes its connections.
func (h *Handle) StopLocalListener() {
	h.mu.Lock()
	l := h.local
	h.local = nil
	h.mu.Unlock()
	if l != nil {
		l.Close()
		h.log("info", "local TCP forwarder stopped")
	}
}

// ActiveLocalConns returns the current number of forwarded local connections.
func (h *Handle) ActiveLocalConns() int {
	h.mu.RLock()
	l := h.local
	h.mu.RUnlock()
	if l == nil {
		return 0
	}
	return l.Active()
}
