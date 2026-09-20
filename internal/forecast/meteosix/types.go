package meteosix

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Variable identifies one MeteoSIX WRF source field that the numeric client
// may request.
type Variable string

const (
	temperatureVariable           Variable = "temperature"
	precipitationAmountVariable   Variable = "precipitation_amount"
	windVariable                  Variable = "wind"
	relativeHumidityVariable      Variable = "relative_humidity"
	cloudAreaFractionVariable     Variable = "cloud_area_fraction"
	airPressureAtSeaLevelVariable Variable = "air_pressure_at_sea_level"
	snowLevelVariable             Variable = "snow_level"
	skyStateVariable              Variable = "sky_state"
)

var approvedVariables = map[Variable]struct{}{
	temperatureVariable:           {},
	precipitationAmountVariable:   {},
	windVariable:                  {},
	relativeHumidityVariable:      {},
	cloudAreaFractionVariable:     {},
	airPressureAtSeaLevelVariable: {},
	snowLevelVariable:             {},
	skyStateVariable:              {},
}

// Point is a WGS 84 coordinate represented in longitude and latitude order.
type Point struct {
	Longitude float64
	Latitude  float64
}

// NumericRequest is an ordered list of points and source variables for one
// MeteoSIX numeric forecast operation.
type NumericRequest struct {
	Points    []Point
	Variables []Variable
}

// NumericBatch is one raw MeteoSIX response and the exact caller point range
// it represents.
type NumericBatch struct {
	FirstPointIndex int
	PointCount      int
	RawResponse     []byte
}

// numericEnvelope is the minimal private view of one MeteoSIX response. It
// never leaves this package and interprets no forecast content: the raw
// members stay undecoded so a documented exception can be told apart from a
// data envelope without building a provider DTO.
type numericEnvelope struct {
	Type      string          `json:"type"`
	Features  json.RawMessage `json:"features"`
	Exception json.RawMessage `json:"exception"`
}

// NumericErrorKind identifies a stable, safe category for a numeric client
// failure.
type NumericErrorKind string

const (
	// NumericErrorInvalidInput reports construction or request input rejected
	// before any provider I/O.
	NumericErrorInvalidInput NumericErrorKind = "invalid_input"
	// NumericErrorCanceled reports cancellation of the caller context.
	NumericErrorCanceled NumericErrorKind = "canceled"
	// NumericErrorDeadlineExceeded reports expiry of the caller context deadline.
	NumericErrorDeadlineExceeded NumericErrorKind = "deadline_exceeded"
	// NumericErrorTransport reports a non-context HTTP transport failure.
	NumericErrorTransport NumericErrorKind = "transport"
	// NumericErrorHTTPStatus reports a non-2xx MeteoSIX response.
	NumericErrorHTTPStatus NumericErrorKind = "http_status"
	// NumericErrorResponseRead reports an unreadable nominally successful body.
	NumericErrorResponseRead NumericErrorKind = "response_read"
	// NumericErrorResponseTooLarge reports a response that exceeds the size limit.
	NumericErrorResponseTooLarge NumericErrorKind = "response_too_large"
	// NumericErrorInvalidResponse reports an invalid successful response envelope.
	NumericErrorInvalidResponse NumericErrorKind = "invalid_response"
	// NumericErrorProviderException reports a documented global provider exception.
	NumericErrorProviderException NumericErrorKind = "provider_exception"
)

// NumericError carries only safe operation context. It deliberately excludes
// endpoints, credentials, request data and provider response content.
type NumericError struct {
	Kind        NumericErrorKind
	BatchNumber int
	StatusCode  int

	cause error

	// retryAfter and hasRetryAfter carry a parsed Retry-After hint from an
	// http_status failure to the retry loop. They are never rendered by
	// Error(), returned by Unwrap(), or otherwise observable outside this
	// package.
	retryAfter    time.Duration
	hasRetryAfter bool
}

// Error implements error without rendering sensitive request or provider data.
func (e *NumericError) Error() string {
	if e == nil {
		return "MeteoSIX numeric request failed"
	}

	if e.BatchNumber == 0 {
		return fmt.Sprintf("MeteoSIX numeric request failed: %s", e.Kind)
	}
	if e.StatusCode != 0 {
		return fmt.Sprintf("MeteoSIX numeric request failed: %s (batch %d, HTTP %d)", e.Kind, e.BatchNumber, e.StatusCode)
	}

	return fmt.Sprintf("MeteoSIX numeric request failed: %s (batch %d)", e.Kind, e.BatchNumber)
}

// Unwrap returns only a safe context sentinel when one applies. Other raw
// causes can contain an authenticated URL and are intentionally not exposed.
func (e *NumericError) Unwrap() error {
	if e == nil {
		return nil
	}

	switch e.Kind {
	case NumericErrorCanceled:
		if errors.Is(e.cause, context.Canceled) {
			return context.Canceled
		}
	case NumericErrorDeadlineExceeded:
		if errors.Is(e.cause, context.DeadlineExceeded) {
			return context.DeadlineExceeded
		}
	}

	return nil
}

func newNumericError(kind NumericErrorKind, batchNumber, statusCode int) *NumericError {
	return &NumericError{Kind: kind, BatchNumber: batchNumber, StatusCode: statusCode}
}

// newHTTPStatusError builds a NumericErrorHTTPStatus failure carrying a
// Retry-After hint the retry loop may use for its next wait. The header
// itself never crosses into the error's rendered text or unwrap chain.
func newHTTPStatusError(batchNumber, statusCode int, retryAfter time.Duration, hasRetryAfter bool) *NumericError {
	return &NumericError{
		Kind:          NumericErrorHTTPStatus,
		BatchNumber:   batchNumber,
		StatusCode:    statusCode,
		retryAfter:    retryAfter,
		hasRetryAfter: hasRetryAfter,
	}
}
