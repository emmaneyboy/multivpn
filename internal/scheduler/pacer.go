// Package scheduler contains client-side scheduling primitives. These do not
// change dnstt protocol semantics and must remain bounded.
package scheduler

import (
	"context"
	"errors"
	"sync"
	"time"
)

type Pacer struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

func NewPacer(interval time.Duration) *Pacer {
	return &Pacer{interval: interval}
}

// Wait applies simple fixed-interval pacing. This is deliberately not called
// BBR: a real delivery-rate controller requires protocol-level feedback.
func (p *Pacer) Wait(ctx context.Context) error {
	p.mu.Lock()
	now := time.Now()
	when := p.next
	if when.Before(now) {
		when = now
	}
	p.next = when.Add(p.interval)
	p.mu.Unlock()

	timer := time.NewTimer(time.Until(when))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type Task func(context.Context) error

type Queue struct {
	sem chan struct{}
}

func NewQueue(maxConcurrent int) (*Queue, error) {
	if maxConcurrent < 1 {
		return nil, errors.New("maxConcurrent must be positive")
	}
	return &Queue{sem: make(chan struct{}, maxConcurrent)}, nil
}

func (q *Queue) Run(ctx context.Context, task Task) error {
	select {
	case q.sem <- struct{}{}:
		defer func() { <-q.sem }()
	case <-ctx.Done():
		return ctx.Err()
	}
	return task(ctx)
}
