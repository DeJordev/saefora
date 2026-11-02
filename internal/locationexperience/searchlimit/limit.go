// Package searchlimit bounds the geographic-name operations that may run at
// once in one process. Saturation is refused immediately instead of queued,
// and no work starts in the background. Each search bounds its own provider
// calls; this limit bounds how many searches, and later the resolution of a
// chosen candidate, hold those calls at the same time when they share one
// Limit.
package searchlimit

import (
	"context"
	"errors"
)

// Capacity is the number of operations admitted concurrently by one Limit.
const Capacity = 4

// ErrBusy reports that every operation slot was occupied. It carries no
// search text, identifier or provider detail and keeps its identity when
// wrapped.
var ErrBusy = errors.New("location geographic-name operations busy")

// Limit admits a fixed number of concurrent operations. Copies share the
// slots of the value returned by New; the zero value admits nothing.
type Limit struct {
	slots chan struct{}
}

// New returns a Limit with Capacity slots that no other Limit shares.
func New() Limit {
	return Limit{slots: make(chan struct{}, Capacity)}
}

// Do runs operation with ctx in the calling goroutine. It returns the
// context's error without running operation when ctx has already ended, and
// ErrBusy without running it when no slot is free. An admitted operation
// holds its slot until it returns, including any cleanup it performs after
// cancellation, and its error is returned unchanged.
func (l Limit) Do(ctx context.Context, operation func(context.Context) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case l.slots <- struct{}{}:
	default:
		return ErrBusy
	}
	defer func() { <-l.slots }()
	return operation(ctx)
}
