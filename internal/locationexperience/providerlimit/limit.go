// Package providerlimit bounds the numeric MeteoSIX fetches that location
// consultations may hold at once in one API process. Saturation is refused
// immediately instead of queued. Solar fetches are deliberately not limited,
// so saturation can never yield numeric data without its solar information.
package providerlimit

import (
	"context"
	"errors"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
)

// Capacity is the number of numeric fetches admitted concurrently.
const Capacity = 4

// ErrBusy reports that every numeric fetch slot was occupied. It carries no
// coordinate or provider detail and keeps its identity when wrapped.
var ErrBusy = errors.New("location numeric forecast provider busy")

// NumericProvider decorates a point-query numeric provider with a fixed
// number of slots. Copies share the slots of the value returned by New; the
// zero value admits nothing.
type NumericProvider struct {
	next  pointquery.NumericProvider
	slots chan struct{}
}

// New returns the process-owned limiter for next.
func New(next pointquery.NumericProvider) NumericProvider {
	return NumericProvider{next: next, slots: make(chan struct{}, Capacity)}
}

// FetchPointNumeric returns the context's error without starting work when it
// has ended, and ErrBusy without calling the delegate when no slot is free.
// An admitted fetch holds its slot until the delegate returns, including the
// delegate's own retries and any work it continues after cancellation.
func (p NumericProvider) FetchPointNumeric(ctx context.Context, point forecast.Point) (forecast.NumericForecast, error) {
	if err := ctx.Err(); err != nil {
		return forecast.NumericForecast{}, err
	}
	select {
	case p.slots <- struct{}{}:
	default:
		return forecast.NumericForecast{}, ErrBusy
	}
	defer func() { <-p.slots }()
	return p.next.FetchPointNumeric(ctx, point)
}
