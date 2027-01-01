package protocol

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"example.com/dnstt-go/internal/scheduler"
)

const (
	packetQueueSize = 128
)

var errQueueFull = errors.New("DNS transport queue is full")

type dummyAddr struct{}

func (dummyAddr) Network() string { return "dummy" }
func (dummyAddr) String() string  { return "dummy" }

type exchangePacer interface {
	Wait(context.Context) error
	OnSuccess(time.Duration)
	OnFailure()
}

type fixedPacerAdapter struct {
	p *scheduler.Pacer
}

func (f fixedPacerAdapter) Wait(ctx context.Context) error { return f.p.Wait(ctx) }
func (f fixedPacerAdapter) OnSuccess(time.Duration)        {}
func (f fixedPacerAdapter) OnFailure()                     {}

type adaptivePacerAdapter struct {
	p *scheduler.AdaptivePacer
}

func (a adaptivePacerAdapter) Wait(ctx context.Context) error { return a.p.Wait(ctx) }
func (a adaptivePacerAdapter) OnSuccess(rtt time.Duration)    { a.p.OnSuccess(rtt) }
func (a adaptivePacerAdapter) OnFailure()                     { a.p.OnFailure() }

// packetConn implements net.PacketConn over a DNSExchanger. Upstream
// DNSPacketConn turns protocol packets into DNS wire queries and calls WriteTo;
// WriteTo enqueues the opaque wire query without blocking on the network, a
// bounded worker pool performs exchanges concurrently, and responses are
// returned from ReadFrom. This is the narrow seam that adds asynchronous
// transport, bounded concurrency, pacing, and metrics without changing any
// dnstt wire format.
type packetConn struct {
	exchanger DNSExchanger
	cfg       Config
	addr      dummyAddr

	ctx    context.Context
	cancel context.CancelFunc
	sendQ  chan []byte
	recvQ  chan []byte
	closed chan struct{}
	wg     sync.WaitGroup

	closeOnce sync.Once
	closing   atomic.Bool

	fixed    exchangePacer
	adaptive *scheduler.AdaptivePacer

	queriesQueued    atomic.Uint64
	queriesAttempted atomic.Uint64
	responses        atomic.Uint64
	exchangeErrors   atomic.Uint64
	timeouts         atomic.Uint64
	queueDropped     atomic.Uint64
	responseDropped  atomic.Uint64
	bytesQuery       atomic.Uint64
	bytesResponse    atomic.Uint64
	rttCount         atomic.Uint64
	rttNanos         atomic.Int64
	lastRTT          atomic.Int64
	inFlight         atomic.Int64
	maxInFlight      atomic.Int64
}

func newPacketConn(exchanger DNSExchanger, cfg Config) *packetConn {
	// The transport's lifetime is owned by the protocol Session (Close), not
	// by the dial context: a successful handshake must not cancel the
	// session's workers when the dial deadline is released. Cancellation
	// during the handshake closes the upstream DNSPacketConn, which calls
	// Close on this transport.
	ctx, cancel := context.WithCancel(context.Background())
	p := &packetConn{
		exchanger: exchanger,
		cfg:       cfg,
		ctx:       ctx,
		cancel:    cancel,
		sendQ:     make(chan []byte, packetQueueSize),
		recvQ:     make(chan []byte, packetQueueSize),
		closed:    make(chan struct{}),
	}
	if cfg.AdaptivePacing {
		maxInterval := cfg.MaxQueryInterval
		if maxInterval <= 0 {
			maxInterval = 2 * time.Second
			if cfg.QueryInterval*8 > maxInterval {
				maxInterval = cfg.QueryInterval * 8
			}
		}
		p.adaptive = scheduler.NewAdaptivePacer(scheduler.AdaptiveConfig{
			BaseInterval: cfg.QueryInterval,
			MaxInterval:  maxInterval,
		})
	} else if cfg.QueryInterval > 0 {
		p.fixed = fixedPacerAdapter{p: scheduler.NewPacer(cfg.QueryInterval)}
	}
	for i := 0; i < cfg.MaxOutstanding; i++ {
		p.wg.Add(1)
		go p.worker()
	}
	return p
}

func (p *packetConn) worker() {
	defer p.wg.Done()
	for {
		select {
		case <-p.ctx.Done():
			return
		case q := <-p.sendQ:
			if p.ctx.Err() != nil {
				return
			}
			p.process(q)
		}
	}
}

