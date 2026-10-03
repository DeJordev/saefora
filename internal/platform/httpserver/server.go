// Package httpserver assembles the bounded HTTP transport for the API.
package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
)

const (
	cacheControlNoStore = "no-store"
	readHeaderTimeout   = 5 * time.Second
	writeTimeout        = 10 * time.Second
	idleTimeout         = 60 * time.Second
)

// New creates an HTTP server with the API's required transport limits, serving
// only requests that satisfy the embedded API contract.
//
// It returns an error when the embedded contract cannot be loaded. That is a
// build defect rather than a runtime condition, and the caller is expected to
// stop startup instead of serving requests nothing validates.
func New(addr string, handler api.StrictServerInterface, logger *slog.Logger) (*http.Server, error) {
	if logger == nil {
		logger = slog.Default()
	}

	validator, err := newContractValidator(logger)
	if err != nil {
		return nil, err
	}

	return &http.Server{
		Addr:              addr,
		Handler:           newHandler(handler, logger, validator),
		ReadHeaderTimeout: readHeaderTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}, nil
}

// newHandler mounts the generated router with contract validation in front of
// every operation it serves.
func newHandler(handler api.StrictServerInterface, logger *slog.Logger, validator *contractValidator) http.Handler {
	strictHandler := api.NewStrictHandlerWithOptions(handler, []api.StrictMiddlewareFunc{callerCancellation}, api.StrictHTTPServerOptions{
		ResponseErrorHandlerFunc: strictErrorHandler(logger),
	})

	return api.HandlerWithOptions(strictHandler, api.StdHTTPServerOptions{
		Middlewares:      []api.MiddlewareFunc{validator.middleware},
		ErrorHandlerFunc: validator.rejectUnboundParameters,
	})
}

// callerGoneError carries the outcome of an operation whose caller
// disconnected. Nothing can be delivered, so no response is attempted; cause
// is the operation's own error, or nil when it had completed.
type callerGoneError struct {
	cause error
}

func (e *callerGoneError) Error() string { return "caller disconnected" }

// callerCancellation rechecks the caller at response handoff for the route
// evaluation operation: once the caller has cancelled, even a completed
// response or a deadline failure is replaced by a callerGoneError. Other
// operations are returned unchanged.
func callerCancellation(f api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
	if operationID != routeEvaluationOperationID {
		return f
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		response, err := f(ctx, w, r, request)
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, &callerGoneError{cause: err}
		}
		return response, err
	}
}

// strictErrorHandler answers an operation failure with the generic 500 and
// logs it once. For a disconnected caller it writes nothing and logs only a
// failure other than the caller's own cancellation; a deadline takes
// precedence over cancellation when an error wraps both.
func strictErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, _ *http.Request, err error) {
		var gone *callerGoneError
		if errors.As(err, &gone) {
			if gone.cause != nil && !isCallerCancellation(gone.cause) {
				logger.Error("strict handler failure")
			}
			return
		}
		logger.Error("strict handler failure")
		writeGenericError(w)
	}
}

func isCallerCancellation(err error) bool {
	return errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

// writeInvalidRequest writes the contract's documented 400 for an operation
// whose request does not satisfy the contract.
func writeInvalidRequest(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", cacheControlNoStore)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(api.ApiError{Code: api.ApiErrorCodeInvalidRequest})
}

// writeGenericError writes the contract's generic error response. A failing
// handler and a request the contract rejects answer with exactly these bytes,
// so neither reveals which of the two occurred or why.
func writeGenericError(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", cacheControlNoStore)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(api.ErrorHealth{Status: api.Error})
}
