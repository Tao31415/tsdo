package clock

import (
	"sort"
	"sync"
	"testing"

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
	remote := model.HLC{Wall: 1e13, Counter: 5, Node: "n2"}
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
