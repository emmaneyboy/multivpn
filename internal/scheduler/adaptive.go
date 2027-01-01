package scheduler

import (
	"context"
	"sync"
	"time"
)

// AdaptiveConfig controls an AIMD-style query pacer. It is an optional client
// side pacing aid, not a congestion-control claim about the dnstt protocol.
type AdaptiveConfig struct {
	// MinInterval is the fastest allowed spacing between queries.
	MinInterval time.Duration
	// BaseInterval is the initial spacing and the target after recovery.
	BaseInterval time.Duration
	// MaxInterval caps backoff after failures.
	MaxInterval time.Duration
}

// AdaptivePacer spaces queries and adjusts the interval using an additive
// decrease / multiplicative increase style policy: failures double the
// interval up to MaxInterval and successes decay it back toward BaseInterval.
// It does not modify dnstt packets, polling, or KCP retransmission semantics.
type AdaptivePacer struct {
	mu       sync.Mutex
	min      time.Duration
	base     time.Duration
	max      time.Duration
	interval time.Duration
	next     time.Time
	lastRTT  time.Duration
	failures uint64
	success  uint64
}

// NewAdaptivePacer creates a pacer. Zero/negative values are clamped to sane
// defaults (min 0, base 5ms, max max(2s, base*8)).
func NewAdaptivePacer(cfg AdaptiveConfig) *AdaptivePacer {
	if cfg.MinInterval < 0 {
		cfg.MinInterval = 0
	}
	if cfg.BaseInterval <= 0 {
		cfg.BaseInterval = 5 * time.Millisecond
	}
	if cfg.BaseInterval < cfg.MinInterval {
		cfg.BaseInterval = cfg.MinInterval
	}
	if cfg.MaxInterval <= 0 {
		cfg.MaxInterval = 2 * time.Second
		if m := cfg.BaseInterval * 8; m > cfg.MaxInterval {
			cfg.MaxInterval = m
		}
	}
	if cfg.MaxInterval < cfg.BaseInterval {
		cfg.MaxInterval = cfg.BaseInterval
	}
	return &AdaptivePacer{
		min:      cfg.MinInterval,
		base:     cfg.BaseInterval,
		max:      cfg.MaxInterval,
		interval: cfg.BaseInterval,
	}
}

// Wait blocks until the pacer permits the next query or ctx is cancelled.
func (p *AdaptivePacer) Wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	now := time.Now()
	interval := p.interval
	when := p.next
	if when.Before(now) {
		when = now
	}
	p.next = when.Add(interval)
	p.mu.Unlock()

	if !when.After(now) || interval <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Until(when))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// OnSuccess records a successful exchange with the observed RTT and reduces
// pacing delay toward BaseInterval.
func (p *AdaptivePacer) OnSuccess(rtt time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.success++
	p.lastRTT = rtt
	if p.interval > p.base {
		step := p.interval / 8
		if step < time.Millisecond {
			step = time.Millisecond
		}
		if p.interval-step < p.base {
			p.interval = p.base
		} else {
			p.interval -= step
		}
	}
	if p.interval < p.min {
		p.interval = p.min
	}
}

// OnFailure records an exchange failure and doubles the pacing interval up to
// MaxInterval.
func (p *AdaptivePacer) OnFailure() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failures++
	next := p.interval * 2
	if p.interval == 0 {
		next = p.base
	}
	if next > p.max {
		next = p.max
	}
	if next < p.base {
		next = p.base
	}
	p.interval = next
}

// Interval returns the current pacing interval.
func (p *AdaptivePacer) Interval() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.interval
}

// Snapshot returns the current interval, last RTT, and counters.
func (p *AdaptivePacer) Snapshot() (interval, lastRTT time.Duration, successes, failures uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.interval, p.lastRTT, p.success, p.failures
}