func (p *packetConn) process(query []byte) {
	if p.adaptive != nil {
		if err := p.adaptive.Wait(p.ctx); err != nil {
			return
		}
	} else if p.fixed != nil {
		if err := p.fixed.Wait(p.ctx); err != nil {
			return
		}
	}
	p.queriesAttempted.Add(1)
	cur := p.inFlight.Add(1)
	for {
		max := p.maxInFlight.Load()
		if cur <= max || p.maxInFlight.CompareAndSwap(max, cur) {
			break
		}
	}
	defer p.inFlight.Add(-1)

	timeout := p.cfg.QueryTimeout
	callCtx, cancel := context.WithTimeout(p.ctx, timeout)
	begin := time.Now()
	resp, err := p.exchanger.Exchange(callCtx, query)
	cancel()
	rtt := time.Since(begin)

	if err != nil {
		if p.ctx.Err() != nil {
			return
		}
		p.exchangeErrors.Add(1)
		var ne net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
			p.timeouts.Add(1)
		}
		if p.adaptive != nil {
			p.adaptive.OnFailure()
		} else if p.fixed != nil {
			p.fixed.OnFailure()
		}
		return
	}
	if len(resp) == 0 {
		p.exchangeErrors.Add(1)
		if p.adaptive != nil {
			p.adaptive.OnFailure()
		}
		return
	}
	if p.adaptive != nil {
		p.adaptive.OnSuccess(rtt)
	} else if p.fixed != nil {
		p.fixed.OnSuccess(rtt)
	}
	p.responses.Add(1)
	p.bytesQuery.Add(uint64(len(query)))
	p.bytesResponse.Add(uint64(len(resp)))
	p.rttCount.Add(1)
	p.rttNanos.Add(int64(rtt))
	p.lastRTT.Store(int64(rtt))

	select {
	case p.recvQ <- resp:
	default:
		p.responseDropped.Add(1)
	}
}

func (p *packetConn) ReadFrom(b []byte) (int, net.Addr, error) {
	select {
	case <-p.closed:
		return 0, p.addr, &net.OpError{Op: "read", Net: "dummy", Addr: p.addr, Err: net.ErrClosed}
	default:
	}
	select {
	case <-p.closed:
		return 0, p.addr, &net.OpError{Op: "read", Net: "dummy", Addr: p.addr, Err: net.ErrClosed}
	case resp := <-p.recvQ:
		n := copy(b, resp)
		return n, p.addr, nil
	}
}

func (p *packetConn) WriteTo(b []byte, addr net.Addr) (int, error) {
	if p.closing.Load() {
		return 0, &net.OpError{Op: "write", Net: "dummy", Addr: p.addr, Err: net.ErrClosed}
	}
	cp := make([]byte, len(b))
	copy(cp, b)
	select {
	case <-p.ctx.Done():
		return 0, &net.OpError{Op: "write", Net: "dummy", Addr: p.addr, Err: net.ErrClosed}
	case p.sendQ <- cp:
		p.queriesQueued.Add(1)
		return len(b), nil
	default:
		// Mirror upstream QueuePacketConn/drop semantics under
		// backpressure: never block or grow unbounded. KCP retransmits
		// dropped protocol packets; dropped polls are harmless.
		p.queueDropped.Add(1)
		return len(b), nil
	}
}

func (p *packetConn) Close() error {
	p.closeOnce.Do(func() {
		p.closing.Store(true)
		close(p.closed)
		p.cancel()
		p.wg.Wait()
	})
	return nil
}

func (p *packetConn) LocalAddr() net.Addr                { return p.addr }
func (p *packetConn) SetDeadline(t time.Time) error      { return nil }
func (p *packetConn) SetReadDeadline(t time.Time) error  { return nil }
func (p *packetConn) SetWriteDeadline(t time.Time) error { return nil }

func (p *packetConn) stats() Stats {
	s := Stats{
		QueriesQueued:     p.queriesQueued.Load(),
		QueriesAttempted:  p.queriesAttempted.Load(),
		ResponsesReceived: p.responses.Load(),
		ExchangeErrors:    p.exchangeErrors.Load(),
		Timeouts:          p.timeouts.Load(),
		QueueDropped:      p.queueDropped.Load(),
		ResponseDropped:   p.responseDropped.Load(),
		BytesQuery:        p.bytesQuery.Load(),
		BytesResponse:     p.bytesResponse.Load(),
		LastRTT:           time.Duration(p.lastRTT.Load()),
		MaxInFlight:       p.maxInFlight.Load(),
	}
	if n := p.rttCount.Load(); n > 0 {
		s.AvgRTT = time.Duration(p.rttNanos.Load() / int64(n))
	}
	if p.adaptive != nil {
		s.PacerInterval = p.adaptive.Interval()
	}
	return s
}

var _ net.PacketConn = (*packetConn)(nil)

func (p *packetConn) String() string {
	return fmt.Sprintf("dnstt-packetconn(%d workers)", p.cfg.MaxOutstanding)
}
