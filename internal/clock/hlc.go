package clock

import (
	"errors"
	"math"
	"sync"
	"time"

	"tsdo/internal/model"
)

// MaxSkew is inclusive for both new writes and remote admission.
const MaxSkew = 5 * time.Minute

var (
	ErrCounterExhausted = errors.New("hybrid logical clock counter exhausted")
	ErrClockSkew        = errors.New("system clock is behind observed history")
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

// Now is for legacy callers. On refusal it returns the last observation,
// which must never be used to stamp a new operation.
func (c *Clock) Now() model.HLC {
	h, err := c.NowChecked()
	if err == nil {
		return h
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}

// BusinessReady reports whether one new local write is possible and how
// far the observed wall clock leads now. Reading it never consumes a tick.
func (c *Clock) BusinessReady(now time.Time) (bool, time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	lead := time.UnixMilli(c.last.Wall).Sub(time.UnixMilli(now.UnixMilli()))
	return c.check(now, 1) == nil, max(0, lead)
}

func (c *Clock) check(now time.Time, steps uint32) error {
	wall := now.UnixMilli()
	if c.last.Wall > wall+MaxSkew.Milliseconds() {
		return ErrClockSkew
	}
	if wall <= c.last.Wall && steps > math.MaxUint32-c.last.Counter {
		return ErrCounterExhausted
	}
	return nil
}

// CheckSteps avoids starting a composite write that is already known to
// be impossible. Each durable step still checks the clock independently.
func (c *Clock) CheckSteps(steps uint32) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.check(time.Now(), steps)
}

// NowChecked issues an immediate tick without inventing wall time.
func (c *Clock) NowChecked() (model.HLC, error) {
	return c.Issue(nil)
}

// Issue reserves the next HLC while the caller validates and appends the
// operation. Only a successful append consumes the counter. The callback
// must not call back into this clock.
func (c *Clock) Issue(appendOp func(model.HLC) error) (model.HLC, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if err := c.check(now, 1); err != nil {
		return model.HLC{}, err
	}
	next := model.HLC{Wall: now.UnixMilli(), Node: c.node}
	if next.Wall <= c.last.Wall {
		next.Wall = c.last.Wall
		next.Counter = c.last.Counter + 1
	}
	if appendOp != nil {
		if err := appendOp(next); err != nil {
			return model.HLC{}, err
		}
	}
	c.last = next
	return next, nil
}

// Observe records the maximum verified clock. Only issuing an operation
// consumes a counter, including when replaying the last available tick.
func (c *Clock) Observe(h model.HLC) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last.Less(h) {
		c.last = h
	}
}
