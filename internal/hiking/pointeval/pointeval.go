// Package pointeval evaluates one transient coordinate through forecast-core's
// point query. Forecast types and the input coordinate stop at this boundary.
package pointeval

import (
	"context"
	"errors"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/pointquery"
	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/hiking/windows"
)

type queryer interface {
	Query(context.Context, forecast.Point) (pointquery.Result, error)
}

// ErrorCode identifies a safe point-query failure.
type ErrorCode string

const (
	// CodeNoUsableRun means the point query returned no numeric values.
	CodeNoUsableRun ErrorCode = "no_usable_run"
	// CodeQueryFailed means the point query failed operationally.
	CodeQueryFailed ErrorCode = "query_failed"
)

// Error retains an operational cause while exposing only a stable safe code.
type Error struct {
	Code  ErrorCode
	Cause error
}

// Error returns a safe message without point or provider details.
func (e *Error) Error() string { return "hiking evaluation: " + string(e.Code) }

// Unwrap exposes the original query error to internal callers.
func (e *Error) Unwrap() error { return e.Cause }

// Evaluate queries exactly one valid coordinate and evaluates its returned run.
func Evaluate(ctx context.Context, request hiking.Request, query queryer, clock func() time.Time) (hiking.Result, error) {
	if err := request.Validate(); err != nil {
		return hiking.Result{}, err
	}
	point := request.Points[0]
	if point.Source != hiking.SourceCoordinate {
		return hiking.Result{}, hiking.ValidationError{Field: hiking.FieldPoint, Index: 0, Reason: hiking.ReasonWrongSource}
	}
	input := forecast.Point{Latitude: point.Coordinate.Latitude, Longitude: point.Coordinate.Longitude}
	if err := forecast.ValidatePointInput(input); err != nil {
		return hiking.Result{}, hiking.ValidationError{Field: hiking.FieldPoint, Index: 0, Reason: hiking.ReasonOutOfRange}
	}
	result, err := query.Query(ctx, input)
	if err != nil {
		if errors.Is(err, forecast.ErrInvalidPoint) {
			return hiking.Result{}, hiking.ValidationError{Field: hiking.FieldPoint, Index: 0, Reason: hiking.ReasonOutOfRange}
		}
		return hiking.Result{}, &Error{Code: CodeQueryFailed, Cause: err}
	}
	if len(result.Values) == 0 {
		return hiking.Result{}, &Error{Code: CodeNoUsableRun}
	}
	return windows.Evaluate(translate(result, point), request.Duration, clock().UTC()), nil
}
