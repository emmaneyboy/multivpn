// Package vpn implements the user-space TUN data plane used by the Android
// VpnService. It terminates outbound IPv4/IPv6 TCP connections from apps and
// carries them as SOCKS5 CONNECT streams through the dnstt session, and it
// resolves UDP/TCP DNS queries sent to the VPN's virtual DNS server through
// the configured encrypted/unencrypted resolvers. Non-DNS UDP has no
// transport over dnstt's TCP-only streams and is dropped.
package vpn

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// VirtualIPv4 is the TUN address and VirtualDNSv4 is the DNS server
	// configured by DnsttVpnService.
	VirtualIPv4   = "10.89.0.2"
	VirtualDNSv4  = "10.89.0.1"
	VirtualIPv6   = "fd00:2::2"
	VirtualDNSv6  = "fd00:2::1"
	defaultMTU    = 1280
	defaultMaxCon = 256
	maxPending    = 256 * 1024
	dnsTimeout    = 15 * time.Second
	idleTimeout   = 10 * time.Minute
)

// StreamOpener is implemented by protocol.Session.
type StreamOpener interface {
	OpenStream() (net.Conn, error)
}

// Config configures the VPN data plane.
type Config struct {
	TUN            *os.File
	MTU            int
	Session        StreamOpener
	DNSExchange    func(ctx context.Context, query []byte) ([]byte, error)
	Socks5Username string
	Socks5Password string
	MaxConnections int
	Logger         func(format string, args ...interface{})
}

// Engine owns the TUN reader, TCP connection table, DNS proxy, and timers.
type Engine struct {
	cfg     Config
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	writeMu sync.Mutex

	connsMu      sync.Mutex
	conns        map[connKey]*tcpConn
	stoppedConns []*tcpConn
	started      bool

	closeOnce sync.Once
	closed    bool
	ipID      atomic.Uint32

	dnsSem chan struct{}
	mtu    int
	mss    int
	maxCon int
	logf   func(string, ...interface{})
}

// New validates cfg and creates a stopped engine. It takes ownership of
// cfg.TUN on success; on error the caller remains responsible for it.
func New(cfg Config) (*Engine, error) {
	if cfg.TUN == nil {
		return nil, errors.New("vpn: TUN file is required")
	}
	if cfg.Session == nil {
		return nil, errors.New("vpn: tunnel session is required")
	}
	if cfg.MTU == 0 {
		cfg.MTU = defaultMTU
	}
	if cfg.MTU < 576 || cfg.MTU > 65535 {
		return nil, fmt.Errorf("vpn: invalid MTU %d", cfg.MTU)
	}
	if cfg.MaxConnections <= 0 {
		cfg.MaxConnections = defaultMaxCon
	}
	if cfg.MaxConnections > 4096 {
		cfg.MaxConnections = 4096
	}
	ctx, cancel := context.WithCancel(context.Background())
	logf := cfg.Logger
	if logf == nil {
		logf = func(string, ...interface{}) {}
	}
	// The MSS reserves 20 bytes of TCP header and 40 bytes for the larger IPv6
	// header so TCP segments never exceed the TUN MTU on either family.
	return &Engine{
		cfg:     cfg,
		ctx:     ctx,
		cancel:  cancel,
		conns:   make(map[connKey]*tcpConn),
		dnsSem:  make(chan struct{}, 64),
		mtu:     cfg.MTU,
		mss:     cfg.MTU - 60,
		maxCon:  cfg.MaxConnections,
		logf:    logf,
	}, nil
}

// addWorkers registers n goroutines with the engine WaitGroup. Registering
// under connsMu and rejecting new work once closed guarantees no Add can race
// with the Wait in Stop, even when connections or DNS queries finish their
// setup concurrently with shutdown.
func (e *Engine) addWorkers(n int) bool {
	e.connsMu.Lock()
	defer e.connsMu.Unlock()
	if e.closed {
		return false
	}
	e.wg.Add(n)
	return true
}

