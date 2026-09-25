// Package targeteval evaluates monitored forecast target revisions from one
// promoted run. It translates the forecast archive's read contract into the
// hiking capability's input without exposing archive types in the result.
package targeteval

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/reads"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/windows"
)

type currentReader interface {
	ReadCurrent(context.Context, string, string, []forecast.TargetRevisionID) (reads.Snapshot, error)
}

// Evaluate reads one promoted WRF 1 km run for the requested target revisions
// and evaluates its candidate windows at the injected time.
func Evaluate(ctx context.Context, request hiking.Request, reader currentReader, clock func() time.Time) (hiking.Result, error) {
	if err := request.Validate(); err != nil {
		return hiking.Result{}, err
	}
	ids := make([]forecast.TargetRevisionID, len(request.Points))
	for i, point := range request.Points {
		if point.Source != hiking.SourceTargetRevision {
			return hiking.Result{}, hiking.ValidationError{Field: hiking.FieldPoint, Index: i, Reason: hiking.ReasonWrongSource}
		}
		ids[i] = forecast.TargetRevisionID(point.TargetRevision)
	}
	snapshot, err := reader.ReadCurrent(ctx, "WRF", "1km", ids)
	if err != nil {
		return hiking.Result{}, fmt.Errorf("read current hiking forecast: %w", err)
	}
	input, err := translate(snapshot, request)
	if err != nil {
		return hiking.Result{}, err
	}
	return windows.Evaluate(input, request.Duration, clock().UTC()), nil
}
