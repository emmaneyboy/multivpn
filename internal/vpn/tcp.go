package vpn

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

	"example.com/dnstt-go/internal/socks5"
)

const (
	tcpFIN = 0x01
	tcpSYN = 0x02
	tcpRST = 0x04
	tcpPSH = 0x08
	tcpACK = 0x10
)

type connKey struct {
	local      netip.Addr
	localPort  uint16
	remote     netip.Addr
	remotePort uint16
}

type segment struct {
	seq     uint32
	seqLen  uint32
	data    []byte
	flags   byte
	sentAt  time.Time
	retries int
}

type tcpConn struct {
	e   *Engine
	key connKey

	mss       int
	iss       uint32
	sndUna    uint32
	sndNxt    uint32
	rcvNxt    uint32
	peerWin   uint32
	advWindow uint16

	synAcked    bool
	clientFin   bool
	upstreamEOF bool
	finPending  bool
	finSent     bool
	finAcked    bool
	finished    bool
	closed      bool

	pending []byte
	unacked []*segment

	upstream       net.Conn
	upstreamClosed bool
	upCh           chan []byte
	upChDone       bool

	lastActivity time.Time
	mu           sync.Mutex
	done         chan struct{}
	spaceCh      chan struct{}
	closeOnce    sync.Once
}

func newTCPConn(e *Engine, key connKey, synSeq uint32, window uint16, clientMSS int) *tcpConn {
	iss := randomISS()
	mss := e.mss
	if clientMSS >= 64 && clientMSS < mss {
		mss = clientMSS
	}
	c := &tcpConn{
		e:            e,
		key:          key,
		mss:          mss,
		iss:          iss,
		sndUna:       iss,
		sndNxt:       iss + 1,
		rcvNxt:       synSeq + 1,
		peerWin:      uint32(window),
		advWindow:    65535,
		upCh:         make(chan []byte, 128),
		lastActivity: time.Now(),
		done:         make(chan struct{}),
		spaceCh:      make(chan struct{}, 1),
	}
	c.unacked = []*segment{{
		seq:     iss,
		seqLen:  1,
		flags:   tcpSYN,
		sentAt:  time.Now(),
		retries: 0,
	}}
	return c
}

func randomISS() uint32 {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return binary.BigEndian.Uint32(b[:])
	}
	return uint32(time.Now().UnixNano())
}

func parseMSSOption(opts []byte) int {
	for i := 0; i < len(opts); {
		kind := opts[i]
		if kind == 0 {
			break
		}
		if kind == 1 {
			i++
			continue
		}
		if i+1 >= len(opts) {
			break
		}
		l := int(opts[i+1])
		if l < 2 || i+l > len(opts) {
			break
		}
		if kind == 2 && l == 4 {
			return int(binary.BigEndian.Uint16(opts[i+2 : i+4]))
		}
		i += l
	}
	return 0
}

func mssOption(mss int) []byte {
	if mss <= 0 {
		return nil
	}
	return []byte{2, 4, byte(mss >> 8), byte(mss)}
}

func seqLess(a, b uint32) bool    { return int32(a-b) < 0 }
func seqGreater(a, b uint32) bool { return int32(a-b) > 0 }

func (c *tcpConn) start() {
	c.mu.Lock()
	c.sendSynAckLocked()
	c.mu.Unlock()

	if !c.e.addWorkers(1) {
		c.abort()
		return
	}
	go func() {
		defer c.e.wg.Done()
		c.dialUpstream()
	}()
}

func (c *tcpConn) sendSynAckLocked() {
	c.e.sendTCP(c.key.remote, c.key.local, c.key.remotePort, c.key.localPort,
		c.iss, c.rcvNxt, tcpSYN|tcpACK, c.advWindow, mssOption(c.mss), nil)
}

