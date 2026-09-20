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

// providerEnvelope is the minimal private view of one MeteoSIX response,
// shared by every operation (manual §4.5). It never leaves this package and
// interprets no forecast content: the raw members stay undecoded so a
// documented exception can be told apart from a data envelope without
// building a provider DTO.
type providerEnvelope struct {
	Type      string          `json:"type"`
	Features  json.RawMessage `json:"features"`
	Exception json.RawMessage `json:"exception"`
}

// ErrorKind identifies a stable, safe category for a MeteoSIX client
// failure, shared by every operation (numeric and solar).
type ErrorKind string

const (
	// ErrorInvalidInput reports construction or request input rejected
	// before any provider I/O.
	ErrorInvalidInput ErrorKind = "invalid_input"
	// ErrorCanceled reports cancellation of the caller context.
	ErrorCanceled ErrorKind = "canceled"
	// ErrorDeadlineExceeded reports expiry of the caller context deadline.
	ErrorDeadlineExceeded ErrorKind = "deadline_exceeded"
	// ErrorTransport reports a non-context HTTP transport failure.
	ErrorTransport ErrorKind = "transport"
	// ErrorHTTPStatus reports a non-2xx MeteoSIX response.
	ErrorHTTPStatus ErrorKind = "http_status"
	// ErrorResponseRead reports an unreadable nominally successful body.
	ErrorResponseRead ErrorKind = "response_read"
	// ErrorResponseTooLarge reports a response that exceeds the size limit.
	ErrorResponseTooLarge ErrorKind = "response_too_large"
	// ErrorInvalidResponse reports an invalid successful response envelope.
	ErrorInvalidResponse ErrorKind = "invalid_response"
	// ErrorProviderException reports a documented global provider exception.
	ErrorProviderException ErrorKind = "provider_exception"
)

// ProviderError carries only safe operation context. It deliberately excludes
// endpoints, credentials, request data and provider response content.
//
// It is shared by every MeteoSIX operation this package exposes (numeric and
// solar): the transport, retry and redaction boundary is identical across
// operations, so only the rendered operation label in Error() differs.
type ProviderError struct {
	Kind        ErrorKind
	BatchNumber int
	StatusCode  int

	// operation names the MeteoSIX operation ("numeric" or "solar") for
	// Error()'s message only, or "client" for a construction-time failure
	// that precedes any specific operation (NewClient validates both
	// endpoints, the HTTP client and the API key together). It is always
	// set by a constructor in this package and never left blank.
	operation string
	cause     error

	// retryAfter and hasRetryAfter carry a parsed Retry-After hint from an
	// http_status failure to the retry loop. They are never rendered by
	// Error(), returned by Unwrap(), or otherwise observable outside this
	// package.
	retryAfter    time.Duration
	hasRetryAfter bool
}

// Error implements error without rendering sensitive request or provider data.
func (e *ProviderError) Error() string {
	if e == nil {
		return "MeteoSIX request failed"
	}

	if e.BatchNumber == 0 {
		return fmt.Sprintf("MeteoSIX %s request failed: %s", e.operation, e.Kind)
	}
	if e.StatusCode != 0 {
		return fmt.Sprintf("MeteoSIX %s request failed: %s (batch %d, HTTP %d)", e.operation, e.Kind, e.BatchNumber, e.StatusCode)
	}

	return fmt.Sprintf("MeteoSIX %s request failed: %s (batch %d)", e.operation, e.Kind, e.BatchNumber)
}

// Unwrap returns only a safe context sentinel when one applies. Other raw
// causes can contain an authenticated URL and are intentionally not exposed.
func (e *ProviderError) Unwrap() error {
	if e == nil {
		return nil
	}

	switch e.Kind {
	case ErrorCanceled:
		if errors.Is(e.cause, context.Canceled) {
			return context.Canceled
		}
	case ErrorDeadlineExceeded:
		if errors.Is(e.cause, context.DeadlineExceeded) {
			return context.DeadlineExceeded
		}
	}

	return nil
}

// newProviderError builds a ProviderError for the named MeteoSIX operation.
// operation must be "numeric" or "solar" and is used only by Error()'s
// message.
func newProviderError(operation string, kind ErrorKind, batchNumber, statusCode int) *ProviderError {
	return &ProviderError{operation: operation, Kind: kind, BatchNumber: batchNumber, StatusCode: statusCode}
}

func newNumericError(kind ErrorKind, batchNumber, statusCode int) *ProviderError {
	return newProviderError("numeric", kind, batchNumber, statusCode)
}

// newHTTPStatusError builds an ErrorHTTPStatus failure for the named
// operation, carrying a Retry-After hint the retry loop may use for its next
// wait. The header itself never crosses into the error's rendered text or
// unwrap chain.
func newHTTPStatusError(operation string, batchNumber, statusCode int, retryAfter time.Duration, hasRetryAfter bool) *ProviderError {
	return &ProviderError{
		operation:     operation,
		Kind:          ErrorHTTPStatus,
		BatchNumber:   batchNumber,
		StatusCode:    statusCode,
		retryAfter:    retryAfter,
		hasRetryAfter: hasRetryAfter,
	}
}
