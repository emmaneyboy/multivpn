package dns

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPoolFailover(t *testing.T) {
	calls := 0
	p := NewPool([]Resolver{{Address: "bad"}, {Address: "good"}}, func(_ context.Context, addr string, q []byte) ([]byte, error) {
		calls++
		if addr == "bad" {
			return nil, errors.New("simulated failure")
		}
		return append([]byte(nil), q...), nil
	})
	got, err := p.Exchange(context.Background(), []byte{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls=%d, want 2", calls)
	}
	if len(got) != 3 || got[0] != 1 {
		t.Fatalf("unexpected response: %v", got)
	}
	if h := p.Snapshot()["bad"]; h.Failures != 1 || h.ConsecutiveErr != 1 || h.CooldownUntil.IsZero() {
		t.Fatalf("bad health=%+v", h)
	}
	if h := p.Snapshot()["good"]; h.Successes != 1 || h.ConsecutiveErr != 0 || h.SuccessRate() != 1 {
		t.Fatalf("good health=%+v", h)
	}
}

func TestPoolEmptyAndClosed(t *testing.T) {
	p := NewPool(nil, func(context.Context, string, []byte) ([]byte, error) { return nil, nil })
	if _, err := p.Exchange(context.Background(), []byte{1}); !errors.Is(err, ErrNoResolvers) {
		t.Fatalf("err=%v want ErrNoResolvers", err)
	}
	p = NewPool([]Resolver{{Address: "a"}}, func(context.Context, string, []byte) ([]byte, error) { return []byte{1}, nil })
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exchange(context.Background(), []byte{1}); !errors.Is(err, ErrPoolClosed) {
		t.Fatalf("err=%v want ErrPoolClosed", err)
	}
	if err := p.AddResolver(Resolver{Address: "b"}); !errors.Is(err, ErrPoolClosed) {
		t.Fatalf("add err=%v want ErrPoolClosed", err)
	}
}

func TestPoolCooldownSkipsAndRecovers(t *testing.T) {
	var badCalls, goodCalls atomic.Int32
	var badUp atomic.Bool
	p := NewPoolWithOptions([]Resolver{{Address: "bad"}, {Address: "good"}}, func(_ context.Context, addr string, q []byte) ([]byte, error) {
		if addr == "bad" {
			badCalls.Add(1)
			if !badUp.Load() {
				return nil, errors.New("bad down")
			}
			return []byte{3}, nil
		}
		goodCalls.Add(1)
		return []byte{1}, nil
	}, PoolOptions{BaseCooldown: 40 * time.Millisecond, MaxCooldown: 200 * time.Millisecond})

	// First exchange tries bad (fails), then good (succeeds).
	if _, err := p.Exchange(context.Background(), []byte{1}); err != nil {
		t.Fatal(err)
	}
	if badCalls.Load() != 1 || goodCalls.Load() != 1 {
		t.Fatalf("calls bad=%d good=%d", badCalls.Load(), goodCalls.Load())
	}
	// Second exchange starts at good and skips cooling bad.
	if _, err := p.Exchange(context.Background(), []byte{1}); err != nil {
		t.Fatal(err)
	}
	if badCalls.Load() != 1 || goodCalls.Load() != 2 {
		t.Fatalf("during cooldown calls bad=%d good=%d", badCalls.Load(), goodCalls.Load())
	}
	// After cooldown expiry bad is eligible again (rotation start is 0 on
	// the third call) and its success restores it.
	time.Sleep(60 * time.Millisecond)
	badUp.Store(true)
	if _, err := p.Exchange(context.Background(), []byte{1}); err != nil {
		t.Fatal(err)
	}
	if badCalls.Load() != 2 {
		t.Fatalf("recovered resolver was not probed: badCalls=%d", badCalls.Load())
	}
	h := p.Snapshot()["bad"]
	if h.ConsecutiveErr != 0 || h.Successes != 1 || !h.CooldownUntil.IsZero() {
		t.Fatalf("bad health after recovery=%+v", h)
	}
}

func TestPoolExponentialBackoffCapped(t *testing.T) {
	var calls int
	p := NewPoolWithOptions([]Resolver{{Address: "r"}}, func(context.Context, string, []byte) ([]byte, error) {
		calls++
		return nil, context.DeadlineExceeded
	}, PoolOptions{BaseCooldown: 10 * time.Millisecond, MaxCooldown: 35 * time.Millisecond, FailureThreshold: 1})
	var last time.Duration
	for i := 1; i <= 5; i++ {
		before := time.Now()
		if _, err := p.Exchange(context.Background(), []byte{1}); err == nil {
			t.Fatal("expected failure")
		}
		h := p.Snapshot()["r"]
		if h.Failures != i {
			t.Fatalf("failures=%d want %d", h.Failures, i)
		}
		if h.Timeouts != i {
			t.Fatalf("timeouts=%d want %d", h.Timeouts, i)
		}
		cd := h.CooldownUntil.Sub(before)
		if cd <= 0 {
			t.Fatalf("cooldown not set: %v", cd)
		}
		if cd+time.Millisecond < last && h.ConsecutiveErr > 1 {
			// Allow tiny clock/scheduling granularity between before and
			// recordFailure's time.Now(), while ensuring backoff does not
			// shrink.
			t.Fatalf("cooldown shrank: %v -> %v", last, cd)
		}
		if cd > 60*time.Millisecond {
			t.Fatalf("cooldown %v exceeds cap", cd)
		}
		last = cd
	}
	if calls != 5 {
		t.Fatalf("expected all-cooling probe to call resolver each time, calls=%d", calls)
	}
}

func TestPoolAllCoolingProbesSingleResolver(t *testing.T) {
	var calls atomic.Int32
	p := NewPoolWithOptions([]Resolver{{Address: "a"}, {Address: "b"}}, func(_ context.Context, addr string, q []byte) ([]byte, error) {
		calls.Add(1)
		return nil, errors.New("down")
	}, PoolOptions{BaseCooldown: time.Hour, MaxCooldown: time.Hour})
	if _, err := p.Exchange(context.Background(), []byte{1}); err == nil {
		t.Fatal("expected failure")
	}
	if calls.Load() != 2 {
		t.Fatalf("first exchange calls=%d want 2", calls.Load())
	}
	before := calls.Load()
	if _, err := p.Exchange(context.Background(), []byte{1}); err == nil {
		t.Fatal("expected failure")
	}
	if got := calls.Load() - before; got != 1 {
		t.Fatalf("all-cooling exchange made %d calls, want single probe", got)
	}
}

func TestPoolParentCancellationDoesNotPenalize(t *testing.T) {
	var calls atomic.Int32
	p := NewPool([]Resolver{{Address: "r"}}, func(ctx context.Context, addr string, q []byte) ([]byte, error) {
		calls.Add(1)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	if _, err := p.Exchange(ctx, []byte{1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
	if h := p.Snapshot()["r"]; h.Failures != 0 || h.Timeouts != 0 {
		t.Fatalf("parent cancellation penalized resolver: %+v", h)
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d want 1", calls.Load())
	}
	// Already cancelled context returns immediately.
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, err := p.Exchange(ctx2, []byte{1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
}

func TestPoolResolverTimeoutCountsTimeoutAndFailsOver(t *testing.T) {
	p := NewPoolWithOptions([]Resolver{
		{Address: "slow", Timeout: 20 * time.Millisecond},
		{Address: "fast"},
	}, func(ctx context.Context, addr string, q []byte) ([]byte, error) {
		if addr == "slow" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return []byte{9}, nil
	}, PoolOptions{BaseCooldown: time.Minute})
	resp, err := p.Exchange(context.Background(), []byte{1})
	if err != nil || len(resp) != 1 || resp[0] != 9 {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	h := p.Snapshot()["slow"]
	if h.Timeouts != 1 || h.Failures != 1 {
		t.Fatalf("slow health=%+v", h)
	}
}

func TestPoolEmptyResponseTreatedAsFailure(t *testing.T) {
	p := NewPool([]Resolver{{Address: "r"}}, func(context.Context, string, []byte) ([]byte, error) {
		return nil, nil
	})
	if _, err := p.Exchange(context.Background(), []byte{1}); err == nil {
		t.Fatal("expected error for empty response")
	}
	if h := p.Snapshot()["r"]; h.Failures != 1 {
		t.Fatalf("health=%+v", h)
	}
}

func TestPoolAddRemoveAndHealth(t *testing.T) {
	p := NewPool([]Resolver{{Address: "a"}}, func(_ context.Context, addr string, q []byte) ([]byte, error) {
		if addr == "a" {
			return nil, errors.New("fail")
		}
		return []byte{2}, nil
	})
	if _, err := p.Exchange(context.Background(), []byte{1}); err == nil {
		t.Fatal("expected failure")
	}
	if err := p.AddResolver(Resolver{Address: "a"}); err == nil {
		t.Fatal("duplicate resolver should be rejected")
	}
	if err := p.AddResolver(Resolver{Address: "b"}); err != nil {
		t.Fatal(err)
	}
	if !p.RemoveResolver("a") {
		t.Fatal("expected remove a")
	}
	if p.RemoveResolver("missing") {
		t.Fatal("removing missing should be false")
	}
	resp, err := p.Exchange(context.Background(), []byte{1})
	if err != nil || resp[0] != 2 {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	if len(p.Resolvers()) != 1 {
		t.Fatalf("resolvers=%v", p.Resolvers())
	}
	p.ResetHealth()
	if _, ok := p.Snapshot()["b"]; ok {
		t.Fatal("health should be reset")
	}
}

func TestPoolCustomExchangeTimeoutIsPerResolver(t *testing.T) {
	var mu sync.Mutex
	var order []string
	p := NewPool([]Resolver{
		{Address: "first", Timeout: 15 * time.Millisecond},
		{Address: "second", Timeout: 50 * time.Millisecond},
	}, func(ctx context.Context, addr string, q []byte) ([]byte, error) {
		mu.Lock()
		order = append(order, addr)
		mu.Unlock()
		if addr == "first" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return []byte{7}, nil
	})
	start := time.Now()
	resp, err := p.Exchange(context.Background(), []byte{1})
	if err != nil || resp[0] != 7 {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("failover too slow: %v", time.Since(start))
	}
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 2 || order[0] != "first" || order[1] != "second" {
		t.Fatalf("order=%v", order)
	}
}

func TestIsTimeoutError(t *testing.T) {
	if !isTimeoutError(context.DeadlineExceeded) {
		t.Fatal("deadline should be timeout")
	}
	if isTimeoutError(context.Canceled) || isTimeoutError(errors.New("x")) {
		t.Fatal("unexpected timeout classification")
	}
	var opErr = &net.OpError{Op: "read", Err: context.DeadlineExceeded}
	_ = opErr
}