func (c *tcpConn) dialUpstream() {
	var up net.Conn
	if c.key.remotePort == 53 && isVirtualDNS(c.key.remote) {
		if c.e.cfg.DNSExchange == nil {
			c.onDialFailed(errors.New("DNS resolver is not configured"))
			return
		}
		client, server := net.Pipe()
		if !c.e.addWorkers(1) {
			_ = client.Close()
			_ = server.Close()
			c.abort()
			return
		}
		go func() {
			defer c.e.wg.Done()
			c.e.serveDNSTCP(server)
		}()
		up = client
	} else {
		stream, err := c.e.cfg.Session.OpenStream()
		if err != nil {
			c.onDialFailed(err)
			return
		}
		creds := socks5.Credentials{
			Username: c.e.cfg.Socks5Username,
			Password: c.e.cfg.Socks5Password,
		}
		// Closing the stream on cancellation or engine shutdown also unblocks
		// smux writes waiting for window updates, whose own deadline is only
		// captured when Write starts.
		dialCtx, cancelDial := context.WithCancel(c.e.ctx)
		stopCancel := context.AfterFunc(dialCtx, func() {
			_ = stream.Close()
		})
		err = socks5.Connect(dialCtx, stream, c.key.remote, c.key.remotePort, creds, 20*time.Second)
		stopCancel()
		cancelDial()
		if err == nil {
			err = c.e.ctx.Err()
		}
		if err != nil {
			_ = stream.Close()
			c.onDialFailed(err)
			return
		}
		up = stream
	}

	c.mu.Lock()
	if c.closed || !c.e.addWorkers(2) {
		c.mu.Unlock()
		_ = up.Close()
		c.abort()
		return
	}
	c.upstream = up
	c.mu.Unlock()

	go func() {
		defer c.e.wg.Done()
		c.readerLoop(up)
	}()
	go func() {
		defer c.e.wg.Done()
		c.writerLoop(up)
	}()
}

func (c *tcpConn) onDialFailed(err error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if c.e.isClosed() {
		c.mu.Unlock()
		c.abort()
		return
	}
	c.e.logf("vpn: upstream connection failed: %v", err)
	seq := c.sndNxt
	ack := c.rcvNxt
	c.e.sendTCP(c.key.remote, c.key.local, c.key.remotePort, c.key.localPort,
		seq, ack, tcpRST|tcpACK, 0, nil, nil)
	c.mu.Unlock()
	c.abort()
}

func (c *tcpConn) readerLoop(up net.Conn) {
	buf := make([]byte, 16*1024)
	for {
		n, err := up.Read(buf)
		if n > 0 {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			if c.enqueueOutbound(chunk) != nil {
				return
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				c.onUpstreamEOF()
				return
			}
			c.mu.Lock()
			closedLocally := c.upstreamClosed
			c.mu.Unlock()
			if closedLocally {
				c.onUpstreamEOF()
				return
			}
			if !errors.Is(err, net.ErrClosed) {
				c.onUpstreamError(err)
			}
			return
		}
	}
}

func (c *tcpConn) writerLoop(up net.Conn) {
	for {
		select {
		case <-c.done:
			return
		case data, ok := <-c.upCh:
			if !ok {
				// The app half-closed its side. smux has no half-close, so the
				// stream must be fully closed to propagate EOF to the server's
				// upstream copy loop. Any data the peer already queued after
				// this point is discarded (the reader loop only gets the local
				// close error), so apps should not half-close before reading
				// the full response.
				c.mu.Lock()
				c.upstreamClosed = true
				c.mu.Unlock()
				_ = up.Close()
				return
			}
			for len(data) > 0 {
				n, err := up.Write(data)
				if err != nil {
					c.onUpstreamError(err)
					return
				}
				if n <= 0 {
					c.onUpstreamError(errors.New("short write"))
					return
				}
				data = data[n:]
			}
		}
	}
}

