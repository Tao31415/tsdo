package clock

import (
	"errors"
	"math"
	"sort"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tsdo/internal/model"
)

func TestNowMonotonic(t *testing.T) {
	c := New("n1")
	prev := c.Now()
	for i := 0; i < 1000; i++ {
		cur := c.Now()
		if !prev.Less(cur) {
			t.Fatalf("not strictly increasing: %v then %v", prev, cur)
		}
		prev = cur
	}
}

func TestNowConcurrentUnique(t *testing.T) {
	c := New("n1")
	const n = 200
	var (
		wg sync.WaitGroup
		mu sync.Mutex
		hs []model.HLC
	)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h := c.Now()
			mu.Lock()
			hs = append(hs, h)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Slice(hs, func(i, j int) bool { return hs[i].Compare(hs[j]) < 0 })
	for i := 1; i < len(hs); i++ {
		if hs[i].Compare(hs[i-1]) <= 0 {
			t.Fatalf("duplicate or out-of-order HLC: %v vs %v", hs[i-1], hs[i])
		}
	}
}

func TestObserveAdvancesPastRemote(t *testing.T) {
	c := New("n1")
	remote := model.HLC{Wall: time.Now().UnixMilli() + 1000, Counter: 5, Node: "n2"}
	c.Observe(remote)
	next := c.Now()
	if !remote.Less(next) {
		t.Fatalf("local clock did not advance past remote: %v vs %v", remote, next)
	}
}

func TestObserveNeverGoesBackwards(t *testing.T) {
	c := New("n1")
	first := c.Now()
	c.Observe(model.HLC{Wall: 1, Counter: 0, Node: "n2"})
	next := c.Now()
	if next.Compare(first) <= 0 {
		t.Fatalf("clock went backwards: %v -> %v", first, next)
	}
}

func TestObserveSaturatesCounterWithoutWrap(t *testing.T) {
	c := New("n1")
	remote := model.HLC{Wall: 1e13, Counter: math.MaxUint32, Node: "n2"}
	c.Observe(remote)
	if _, err := c.NowChecked(); !errors.Is(err, ErrClockSkew) && !errors.Is(err, ErrCounterExhausted) {
		t.Fatalf("unexpected error after saturated remote clock: %v", err)
	}
	if got := c.Now(); got.Counter != math.MaxUint32 {
		t.Fatalf("failed Now should not wrap the counter: %+v", got)
	}
}

func TestObserveLeavesFinalCounterAvailable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("local")
		h := model.HLC{Wall: time.Now().UnixMilli() + 300000, Counter: math.MaxUint32 - 1, Node: "z"}
		c.Observe(h)
		c.Observe(h)
		c.Observe(model.HLC{Wall: h.Wall, Counter: 33, Node: "earlier"})
		next, err := c.NowChecked()
		if err != nil || next.Wall != h.Wall || next.Counter != math.MaxUint32 || next.Node != "local" {
			t.Fatalf("last available counter lost: %v", err)
		}
		if _, err = c.NowChecked(); !errors.Is(err, ErrCounterExhausted) {
			t.Fatal("counter wrapped")
		}
		time.Sleep(5 * time.Minute)
		if _, err = c.NowChecked(); !errors.Is(err, ErrCounterExhausted) {
			t.Fatal("premature recovery")
		}
		time.Sleep(time.Millisecond)
		next, err = c.NowChecked()
		if err != nil || next.Wall != h.Wall+1 || next.Counter != 0 {
			t.Fatal("counter did not recover")
		}
	})
}

func TestBusinessReadyObservationAndRollback(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New("local")
		now := time.Now()
		h := model.HLC{Wall: now.UnixMilli() + 300001, Counter: math.MaxUint32 - 1, Node: "z"}
		c.Observe(h)
		if ok, lead := c.BusinessReady(now); ok || lead != 5*time.Minute+time.Millisecond {
			t.Fatal("rollback boundary missed")
		}
		if _, err := c.NowChecked(); !errors.Is(err, ErrClockSkew) {
			t.Fatal("rollback was accepted")
		}
		time.Sleep(time.Millisecond)
		if ok, lead := c.BusinessReady(time.Now()); !ok || lead != 5*time.Minute {
			t.Fatal("inclusive boundary rejected")
		}
		if !errors.Is(c.CheckSteps(2), ErrCounterExhausted) {
			t.Fatal("two-step preflight consumed the last tick")
		}
		if got, err := c.NowChecked(); err != nil || got.Counter != math.MaxUint32 {
			t.Fatal("lost final tick")
		}
		if ok, _ := c.BusinessReady(time.Now()); ok {
			t.Fatal("exhausted clock ready")
		}
	})
}
