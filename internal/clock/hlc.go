package clock

import (
	"sync"
	"time"

	"tsdo/internal/model"
)

// Clock is a monotonic hybrid logical clock for one node.
type Clock struct {
	mu   sync.Mutex
	node string
	last model.HLC
}

func New(node string) *Clock {
	return &Clock{node: node}
}

// Now returns a strictly increasing HLC.
func (c *Clock) Now() model.HLC {
	c.mu.Lock()
	defer c.mu.Unlock()
	wall := time.Now().UnixMilli()
	if wall > c.last.Wall {
		c.last.Wall = wall
		c.last.Counter = 0
	} else {
		c.last.Counter++
	}
	c.last.Node = c.node
	return c.last
}

// Observe advances the clock past a remote timestamp so local writes are
// ordered after everything we have seen. c.last is never moved backwards.
func (c *Clock) Observe(h model.HLC) {
	c.mu.Lock()
	defer c.mu.Unlock()
	wall := time.Now().UnixMilli()
	if h.Wall > c.last.Wall {
		if h.Wall > wall {
			c.last.Wall = h.Wall
			c.last.Counter = h.Counter + 1
			return
		}
		c.last.Wall = wall
		c.last.Counter = 0
		return
	}
	if h.Wall == c.last.Wall && h.Counter > c.last.Counter {
		c.last.Counter = h.Counter + 1
	}
	// else: remote is behind our clock, nothing to do.
}
