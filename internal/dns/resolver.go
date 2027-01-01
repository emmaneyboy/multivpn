// Package dns provides resolver selection and health tracking. It transports
// opaque DNS wire messages and deliberately does not implement dnstt encoding.
package dns

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"sort"
	"sync"
	"time"
)

var (
	ErrNoResolvers = errors.New("no DNS resolvers configured")
	ErrPoolClosed  = errors.New("DNS resolver pool is closed")
)

type ExchangeFunc func(context.Context, string, []byte) ([]byte, error)

// Resolver describes one recursive (or direct authoritative) DNS resolver.
// Address may be "host:port", an IP address (default port 53), or a URL with
// an explicit scheme ("udp://", "tcp://", "tls://", "https://").
type Resolver struct {
	Address string
	Timeout time.Duration
	// Transport overrides scheme inference when non-empty: "udp" (with TCP
	// fallback on truncation), "tcp", "tls"/"dot", or "https"/"doh".
	Transport string
}

// Health is the observed health of one resolver.
type Health struct {
	Failures       int
	Successes      int
	Timeouts       int
	LastSuccess    time.Time
	LastFailure    time.Time
	LastRTT        time.Duration
	AvgRTT         time.Duration
	ConsecutiveErr int
	CooldownUntil  time.Time
}

// SuccessRate returns Successes / (Successes + Failures), or 0 when no
// resolver attempts have been recorded.
func (h Health) SuccessRate() float64 {
	total := h.Successes + h.Failures
	if total == 0 {
		return 0
	}
	return float64(h.Successes) / float64(total)
}

// PoolOptions configures resolver failover backoff. Zero values select
// defaults.
type PoolOptions struct {
	// BaseCooldown is the first cooldown after repeated failures reach
	// FailureThreshold. Default 500ms.
	BaseCooldown time.Duration
	// MaxCooldown caps exponential backoff. Default 30s.
	MaxCooldown time.Duration
	// FailureThreshold is the consecutive failure count that starts
	// cooldown. Default 1.
	FailureThreshold int
	// TLSConfig optionally configures DoT/DoH certificate verification
	// (for example a private CA). Nil uses system roots.
	TLSConfig *tls.Config
}

func defaultPoolOptions(o PoolOptions) PoolOptions {
	if o.BaseCooldown <= 0 {
		o.BaseCooldown = 500 * time.Millisecond
	}
	if o.MaxCooldown <= 0 {
		o.MaxCooldown = 30 * time.Second
	}
	if o.MaxCooldown < o.BaseCooldown {
		o.MaxCooldown = o.BaseCooldown
	}
	if o.FailureThreshold <= 0 {
		o.FailureThreshold = 1
	}
	return o
}

// Pool performs sequential resolver failover with per-resolver health tracking
// and cooldown. It never sends a query to more than one resolver at a time, so
// it does not introduce protocol-level multipath. When no custom ExchangeFunc
// is supplied, it uses the managed standard DNS transports in transport.go.
type Pool struct {
	mu        sync.RWMutex
	resolvers []Resolver
	health    map[string]Health
	exchange  ExchangeFunc
	managed   *managedExchange
	next      int
	opts      PoolOptions
	closed    bool
}

// NewPool creates a resolver pool. If exchange is nil, standard DNS transports
// (UDP with TCP fallback, TCP, DoT, DoH) are used based on each resolver's
// address/transport. A non-nil exchange is used for every resolver, primarily
// for deterministic tests or custom transports.
func NewPool(resolvers []Resolver, exchange ExchangeFunc) *Pool {
	return NewPoolWithOptions(resolvers, exchange, PoolOptions{})
}

// NewPoolWithOptions is NewPool with explicit failover backoff settings.
func NewPoolWithOptions(resolvers []Resolver, exchange ExchangeFunc, opts PoolOptions) *Pool {
	cp := append([]Resolver(nil), resolvers...)
	p := &Pool{
		resolvers: cp,
		health:    make(map[string]Health),
		exchange:  exchange,
		opts:      defaultPoolOptions(opts),
	}
	if exchange == nil {
		p.managed = newManagedExchange(p.opts.TLSConfig)
	}
	return p
}

type candidate struct {
	r     Resolver
	order int
}

