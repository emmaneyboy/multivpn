package dns

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Resolver transport names. They are also accepted as address scheme prefixes
// ("udp://", "tcp://", "tls://", "https://").
const (
	TransportUDP   = "udp"
	TransportTCP   = "tcp"
	TransportTLS   = "tls"
	TransportHTTPS = "https"
)

const (
	defaultDNSPort  = "53"
	defaultDoTPort  = "853"
	maxDNSMessage   = 65535
	defaultTimeout  = 4 * time.Second
	maxDoHBodyBytes = 65535
)

// NormalizeResolver validates a resolver and resolves its transport kind and
// endpoint. A plain address uses UDP with automatic TCP fallback on truncation.
func NormalizeResolver(r Resolver) (kind, endpoint string, err error) {
	if strings.TrimSpace(r.Address) == "" {
		return "", "", errors.New("resolver address cannot be empty")
	}
	addr := strings.TrimSpace(r.Address)
	kind = strings.ToLower(strings.TrimSpace(r.Transport))

	if i := strings.Index(addr, "://"); i > 0 {
		scheme := strings.ToLower(addr[:i])
		if kind != "" && scheme != kind && !(scheme == "dot" && kind == "tls") && !(scheme == "doh" && (kind == "https" || kind == "http")) {
			return "", "", fmt.Errorf("resolver %q: transport %q conflicts with address scheme %q", r.Address, r.Transport, scheme)
		}
		kind = scheme
		addr = addr[i+3:]
	}
	switch kind {
	case "", "udp":
		kind = TransportUDP
		endpoint, err = ensurePort(addr, defaultDNSPort)
	case "tcp":
		endpoint, err = ensurePort(addr, defaultDNSPort)
	case "tls", "dot":
		kind = TransportTLS
		endpoint, err = ensurePort(addr, defaultDoTPort)
	case "https", "doh":
		// Keep the full URL for DoH, including scheme and path.
		u, parseErr := url.Parse(r.Address)
		if parseErr != nil {
			return "", "", fmt.Errorf("resolver %q: %w", r.Address, parseErr)
		}
		if u.Scheme == "" || u.Host == "" {
			return "", "", fmt.Errorf("resolver %q: DoH requires a full URL", r.Address)
		}
		if u.Scheme != "https" && u.Scheme != "http" {
			return "", "", fmt.Errorf("resolver %q: unsupported DoH scheme %q", r.Address, u.Scheme)
		}
		kind = TransportHTTPS
		endpoint = u.String()
	default:
		return "", "", fmt.Errorf("resolver %q: unknown transport %q", r.Address, r.Transport)
	}
	if err != nil {
		return "", "", fmt.Errorf("resolver %q: %w", r.Address, err)
	}
	return kind, endpoint, nil
}

func ensurePort(addr, defaultPort string) (string, error) {
	if addr == "" {
		return "", errors.New("address cannot be empty")
	}
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr, nil
	}
	// Bare host or IP (including IPv6 literals).
	host := strings.Trim(addr, "[]")
	if host == "" || strings.ContainsAny(host, "/?#@") {
		return "", fmt.Errorf("invalid address %q", addr)
	}
	return net.JoinHostPort(host, defaultPort), nil
}

// UDPExchange performs one stateless UDP DNS exchange. It is kept for
// compatibility with the original scaffold and for simple callers. The managed
// Pool uses a persistent per-resolver UDP socket with request ID demultiplexing
// and TCP fallback for truncation.
func UDPExchange(ctx context.Context, address string, query []byte) ([]byte, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if _, err := conn.Write(query); err != nil {
		return nil, err
	}
	buf := make([]byte, maxDNSMessage)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), buf[:n]...), nil
}

func isTruncated(resp []byte) bool {
	// DNS header: ID (2), flags (2). TC is bit 9, i.e. 0x02 in flags high byte.
	return len(resp) >= 4 && resp[2]&0x02 != 0
}

