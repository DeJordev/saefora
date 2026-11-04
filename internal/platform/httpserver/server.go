// Package httpserver assembles the bounded HTTP transport for the API.
package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	api "github.com/DeJordev/saefora/internal/generated"
)

const (
	cacheControlNoStore = "no-store"
	readHeaderTimeout   = 5 * time.Second
	writeTimeout        = 10 * time.Second
	idleTimeout         = 60 * time.Second

	// routeAvailabilityPath is the exact path of the internal route
	// availability check that deploy/caddy/route-guard.caddy calls.
	routeAvailabilityPath = "/internal/route-availability"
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

// NewWithRouteAvailability creates the server New does and additionally hands
// requests for the exact internal route availability path to check, outside
// the public contract and its validation. Every other path, including any
// other /internal path, is served as New serves it.
//
// Because check answers only loopback peers but the listener would serve any
// interface it binds, addr must be a literal loopback IP with a numeric port;
// wildcard, nonloopback and hostname bindings are rejected rather than
// exposing the check.
func NewWithRouteAvailability(addr string, handler api.StrictServerInterface, check http.Handler, logger *slog.Logger) (*http.Server, error) {
	if err := requireLoopbackBinding(addr); err != nil {
		return nil, err
	}
	server, err := New(addr, handler, logger)
	if err != nil {
		return nil, err
	}
	public := server.Handler
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == routeAvailabilityPath {
			check.ServeHTTP(w, r)
			return
		}
		public.ServeHTTP(w, r)
	})
	return server, nil
}

func requireLoopbackBinding(addr string) error {
	bound, err := netip.ParseAddrPort(addr)
	if err != nil || !bound.Addr().IsLoopback() {
		return fmt.Errorf("HTTP address must be a literal loopback IP and port to serve the internal route availability check, got %q", addr)
	}
	return nil
}

// newHandler mounts the generated router with contract validation in front of
// every operation it serves.
func newHandler(handler api.StrictServerInterface, logger *slog.Logger, validator *contractValidator) http.Handler {
	strictHandler := api.NewStrictHandlerWithOptions(handler, []api.StrictMiddlewareFunc{callerCancellation}, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  validator.rejectUnboundParameters,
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
// and location evaluation and geographic-name search and resolution
// operations: once the caller has cancelled, even a completed response or a
// deadline failure is replaced by a callerGoneError. For every one of them but
// route evaluation, a deadline that expires at handoff takes the generic error
// path.
// Other operations are returned unchanged.
func callerCancellation(f api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
	if operationID != routeEvaluationOperationID && operationID != locationEvaluationOperationID &&
		operationID != geographicNameSearchOperationID && operationID != geographicNameResolutionOperationID {
		return f
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		response, err := f(ctx, w, r, request)
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, &callerGoneError{cause: err}
		}
		if operationID != routeEvaluationOperationID && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, context.DeadlineExceeded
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
