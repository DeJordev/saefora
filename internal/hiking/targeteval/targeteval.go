// Package targeteval evaluates monitored forecast target revisions from one
// promoted run. It translates the forecast archive's read contract into the
// hiking capability's input without exposing archive types in the result.
package targeteval

import (
	"context"
	"errors"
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

// ErrorCode identifies a known monitored-read failure.
type ErrorCode string

const (
	// CodeNoPromotedRun means the requested model and grid have no current run.
	CodeNoPromotedRun ErrorCode = "no_promoted_run"
	// CodeUnknownTargetRevision means a requested revision does not exist.
	CodeUnknownTargetRevision ErrorCode = "unknown_target_revision"
)

// Error reports a known monitored-read failure while retaining its cause.
type Error struct {
	Code  ErrorCode
	Cause error
}

// Error returns a safe stable message without request details.
func (e *Error) Error() string { return "hiking evaluation: " + string(e.Code) }

// Unwrap exposes the original reader failure.
func (e *Error) Unwrap() error { return e.Cause }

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
		return hiking.Result{}, mapReadError(err)
	}
	input, err := translate(snapshot, request)
	if err != nil {
		return hiking.Result{}, err
	}
	return windows.Evaluate(input, request.Duration, clock().UTC()), nil
}

func mapReadError(err error) error {
	switch {
	case errors.Is(err, reads.ErrNoPromotedRun):
		return &Error{Code: CodeNoPromotedRun, Cause: err}
	case errors.Is(err, reads.ErrUnknownTargetRevision):
		return &Error{Code: CodeUnknownTargetRevision, Cause: err}
	default:
		return fmt.Errorf("read current hiking forecast: %w", err)
	}
}