// managedExchange owns per-resolver state (persistent UDP sockets, DoH HTTP
// clients, DoT connections) and implements standard DNS transport rules
// without modifying opaque DNS wire messages.
type managedExchange struct {
	mu        sync.Mutex
	eps       map[string]*resolverEndpoint
	closed    bool
	tlsConfig *tls.Config
}

func newManagedExchange(tlsConfig *tls.Config) *managedExchange {
	return &managedExchange{eps: make(map[string]*resolverEndpoint), tlsConfig: tlsConfig}
}

func (m *managedExchange) close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	eps := make([]*resolverEndpoint, 0, len(m.eps))
	for _, ep := range m.eps {
		eps = append(eps, ep)
	}
	m.eps = nil
	m.mu.Unlock()
	for _, ep := range eps {
		ep.close()
	}
}

func (m *managedExchange) endpoint(r Resolver) (*resolverEndpoint, error) {
	kind, endpoint, err := NormalizeResolver(r)
	if err != nil {
		return nil, err
	}
	key := kind + "|" + endpoint
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errors.New("DNS pool is closed")
	}
	if ep, ok := m.eps[key]; ok {
		return ep, nil
	}
	ep := &resolverEndpoint{kind: kind, endpoint: endpoint, tlsConfig: m.tlsConfig}
	m.eps[key] = ep
	return ep, nil
}

func (m *managedExchange) exchange(ctx context.Context, r Resolver, query []byte) ([]byte, error) {
	ep, err := m.endpoint(r)
	if err != nil {
		return nil, err
	}
	switch ep.kind {
	case TransportUDP:
		return ep.exchangeUDP(ctx, query)
	case TransportTCP:
		return tcpRoundTrip(ctx, ep.endpoint, query)
	case TransportTLS:
		return ep.exchangeTLS(ctx, query)
	case TransportHTTPS:
		return ep.exchangeHTTPS(ctx, query)
	default:
		return nil, fmt.Errorf("unsupported resolver transport %q", ep.kind)
	}
}

type resolverEndpoint struct {
	kind      string
	endpoint  string
	tlsConfig *tls.Config
	mu        sync.Mutex

	// UDP state.
	udp *udpEndpoint

	// DoH state.
	httpClient *http.Client

	// DoT state.
	dotConn net.Conn
	dotSem  chan struct{}
}

func (ep *resolverEndpoint) close() {
	ep.mu.Lock()
	defer ep.mu.Unlock()
	if ep.udp != nil {
		ep.udp.close()
		ep.udp = nil
	}
	if ep.dotConn != nil {
		_ = ep.dotConn.Close()
		ep.dotConn = nil
	}
	if ep.httpClient != nil {
		ep.httpClient.CloseIdleConnections()
		ep.httpClient = nil
	}
}

// --- UDP with request-ID demultiplexing and TCP fallback ---

type udpResult struct {
	resp []byte
	err  error
}

type udpEndpoint struct {
	endpoint string
	mu       sync.Mutex
	conn     net.Conn
	pending  map[uint16]chan udpResult
	closed   bool
	done     chan struct{}
	wg       sync.WaitGroup
}

func newUDPEndpoint(ctx context.Context, endpoint string) (*udpEndpoint, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", endpoint)
	if err != nil {
		return nil, err
	}
	u := &udpEndpoint{
		endpoint: endpoint,
		conn:     conn,
		pending:  make(map[uint16]chan udpResult),
		done:     make(chan struct{}),
	}
	u.wg.Add(1)
	go u.readLoop()
	return u, nil
}

func (u *udpEndpoint) readLoop() {
	defer u.wg.Done()
	buf := make([]byte, maxDNSMessage)
	for {
		n, err := u.conn.Read(buf)
		if err != nil {
			u.failAll(err)
			return
		}
		if n < 2 {
			continue
		}
		id := binary.BigEndian.Uint16(buf[:2])
		resp := append([]byte(nil), buf[:n]...)
		u.mu.Lock()
		ch, ok := u.pending[id]
		if ok {
			delete(u.pending, id)
		}
		u.mu.Unlock()
		if ok {
			select {
			case ch <- udpResult{resp: resp}:
			default:
			}
		}
	}
}

