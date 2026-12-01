package inventory

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestForEachRunsAllWithinTheCap(t *testing.T) {
	lim := newLimiter(maxCalls)
	var running, most, done atomic.Int32
	err := forEach(context.Background(), 20, func(ctx context.Context, i int) error {
		return lim.do(ctx, func() error {
			now := running.Add(1)
			for {
				m := most.Load()
				if now <= m || most.CompareAndSwap(m, now) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			running.Add(-1)
			done.Add(1)
			return nil
		})
	})
	if err != nil || done.Load() != 20 {
		t.Fatalf("ran %d of 20, err %v", done.Load(), err)
	}
	if m := most.Load(); m > maxCalls || m < 2 {
		t.Errorf("at most %d ran at once, want 2 to %d", m, maxCalls)
	}
}

func TestForEachStopsOnError(t *testing.T) {
	lim := newLimiter(1) // one at a time, so the rest are still waiting
	boom := errors.New("boom")
	var ran atomic.Int32
	err := forEach(context.Background(), 10, func(ctx context.Context, i int) error {
		return lim.do(ctx, func() error {
			ran.Add(1)
			return boom
		})
	})
	if !errors.Is(err, boom) {
		t.Errorf("got %v, want boom", err)
	}
	if n := ran.Load(); n == 10 {
		t.Error("every call ran after the first error; want the rest canceled")
	}
}