// Exchange tries resolvers in rotating order. This is sequential failover,
// not simultaneous multipath. The opaque DNS wire query and response are
// passed through unchanged.
func (p *Pool) Exchange(ctx context.Context, query []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, ErrPoolClosed
	}
	n := len(p.resolvers)
	if n == 0 {
		p.mu.Unlock()
		return nil, ErrNoResolvers
	}
	start := p.next % n
	p.next = (p.next + 1) % n
	now := time.Now()
	var ready, cooling []candidate
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		r := p.resolvers[idx]
		h := p.health[r.Address]
		c := candidate{r: r, order: i}
		if h.CooldownUntil.IsZero() || !now.Before(h.CooldownUntil) {
			ready = append(ready, c)
		} else {
			cooling = append(cooling, c)
		}
	}
	var order []candidate
	if len(ready) > 0 {
		order = ready
	} else {
		// All resolvers are cooling down. Probe the one whose cooldown
		// expires first (or has been expired longest) so the pool does
		// not fail permanently and recovers as soon as any resolver is
		// eligible.
		sort.SliceStable(cooling, func(i, j int) bool {
			hi := p.health[cooling[i].r.Address]
			hj := p.health[cooling[j].r.Address]
			if hi.CooldownUntil.Equal(hj.CooldownUntil) {
				return cooling[i].order < cooling[j].order
			}
			return hi.CooldownUntil.Before(hj.CooldownUntil)
		})
		if len(cooling) > 0 {
			order = cooling[:1]
		}
	}
	p.mu.Unlock()

	var last error
	for _, c := range order {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r := c.r
		timeout := r.Timeout
		if timeout <= 0 {
			timeout = defaultTimeout
		}
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		begin := time.Now()
		var resp []byte
		var err error
		if p.exchange != nil {
			resp, err = p.exchange(callCtx, r.Address, query)
		} else if p.managed != nil {
			resp, err = p.managed.exchange(callCtx, r, query)
		} else {
			err = errors.New("DNS exchange function is not configured")
		}
		cancel()
		elapsed := time.Since(begin)

		if err == nil && len(resp) == 0 {
			err = errors.New("empty DNS response")
		}
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			p.recordFailure(r.Address, err, elapsed)
			last = err
			continue
		}
		p.recordSuccess(r.Address, elapsed)
		return resp, nil
	}
	if last == nil {
		last = errors.New("all DNS resolvers failed")
	}
	return nil, last
}

func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func (p *Pool) recordFailure(address string, err error, elapsed time.Duration) {
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.health[address]
	h.Failures++
	h.ConsecutiveErr++
	h.LastFailure = now
	if isTimeoutError(err) {
		h.Timeouts++
	}
	if h.ConsecutiveErr >= p.opts.FailureThreshold {
		exp := h.ConsecutiveErr - p.opts.FailureThreshold
		if exp > 30 {
			exp = 30
		}
		cd := p.opts.BaseCooldown
		for i := 0; i < exp && cd < p.opts.MaxCooldown; i++ {
			cd *= 2
		}
		if cd > p.opts.MaxCooldown {
			cd = p.opts.MaxCooldown
		}
		h.CooldownUntil = now.Add(cd)
	}
	p.health[address] = h
}

func (p *Pool) recordSuccess(address string, elapsed time.Duration) {
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.health[address]
	h.Successes++
	h.LastSuccess = now
	h.LastRTT = elapsed
	if h.AvgRTT == 0 {
		h.AvgRTT = elapsed
	} else {
		h.AvgRTT = (h.AvgRTT*7 + elapsed) / 8
	}
	h.ConsecutiveErr = 0
	h.CooldownUntil = time.Time{}
	p.health[address] = h
}

// Snapshot returns a copy of all resolver health records.
func (p *Pool) Snapshot() map[string]Health {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make(map[string]Health, len(p.health))
	for k, v := range p.health {
		out[k] = v
	}
	return out
}

// Resolvers returns a copy of the configured resolver list.
func (p *Pool) Resolvers() []Resolver {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]Resolver(nil), p.resolvers...)
}

// AddResolver adds a resolver to a live pool. Duplicate addresses are
// rejected. The resolver's transport is validated before insertion.
func (p *Pool) AddResolver(r Resolver) error {
	if _, _, err := NormalizeResolver(r); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return ErrPoolClosed
	}
	for _, existing := range p.resolvers {
		if existing.Address == r.Address && existing.Transport == r.Transport {
			return errors.New("resolver already configured: " + r.Address)
		}
	}
	p.resolvers = append(p.resolvers, r)
	return nil
}

// RemoveResolver removes a resolver by address from a live pool, returning
// true if at least one entry was removed.
func (p *Pool) RemoveResolver(address string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	kept := p.resolvers[:0]
	removed := false
	for _, r := range p.resolvers {
		if r.Address == address {
			removed = true
			delete(p.health, r.Address)
			continue
		}
		kept = append(kept, r)
	}
	p.resolvers = kept
	if p.next >= len(p.resolvers) {
		p.next = 0
	}
	return removed
}

// ResetHealth clears all health state and cooldowns.
func (p *Pool) ResetHealth() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.health = make(map[string]Health)
}

// Close releases managed transport resources such as persistent UDP sockets
// and TLS connections. Pending exchanges fail with context cancellation.
func (p *Pool) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	managed := p.managed
	p.mu.Unlock()
	if managed != nil {
		managed.close()
	}
	return nil
}