func (u *udpEndpoint) failAll(err error) {
	u.mu.Lock()
	closed := u.closed
	u.closed = true
	pending := u.pending
	u.pending = nil
	close(u.done)
	u.mu.Unlock()
	if closed {
		return
	}
	if err == nil {
		err = errors.New("UDP DNS socket closed")
	}
	for _, ch := range pending {
		select {
		case ch <- udpResult{err: err}:
		default:
		}
	}
}

func (u *udpEndpoint) close() {
	_ = u.conn.Close()
	u.mu.Lock()
	if !u.closed {
		// Let readLoop observe the close and fail pending requests.
		u.mu.Unlock()
		u.wg.Wait()
		return
	}
	u.mu.Unlock()
	u.wg.Wait()
}

func (ep *resolverEndpoint) getUDP(ctx context.Context) (*udpEndpoint, error) {
	ep.mu.Lock()
	u := ep.udp
	if u != nil {
		u.mu.Lock()
		closed := u.closed
		u.mu.Unlock()
		if closed {
			u.wg.Wait()
			u = nil
			ep.udp = nil
		}
	}
	ep.mu.Unlock()
	if u != nil {
		return u, nil
	}
	newU, err := newUDPEndpoint(ctx, ep.endpoint)
	if err != nil {
		return nil, err
	}
	ep.mu.Lock()
	if ep.udp != nil {
		// Another goroutine raced us; keep the existing live socket.
		existing := ep.udp
		existing.mu.Lock()
		closed := existing.closed
		existing.mu.Unlock()
		if !closed {
			ep.mu.Unlock()
			newU.close()
			return existing, nil
		}
	}
	ep.udp = newU
	ep.mu.Unlock()
	return newU, nil
}

func (ep *resolverEndpoint) exchangeUDP(ctx context.Context, query []byte) ([]byte, error) {
	if len(query) < 12 {
		// Not a DNS message (owned by caller); preserve opaque behavior
		// with a stateless exchange.
		return UDPExchange(ctx, ep.endpoint, query)
	}
	u, err := ep.getUDP(ctx)
	if err != nil {
		return nil, err
	}
	id := binary.BigEndian.Uint16(query[:2])
	ch := make(chan udpResult, 1)
	u.mu.Lock()
	if u.closed {
		u.mu.Unlock()
		// Reconnect once.
		ep.mu.Lock()
		if ep.udp == u {
			ep.udp = nil
		}
		ep.mu.Unlock()
		u, err = ep.getUDP(ctx)
		if err != nil {
			return nil, err
		}
		u.mu.Lock()
	}
	if _, busy := u.pending[id]; busy {
		// Request ID collision. Fall back to an isolated socket rather
		// than rewriting the opaque query.
		u.mu.Unlock()
		return UDPExchange(ctx, ep.endpoint, query)
	}
	u.pending[id] = ch
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		if cur, ok := u.pending[id]; ok && cur == ch {
			delete(u.pending, id)
		}
		u.mu.Unlock()
	}()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := u.conn.Write(query); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		if res.err != nil {
			return nil, res.err
		}
		if isTruncated(res.resp) {
			// RFC 1035 / RFC 7766: retry truncated UDP responses over TCP.
			tcpResp, tcpErr := tcpRoundTrip(ctx, ep.endpoint, query)
			if tcpErr != nil {
				return nil, fmt.Errorf("truncated DNS response and TCP fallback failed: %w", tcpErr)
			}
			return tcpResp, nil
		}
		return res.resp, nil
	}
}

// --- TCP and DoT ---

func tcpRoundTrip(ctx context.Context, endpoint string, query []byte) ([]byte, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return streamRoundTrip(ctx, conn, query)
}