// Start launches the TUN reader and retransmission timer. It is safe to call
// once; Stop may be called before or after Start.
func (e *Engine) Start() {
	e.connsMu.Lock()
	if e.closed || e.started {
		e.connsMu.Unlock()
		return
	}
	e.started = true
	e.wg.Add(2)
	e.connsMu.Unlock()
	go func() {
		defer e.wg.Done()
		e.readLoop()
	}()
	go func() {
		defer e.wg.Done()
		e.tickLoop()
	}()
}

// BeginStop marks the engine closed, cancels its context, closes the TUN
// descriptor, and detaches the connection table without waiting for workers.
// It is idempotent and lets callers close the underlying tunnel session before
// Stop aborts connections, so stream Close calls cannot block on a stalled
// session write path. Stop must still be called to release all resources.
func (e *Engine) BeginStop() {
	e.closeOnce.Do(func() {
		e.connsMu.Lock()
		e.closed = true
		conns := make([]*tcpConn, 0, len(e.conns))
		for _, c := range e.conns {
			conns = append(conns, c)
		}
		e.conns = make(map[connKey]*tcpConn)
		e.stoppedConns = conns
		e.connsMu.Unlock()

		e.cancel()
		_ = e.cfg.TUN.Close()
	})
}

// Stop closes the TUN descriptor and all connections and waits for worker
// goroutines. It is idempotent.
func (e *Engine) Stop() {
	e.BeginStop()
	for _, c := range e.stoppedConns {
		c.abort()
	}
	e.wg.Wait()
}

// ActiveConns returns the current number of proxied TCP connections.
func (e *Engine) ActiveConns() int {
	e.connsMu.Lock()
	defer e.connsMu.Unlock()
	return len(e.conns)
}

func (e *Engine) isClosed() bool {
	e.connsMu.Lock()
	defer e.connsMu.Unlock()
	return e.closed
}

func (e *Engine) readLoop() {
	buf := make([]byte, 65535)
	for {
		n, err := e.cfg.TUN.Read(buf)
		if err != nil {
			if !e.isClosed() {
				e.logf("vpn: TUN read stopped: %v", err)
			}
			return
		}
		if n <= 0 {
			continue
		}
		pkt, ok := parsePacket(buf[:n])
		if !ok {
			continue
		}
		switch pkt.proto {
		case protoTCP:
			e.handleTCP(pkt)
		case protoUDP:
			e.handleUDP(pkt)
		}
	}
}

func (e *Engine) tickLoop() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case now := <-ticker.C:
			e.connsMu.Lock()
			conns := make([]*tcpConn, 0, len(e.conns))
			for _, c := range e.conns {
				conns = append(conns, c)
			}
			e.connsMu.Unlock()
			for _, c := range conns {
				c.onTick(now)
			}
		}
	}
}

func (e *Engine) writePacket(pkt []byte) {
	if pkt == nil || e.isClosed() {
		return
	}
	e.writeMu.Lock()
	_, err := e.cfg.TUN.Write(pkt)
	e.writeMu.Unlock()
	if err != nil && !e.isClosed() {
		e.logf("vpn: TUN write failed: %v", err)
	}
}

func (e *Engine) removeConn(key connKey, c *tcpConn) {
	e.connsMu.Lock()
	if e.conns[key] == c {
		delete(e.conns, key)
	}
	e.connsMu.Unlock()
}

func (e *Engine) sendTCP(src, dst netip.Addr, srcPort, dstPort uint16, seq, ack uint32, flags byte, window uint16, options, data []byte) {
	if e.isClosed() || !src.IsValid() || !dst.IsValid() || src.Is4() != dst.Is4() {
		return
	}
	seg := make([]byte, 20+len(options)+len(data))
	binary.BigEndian.PutUint16(seg[0:2], srcPort)
	binary.BigEndian.PutUint16(seg[2:4], dstPort)
	binary.BigEndian.PutUint32(seg[4:8], seq)
	binary.BigEndian.PutUint32(seg[8:12], ack)
	seg[12] = byte((20+len(options))/4) << 4
	seg[13] = flags
	binary.BigEndian.PutUint16(seg[14:16], window)
	copy(seg[20:], options)
	copy(seg[20+len(options):], data)
	binary.BigEndian.PutUint16(seg[16:18], checksumWithPseudo(src, dst, protoTCP, seg))
	e.writePacket(e.buildIP(src, dst, protoTCP, seg))
}

