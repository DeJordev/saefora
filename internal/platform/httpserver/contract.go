package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/DeJordev/saefora/internal/generated/spec"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// contractValidator checks incoming requests against the embedded OpenAPI
// specification before they reach a handler.
//
// It validates only the requests the contract describes. A request the
// contract does not describe is passed on untouched so that the generated
// router owns its own response: an undocumented path never reaches an
// operation's middleware at all, and an undocumented method does, because the
// generated mux answers HEAD with the handler registered for GET.
//
// Responses are deliberately not validated. That obligation belongs to the
// contract tests, which prove the handlers only produce documented responses;
// repeating the check on every served request would buy nothing.
//
// A validation failure answers with the contract's generic 500 rather than a
// 400. These operations document no 400, so answering one would itself emit an
// undocumented response — the defect this validator exists to prevent. The
// first contract with real request parameters must document a 400 and repoint
// this mapping at it.
type contractValidator struct {
	router   routers.Router
	logger   *slog.Logger
	validate func(context.Context, *openapi3filter.RequestValidationInput) error
}

// newContractValidator loads the embedded specification and builds the routing
// table once. A failure here means the binary carries an unusable contract,
// which is a build defect and must stop startup rather than serve traffic that
// nothing verifies.
func newContractValidator(logger *slog.Logger) (*contractValidator, error) {
	document, err := spec.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load the embedded API specification: %w", err)
	}

	router, err := legacy.NewRouter(document)
	if err != nil {
		return nil, fmt.Errorf("build the contract router: %w", err)
	}

	return &contractValidator{
		router:   router,
		logger:   logger,
		validate: openapi3filter.ValidateRequest,
	}, nil
}

// middleware returns the request-validating middleware. Each request only
// matches against the prebuilt routing table and runs the check.
func (v *contractValidator) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, pathParams, err := v.router.FindRoute(r)
		if err != nil {
			if isUndocumentedRequest(err) {
				next.ServeHTTP(w, r)
				return
			}
			v.reject(w)
			return
		}

		if err := v.validate(r.Context(), &openapi3filter.RequestValidationInput{
			Request:    r,
			PathParams: pathParams,
			Route:      route,
		}); err != nil {
			v.reject(w)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// isUndocumentedRequest reports whether the router declined the request
// because the contract describes no such path or method.
//
// The legacy router returns fresh *routers.RouteError values instead of the
// package sentinels, so errors.Is never matches them; they are compared by the
// reason the sentinels themselves carry.
func isUndocumentedRequest(err error) bool {
	var routeError *routers.RouteError
	if !errors.As(err, &routeError) {
		return false
	}

	return routeError.Error() == routers.ErrPathNotFound.Error() ||
		routeError.Error() == routers.ErrMethodNotAllowed.Error()
}

// reject answers with the generic error and records the refusal exactly once.
// Neither the response nor the log carries why validation failed.
func (v *contractValidator) reject(w http.ResponseWriter) {
	v.logger.Error("contract request validation failed")
	writeGenericError(w)
}