func (c *tcpConn) enqueueOutbound(data []byte) error {
	for {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return net.ErrClosed
		}
		if len(c.pending)+len(data) <= maxPending {
			c.pending = append(c.pending, data...)
			c.flushLocked()
			finished := c.finished
			c.mu.Unlock()
			if finished {
				c.abort()
				return net.ErrClosed
			}
			return nil
		}
		c.mu.Unlock()
		select {
		case <-c.spaceCh:
		case <-c.done:
			return net.ErrClosed
		case <-c.e.ctx.Done():
			return c.e.ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (c *tcpConn) onUpstreamEOF() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if c.e.isClosed() {
		c.mu.Unlock()
		c.abort()
		return
	}
	c.upstreamEOF = true
	c.finPending = true
	c.flushLocked()
	finished := c.finished
	c.mu.Unlock()
	if finished {
		c.abort()
	}
}

func (c *tcpConn) onUpstreamError(err error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if c.e.isClosed() {
		c.mu.Unlock()
		c.abort()
		return
	}
	if !errors.Is(err, net.ErrClosed) {
		c.e.logf("vpn: tunnel stream ended: %v", err)
	}
	c.e.sendTCP(c.key.remote, c.key.local, c.key.remotePort, c.key.localPort,
		c.sndNxt, c.rcvNxt, tcpRST|tcpACK, 0, nil, nil)
	c.mu.Unlock()
	c.abort()
}

func (c *tcpConn) onSegment(seq, ack uint32, flags byte, window uint16, data []byte) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.lastActivity = time.Now()
	if flags&tcpRST != 0 {
		c.mu.Unlock()
		c.abort()
		return
	}
	if flags&tcpACK != 0 {
		c.peerWin = uint32(window)
		c.processAckLocked(ack)
	}
	if flags&tcpSYN != 0 {
		if !c.synAcked {
			c.sendSynAckLocked()
		}
		c.mu.Unlock()
		return
	}

	origSeq := seq
	origLen := uint32(len(data))
	if len(data) > 0 && c.synAcked {
		if seqLess(seq, c.rcvNxt) {
			overlap := int(c.rcvNxt - seq)
			if overlap >= len(data) {
				data = nil
			} else {
				data = data[overlap:]
				seq = c.rcvNxt
			}
		}
		if len(data) > 0 {
			if seq == c.rcvNxt && !c.upChDone && !c.closed {
				payload := make([]byte, len(data))
				copy(payload, data)
				select {
				case c.upCh <- payload:
					c.rcvNxt += uint32(len(data))
				default:
					// Client-to-upstream queue is full; leave rcvNxt unchanged
					// so the client retransmits while we apply backpressure.
				}
			}
			c.sendAckLocked()
		} else if origLen > 0 && flags&tcpFIN == 0 {
			c.sendAckLocked()
		}
	}

	if flags&tcpFIN != 0 {
		finSeq := origSeq + origLen
		if finSeq == c.rcvNxt {
			c.rcvNxt++
			c.clientFin = true
			if !c.upChDone {
				close(c.upCh)
				c.upChDone = true
			}
			c.sendAckLocked()
		} else {
			c.sendAckLocked()
		}
	}
	c.flushLocked()
	finished := c.finished
	c.mu.Unlock()
	if finished {
		c.abort()
	}
}

func (c *tcpConn) processAckLocked(ack uint32) {
	if seqLess(ack, c.sndUna) || seqGreater(ack, c.sndNxt) {
		c.flushLocked()
		return
	}
	if ack != c.sndUna {
		c.sndUna = ack
		kept := c.unacked[:0]
		for _, seg := range c.unacked {
			segEnd := seg.seq + seg.seqLen
			if !seqGreater(segEnd, ack) {
				if seg.flags&tcpSYN != 0 {
					c.synAcked = true
				}
				if seg.flags&tcpFIN != 0 {
					c.finAcked = true
				}
				continue
			}
			if seqLess(seg.seq, ack) && seg.flags&(tcpSYN|tcpFIN) == 0 {
				diff := int(ack - seg.seq)
				if diff <= len(seg.data) {
					seg.seq = ack
					seg.data = seg.data[diff:]
					seg.seqLen = uint32(len(seg.data))
				}
			}
			kept = append(kept, seg)
		}
		c.unacked = kept
		select {
		case c.spaceCh <- struct{}{}:
		default:
		}
	}
	c.flushLocked()
}

