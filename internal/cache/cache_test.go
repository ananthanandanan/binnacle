package cache

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// clock is a fake time that only moves when a test moves it.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTest() (*Cache[string, int], *clock, *int) {
	c := New[string, int](TTL)
	clk := &clock{t: time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)}
	c.now = clk.now
	calls := new(int)
	return c, clk, calls
}

func TestKeepsAnswer(t *testing.T) {
	c, clk, calls := newTest()
	load := func(context.Context) (int, error) { *calls++; return *calls, nil }
	ctx := context.Background()

	a, _ := c.Get(ctx, "k", load)
	clk.t = clk.t.Add(TTL - time.Second)
	b, _ := c.Get(ctx, "k", load)
	if a != 1 || b != 1 || *calls != 1 {
		t.Fatalf("got %d then %d after %d calls; want the kept answer and 1 call", a, b, *calls)
	}
	clk.t = clk.t.Add(time.Second) // now TTL old
	if v, _ := c.Get(ctx, "k", load); v != 2 {
		t.Errorf("an old answer was used: got %d", v)
	}
}

func TestKeysAreApart(t *testing.T) {
	c, _, calls := newTest()
	load := func(context.Context) (int, error) { *calls++; return *calls, nil }
	c.Get(context.Background(), "a", load)
	if v, _ := c.Get(context.Background(), "b", load); v != 2 {
		t.Errorf("key b got key a's answer: %d", v)
	}
}

func TestFreshSkipsCache(t *testing.T) {
	c, _, calls := newTest()
	load := func(context.Context) (int, error) { *calls++; return *calls, nil }
	c.Get(context.Background(), "k", load)
	if v, _ := c.Get(Fresh(context.Background()), "k", load); v != 2 {
		t.Fatalf("Fresh used the kept answer: %d", v)
	}
	// The fresh answer is kept for the next normal Get.
	if v, _ := c.Get(context.Background(), "k", load); v != 2 || *calls != 2 {
		t.Errorf("got %d after %d calls; want 2 and 2", v, *calls)
	}
}

func TestErrorsAreNotKept(t *testing.T) {
	c, _, calls := newTest()
	fail := func(context.Context) (int, error) { *calls++; return 0, errors.New("expired token") }
	ok := func(context.Context) (int, error) { *calls++; return 7, nil }
	if _, err := c.Get(context.Background(), "k", fail); err == nil {
		t.Fatal("the error was lost")
	}
	if v, err := c.Get(context.Background(), "k", ok); err != nil || v != 7 {
		t.Errorf("got %d, %v; want a new call after an error", v, err)
	}
}

func TestDropsOldAnswers(t *testing.T) {
	c, clk, _ := newTest()
	load := func(context.Context) (int, error) { return 1, nil }
	c.Get(context.Background(), "old", load)
	clk.t = clk.t.Add(TTL)
	c.Get(context.Background(), "new", load)
	if _, ok := c.kept["old"]; ok || len(c.kept) != 1 {
		t.Errorf("kept %d answers; want only the new one", len(c.kept))
	}
}

func TestManyGoroutines(t *testing.T) {
	c := New[int, int](TTL)
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Get(context.Background(), i%5, func(context.Context) (int, error) { return i, nil })
		}()
	}
	wg.Wait()
}
