package inventory

import (
	"context"
	"sync"
)

// maxCalls is how many AWS calls may run at the same time. It keeps a big
// account well under the AWS rate limits, which every tool using the account
// shares.
const maxCalls = 5

// limiter lets at most a fixed number of calls run at once.
type limiter chan struct{}

func newLimiter(n int) limiter { return make(limiter, n) }

// do waits for a free slot, runs call, and frees the slot. If ctx ends while
// waiting, call does not run.
func (l limiter) do(ctx context.Context, call func() error) error {
	select {
	case l <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-l }()
	return call()
}

// forEach runs fn for 0..n-1 at the same time and waits for all of them. It
// returns the first error. After an error, the ctx given to the others is
// canceled, so they stop early.
func forEach(ctx context.Context, n int, fn func(ctx context.Context, i int) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
	)
	for i := range n {
		wg.Go(func() {
			if err := fn(ctx, i); err != nil {
				once.Do(func() {
					firstErr = err
					cancel()
				})
			}
		})
	}
	wg.Wait()
	return firstErr
}