func (e *Engine) sendUDP(src, dst netip.Addr, srcPort, dstPort uint16, payload []byte) {
	if e.isClosed() || !src.IsValid() || !dst.IsValid() || src.Is4() != dst.Is4() {
		return
	}
	if 8+len(payload) > 0xffff {
		return
	}
	seg := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint16(seg[0:2], srcPort)
	binary.BigEndian.PutUint16(seg[2:4], dstPort)
	binary.BigEndian.PutUint16(seg[4:6], uint16(len(seg)))
	copy(seg[8:], payload)
	csum := checksumWithPseudo(src, dst, protoUDP, seg)
	if csum == 0 {
		csum = 0xffff
	}
	binary.BigEndian.PutUint16(seg[6:8], csum)
	e.writePacket(e.buildIP(src, dst, protoUDP, seg))
}

func (e *Engine) sendTCPReset(toSrc, fromDst netip.Addr, srcPort, dstPort uint16, seq, ack uint32) {
	// Reply from the packet's destination back to its source.
	e.sendTCP(fromDst, toSrc, dstPort, srcPort, seq, ack, tcpRST|tcpACK, 0, nil, nil)
}

func (e *Engine) handleTCP(pkt packet) {
	if len(pkt.payload) < 20 {
		return
	}
	seg := pkt.payload
	srcPort := binary.BigEndian.Uint16(seg[0:2])
	dstPort := binary.BigEndian.Uint16(seg[2:4])
	seq := binary.BigEndian.Uint32(seg[4:8])
	ack := binary.BigEndian.Uint32(seg[8:12])
	dataOff := int(seg[12]>>4) * 4
	if dataOff < 20 || dataOff > len(seg) {
		return
	}
	flags := seg[13]
	window := binary.BigEndian.Uint16(seg[14:16])
	var data []byte
	if len(seg) > dataOff {
		data = seg[dataOff:]
	}
	key := connKey{local: pkt.src, localPort: srcPort, remote: pkt.dst, remotePort: dstPort}

	e.connsMu.Lock()
	if e.closed {
		e.connsMu.Unlock()
		return
	}
	c := e.conns[key]
	if c == nil {
		if flags&tcpRST != 0 {
			e.connsMu.Unlock()
			return
		}
		if flags&tcpSYN != 0 && flags&tcpACK == 0 {
			if len(e.conns) >= e.maxCon {
				e.connsMu.Unlock()
				e.sendTCPReset(pkt.src, pkt.dst, srcPort, dstPort, 0, seq+1)
				return
			}
			mss := parseMSSOption(seg[20:dataOff])
			c = newTCPConn(e, key, seq, window, mss)
			e.conns[key] = c
			e.connsMu.Unlock()
			c.start()
			return
		}
		e.connsMu.Unlock()
		if flags&tcpACK != 0 {
			e.sendTCPReset(pkt.src, pkt.dst, srcPort, dstPort, ack, 0)
		} else {
			e.sendTCPReset(pkt.src, pkt.dst, srcPort, dstPort, 0, seq+uint32(len(data))+1)
		}
		return
	}
	e.connsMu.Unlock()
	c.onSegment(seq, ack, flags, window, data)
}

