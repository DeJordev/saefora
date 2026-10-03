package publicapi_test

import (
	"context"
	"sync"
	"testing"
	"time"
)

// requestDeadline expires only when its owning test reaches the intended
// stage. Derived production contexts propagate DeadlineExceeded normally;
// there is no wall-clock timer that can expire during setup.
type requestDeadline struct{ done chan struct{} }

func (c *requestDeadline) Deadline() (time.Time, bool) { return time.Time{}, false }
func (c *requestDeadline) Done() <-chan struct{}       { return c.done }
func (c *requestDeadline) Value(any) any               { return nil }
func (c *requestDeadline) Err() error {
	select {
	case <-c.done:
		return context.DeadlineExceeded
	default:
		return nil
	}
}

func newRequestDeadline(t *testing.T) (*requestDeadline, func()) {
	t.Helper()
	ctx := &requestDeadline{done: make(chan struct{})}
	var once sync.Once
	expire := func() { once.Do(func() { close(ctx.done) }) }
	t.Cleanup(expire)
	return ctx, expire
}