func (c *tcpConn) flushLocked() {
	if c.closed || !c.synAcked {
		return
	}
	for len(c.pending) > 0 {
		inFlight := int64(int32(c.sndNxt - c.sndUna))
		if inFlight < 0 {
			inFlight = 0
		}
		avail := int64(c.peerWin) - inFlight
		if avail <= 0 {
			break
		}
		n := len(c.pending)
		if n > c.mss {
			n = c.mss
		}
		if int64(n) > avail {
			n = int(avail)
		}
		if n <= 0 {
			break
		}
		chunk := make([]byte, n)
		copy(chunk, c.pending[:n])
		seg := &segment{
			seq:     c.sndNxt,
			seqLen:  uint32(n),
			data:    chunk,
			flags:   tcpPSH,
			sentAt:  time.Now(),
			retries: 0,
		}
		c.unacked = append(c.unacked, seg)
		c.sndNxt += uint32(n)
		c.pending = c.pending[n:]
		if len(c.pending) == 0 {
			c.pending = nil
		}
		c.sendSegmentLocked(seg, tcpACK|tcpPSH)
	}
	if len(c.pending) == 0 && c.finPending && !c.finSent {
		seg := &segment{
			seq:     c.sndNxt,
			seqLen:  1,
			flags:   tcpFIN,
			sentAt:  time.Now(),
			retries: 0,
		}
		c.unacked = append(c.unacked, seg)
		c.sndNxt++
		c.finSent = true
		c.sendSegmentLocked(seg, tcpACK|tcpFIN)
	}
	if len(c.pending) < maxPending {
		select {
		case c.spaceCh <- struct{}{}:
		default:
		}
	}
	if c.synAcked && c.clientFin && c.finAcked && len(c.pending) == 0 {
		c.finished = true
	}
}

func (c *tcpConn) sendSegmentLocked(seg *segment, flags byte) {
	var opts []byte
	if flags&tcpSYN != 0 {
		opts = mssOption(c.mss)
	}
	c.e.sendTCP(c.key.remote, c.key.local, c.key.remotePort, c.key.localPort,
		seg.seq, c.rcvNxt, flags, c.advWindow, opts, seg.data)
}

func (c *tcpConn) sendAckLocked() {
	c.e.sendTCP(c.key.remote, c.key.local, c.key.remotePort, c.key.localPort,
		c.sndNxt, c.rcvNxt, tcpACK, c.advWindow, nil, nil)
}

func (c *tcpConn) onTick(now time.Time) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	if now.Sub(c.lastActivity) > idleTimeout {
		c.mu.Unlock()
		c.abort()
		return
	}
	reset := false
	for _, seg := range c.unacked {
		shift := seg.retries
		if shift > 4 {
			shift = 4
		}
		rto := 500 * time.Millisecond << uint(shift)
		if rto > 8*time.Second {
			rto = 8 * time.Second
		}
		if now.Sub(seg.sentAt) < rto {
			continue
		}
		if seg.retries >= 8 {
			reset = true
			break
		}
		seg.retries++
		seg.sentAt = now
		c.sendSegmentLocked(seg, seg.flags|tcpACK)
	}
	if reset {
		c.e.sendTCP(c.key.remote, c.key.local, c.key.remotePort, c.key.localPort,
			c.sndNxt, c.rcvNxt, tcpRST|tcpACK, 0, nil, nil)
		c.mu.Unlock()
		c.abort()
		return
	}
	c.mu.Unlock()
}

func (c *tcpConn) abort() {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.closed = true
		up := c.upstream
		c.upstream = nil
		c.mu.Unlock()
		close(c.done)
		if up != nil {
			// Closing a smux stream can wait on its control-frame write path
			// when the tunnel is stalled. Never block the TUN reader, timer,
			// or shutdown path on it; track the close so Stop waits for it.
			if c.e.addWorkers(1) {
				go func() {
					defer c.e.wg.Done()
					_ = up.Close()
				}()
			} else {
				_ = up.Close()
			}
		}
		c.e.removeConn(c.key, c)
	})
}
