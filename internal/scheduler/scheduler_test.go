package scheduler

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPacerWaitAndCancel(t *testing.T) {
	p := NewPacer(30 * time.Millisecond)
	start := time.Now()
	if err := p.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 20*time.Millisecond {
		t.Fatalf("pacer did not space calls: %v", elapsed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
}

func TestQueueBoundedConcurrency(t *testing.T) {
	if _, err := NewQueue(0); err == nil {
		t.Fatal("expected error for non-positive concurrency")
	}
	q, err := NewQueue(3)
	if err != nil {
		t.Fatal(err)
	}
	var cur, max atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = q.Run(context.Background(), func(ctx context.Context) error {
				n := cur.Add(1)
				for {
					m := max.Load()
					if n <= m || max.CompareAndSwap(m, n) {
						break
					}
				}
				time.Sleep(5 * time.Millisecond)
				cur.Add(-1)
				return nil
			})
		}()
	}
	wg.Wait()
	if max.Load() > 3 {
		t.Fatalf("max concurrency=%d want <=3", max.Load())
	}
	if max.Load() < 2 {
		t.Fatalf("expected some parallelism, max=%d", max.Load())
	}

	// Cancellation while waiting for a slot.
	q1, _ := NewQueue(1)
	block := make(chan struct{})
	started := make(chan struct{})
	go func() {
		_ = q1.Run(context.Background(), func(context.Context) error {
			close(started)
			<-block
			return nil
		})
	}()
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := q1.Run(ctx, func(context.Context) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
	close(block)
}

func TestAdaptivePacerBackoffAndRecovery(t *testing.T) {
	p := NewAdaptivePacer(AdaptiveConfig{BaseInterval: 10 * time.Millisecond, MaxInterval: 40 * time.Millisecond})
	if got := p.Interval(); got != 10*time.Millisecond {
		t.Fatalf("initial interval=%v", got)
	}
	p.OnFailure()
	if got := p.Interval(); got != 20*time.Millisecond {
		t.Fatalf("after 1 failure=%v want 20ms", got)
	}
	p.OnFailure()
	if got := p.Interval(); got != 40*time.Millisecond {
		t.Fatalf("after 2 failures=%v want 40ms", got)
	}
	p.OnFailure()
	if got := p.Interval(); got != 40*time.Millisecond {
		t.Fatalf("cap failed: %v", got)
	}
	for i := 0; i < 100; i++ {
		p.OnSuccess(time.Millisecond)
	}
	if got := p.Interval(); got != 10*time.Millisecond {
		t.Fatalf("did not recover to base: %v", got)
	}
	if got := p.Interval(); got < 0 {
		t.Fatalf("negative interval")
	}
	_, lastRTT, successes, failures := p.Snapshot()
	if lastRTT != time.Millisecond || successes != 100 || failures != 3 {
		t.Fatalf("snapshot rtt=%v successes=%d failures=%d", lastRTT, successes, failures)
	}
}

func TestAdaptivePacerDefaultsAndWait(t *testing.T) {
	p := NewAdaptivePacer(AdaptiveConfig{})
	if p.Interval() <= 0 {
		t.Fatal("default interval should be positive")
	}
	p.OnFailure()
	p.OnFailure()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}

	p2 := NewAdaptivePacer(AdaptiveConfig{BaseInterval: 25 * time.Millisecond})
	start := time.Now()
	if err := p2.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := p2.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 15*time.Millisecond {
		t.Fatalf("adaptive pacer did not space calls: %v", elapsed)
	}
}

func TestAdaptivePacerConcurrent(t *testing.T) {
	p := NewAdaptivePacer(AdaptiveConfig{BaseInterval: time.Millisecond, MaxInterval: 10 * time.Millisecond})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if (i+j)%7 == 0 {
					p.OnFailure()
				} else {
					p.OnSuccess(time.Duration(j) * time.Microsecond)
				}
				_ = p.Wait(context.Background())
			}
		}(i)
	}
	wg.Wait()
	if got := p.Interval(); got < time.Millisecond || got > 10*time.Millisecond {
		t.Fatalf("interval out of bounds: %v", got)
	}
}

func BenchmarkPacer(b *testing.B) {
	p := NewPacer(time.Nanosecond)
	for i := 0; i < b.N; i++ {
		if err := p.Wait(context.Background()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAdaptivePacer(b *testing.B) {
	p := NewAdaptivePacer(AdaptiveConfig{BaseInterval: time.Nanosecond, MaxInterval: 2 * time.Millisecond})
	for i := 0; i < b.N; i++ {
		p.OnSuccess(time.Microsecond)
		if err := p.Wait(context.Background()); err != nil {
			b.Fatal(err)
		}
	}
}