func streamRoundTrip(ctx context.Context, conn net.Conn, query []byte) ([]byte, error) {
	if len(query) > maxDNSMessage {
		return nil, errors.New("DNS query exceeds 65535 bytes")
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	var hdr [2]byte
	binary.BigEndian.PutUint16(hdr[:], uint16(len(query)))
	if _, err := conn.Write(append(hdr[:], query...)); err != nil {
		return nil, err
	}
	br := bufio.NewReader(conn)
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(hdr[:]))
	if n == 0 {
		return nil, errors.New("empty DNS response over stream transport")
	}
	resp := make([]byte, n)
	if _, err := io.ReadFull(br, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func (ep *resolverEndpoint) exchangeTLS(ctx context.Context, query []byte) ([]byte, error) {
	ep.mu.Lock()
	if ep.dotSem == nil {
		ep.dotSem = make(chan struct{}, 1)
	}
	sem := ep.dotSem
	ep.mu.Unlock()

	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	ep.mu.Lock()
	conn := ep.dotConn
	ep.mu.Unlock()
	if conn == nil {
		host, _, err := net.SplitHostPort(ep.endpoint)
		if err != nil {
			return nil, err
		}
		var tlsCfg *tls.Config
		if ep.tlsConfig != nil {
			tlsCfg = ep.tlsConfig.Clone()
		} else {
			tlsCfg = &tls.Config{}
		}
		if tlsCfg.ServerName == "" {
			tlsCfg.ServerName = host
		}
		if tlsCfg.MinVersion == 0 {
			tlsCfg.MinVersion = tls.VersionTLS12
		}
		d := &tls.Dialer{Config: tlsCfg}
		conn, err = d.DialContext(ctx, "tcp", ep.endpoint)
		if err != nil {
			return nil, err
		}
		ep.mu.Lock()
		if ep.dotConn == nil {
			ep.dotConn = conn
			ep.mu.Unlock()
		} else {
			ep.mu.Unlock()
			_ = conn.Close()
			conn = ep.dotConn
		}
	}
	resp, err := streamRoundTrip(ctx, conn, query)
	if err != nil {
		ep.mu.Lock()
		if ep.dotConn == conn {
			_ = ep.dotConn.Close()
			ep.dotConn = nil
		}
		ep.mu.Unlock()
		return nil, err
	}
	return resp, nil
}

// --- DoH ---

func (ep *resolverEndpoint) getHTTPClient() *http.Client {
	ep.mu.Lock()
	defer ep.mu.Unlock()
	if ep.httpClient == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = nil
		tr.ForceAttemptHTTP2 = true
		tr.MaxIdleConnsPerHost = 32
		if ep.tlsConfig != nil {
			tr.TLSClientConfig = ep.tlsConfig.Clone()
		}
		ep.httpClient = &http.Client{Transport: tr}
	}
	return ep.httpClient
}

func (ep *resolverEndpoint) exchangeHTTPS(ctx context.Context, query []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep.endpoint, bytes.NewReader(query))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-message")
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("User-Agent", "") // Match upstream dnstt DoH behavior.
	resp, err := ep.getHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("DoH resolver returned HTTP %s", resp.Status)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "" {
		if mt, _, err := mime.ParseMediaType(ct); err != nil || mt != "application/dns-message" {
			return nil, fmt.Errorf("unknown DoH Content-Type %q", ct)
		}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDoHBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxDoHBodyBytes {
		return nil, errors.New("DoH response exceeds maximum DNS message size")
	}
	if len(body) == 0 {
		return nil, errors.New("empty DoH response")
	}
	return body, nil
}

// ExchangeResolver performs one DNS exchange with the specified resolver using
// the managed transport rules (UDP with TCP fallback, TCP, DoT, or DoH).
func ExchangeResolver(ctx context.Context, r Resolver, query []byte) ([]byte, error) {
	m := newManagedExchange(nil)
	defer m.close()
	return m.exchange(ctx, r, query)
}
