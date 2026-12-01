// Package cache keeps AWS answers for a few seconds, so moving between
// screens is quick and does not call AWS again for the same thing.
//
// Only answers that worked are kept. An error is never kept, so after a fix
// (like running aws sso login) the next try calls AWS again.
package cache

import (
	"context"
	"sync"
	"time"
)

// TTL is how long an answer is kept.
const TTL = 10 * time.Second

// freshKey marks a context that must skip the cache.
type freshKey struct{}

// Fresh returns a context that makes Get call AWS again, even when it has a
// kept answer. The new answer is kept. The r (refresh) key uses it.
func Fresh(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshKey{}, true)
}

// isFresh reports whether ctx came from Fresh.
func isFresh(ctx context.Context) bool {
	fresh, _ := ctx.Value(freshKey{}).(bool)
	return fresh
}

// entry is one kept answer.
type entry[V any] struct {
	value V
	at    time.Time
}

// Cache keeps answers by key for ttl. It is safe to use from many
// goroutines.
type Cache[K comparable, V any] struct {
	ttl  time.Duration
	now  func() time.Time // time.Now; tests set their own clock
	mu   sync.Mutex
	kept map[K]entry[V]
}

// New makes an empty cache that keeps answers for ttl.
func New[K comparable, V any](ttl time.Duration) *Cache[K, V] {
	return &Cache[K, V]{ttl: ttl, now: time.Now, kept: map[K]entry[V]{}}
}

// Get returns the kept answer for key if it is younger than the ttl.
// Otherwise it calls load, keeps the answer if there was no error, and
// returns it. load runs without the lock held, so a slow call does not
// block other keys.
func (c *Cache[K, V]) Get(ctx context.Context, key K, load func(context.Context) (V, error)) (V, error) {
	if !isFresh(ctx) {
		c.mu.Lock()
		e, ok := c.kept[key]
		c.mu.Unlock()
		if ok && c.now().Sub(e.at) < c.ttl {
			return e.value, nil
		}
	}
	v, err := load(ctx)
	if err != nil {
		return v, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	// Drop old answers, so the map does not grow forever.
	for k, e := range c.kept {
		if now.Sub(e.at) >= c.ttl {
			delete(c.kept, k)
		}
	}
	c.kept[key] = entry[V]{value: v, at: now}
	return v, nil
}