func (e *Engine) handleUDP(pkt packet) {
	seg := pkt.payload
	if len(seg) < 8 {
		return
	}
	srcPort := binary.BigEndian.Uint16(seg[0:2])
	dstPort := binary.BigEndian.Uint16(seg[2:4])
	length := int(binary.BigEndian.Uint16(seg[4:6]))
	if length < 8 || length > len(seg) {
		return
	}
	data := seg[8:length]
	if dstPort != 53 || len(data) == 0 || e.cfg.DNSExchange == nil {
		return
	}
	query := make([]byte, len(data))
	copy(query, data)
	select {
	case e.dnsSem <- struct{}{}:
	default:
		return
	}
	if !e.addWorkers(1) {
		<-e.dnsSem
		return
	}
	go func() {
		defer e.wg.Done()
		defer func() { <-e.dnsSem }()
		ctx, cancel := context.WithTimeout(e.ctx, dnsTimeout)
		resp, err := e.cfg.DNSExchange(ctx, query)
		cancel()
		if err != nil || len(resp) == 0 {
			return
		}
		headerLen := 20
		if pkt.dst.Is6() {
			headerLen = 40
		}
		maxPayload := e.mtu - headerLen - 8
		if maxPayload < 512 {
			maxPayload = 512
		}
		if len(resp) > maxPayload {
			// Return a question-only reply with TC set so the client retries
			// over DNS/TCP, which is served by serveDNSTCP.
			resp = truncatedDNSResponse(query, resp, maxPayload)
			if len(resp) == 0 {
				return
			}
		}
		e.sendUDP(pkt.dst, pkt.src, 53, srcPort, resp)
	}()
}

// truncatedDNSResponse builds a minimal TC=1 DNS reply that keeps the original
// question and drops answer/authority/additional records.
func truncatedDNSResponse(query, resp []byte, maxLen int) []byte {
	if len(query) < 12 || len(resp) < 12 {
		return nil
	}
	qend := dnsQuestionEnd(query)
	if qend < 12 || qend > len(query) || qend > maxLen {
		return nil
	}
	out := make([]byte, qend)
	copy(out, query[:qend])
	copy(out[0:2], resp[0:2])
	flags := binary.BigEndian.Uint16(resp[2:4]) | 0x0200 // TC
	binary.BigEndian.PutUint16(out[2:4], flags)
	binary.BigEndian.PutUint16(out[6:8], 0)
	binary.BigEndian.PutUint16(out[8:10], 0)
	binary.BigEndian.PutUint16(out[10:12], 0)
	return out
}

func dnsQuestionEnd(msg []byte) int {
	if len(msg) < 12 {
		return 0
	}
	qd := int(binary.BigEndian.Uint16(msg[4:6]))
	off := 12
	for i := 0; i < qd; i++ {
		for {
			if off >= len(msg) {
				return 0
			}
			l := int(msg[off])
			off++
			if l == 0 {
				break
			}
			if l&0xc0 != 0 || off+l > len(msg) {
				return 0
			}
			off += l
		}
		if off+4 > len(msg) {
			return 0
		}
		off += 4
	}
	return off
}

func isVirtualDNS(addr netip.Addr) bool {
	if addr.Is4() {
		return addr == netip.MustParseAddr(VirtualDNSv4)
	}
	return addr == netip.MustParseAddr(VirtualDNSv6)
}

func (e *Engine) serveDNSTCP(conn net.Conn) {
	defer conn.Close()
	for {
		var lenBuf [2]byte
		if _, err := io.ReadFull(conn, lenBuf[:]); err != nil {
			return
		}
		n := int(binary.BigEndian.Uint16(lenBuf[:]))
		if n == 0 {
			return
		}
		query := make([]byte, n)
		if _, err := io.ReadFull(conn, query); err != nil {
			return
		}
		if e.cfg.DNSExchange == nil {
			return
		}
		ctx, cancel := context.WithTimeout(e.ctx, dnsTimeout)
		resp, err := e.cfg.DNSExchange(ctx, query)
		cancel()
		if err != nil || len(resp) == 0 || len(resp) > 0xffff {
			return
		}
		frame := make([]byte, 2+len(resp))
		binary.BigEndian.PutUint16(frame[0:2], uint16(len(resp)))
		copy(frame[2:], resp)
		for len(frame) > 0 {
			nw, werr := conn.Write(frame)
			if werr != nil {
				return
			}
			if nw <= 0 {
				return
			}
			frame = frame[nw:]
		}
	}
}
