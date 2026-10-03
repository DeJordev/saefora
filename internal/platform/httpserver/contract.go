package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/DeJordev/saefora/internal/generated/spec"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// routeEvaluationOperationID names the route evaluation operation as the
// generated strict handler and the embedded specification both present it:
// oapi-codegen capitalizes the contract's getRouteEvaluation operationId. The
// operation accepts no query parameters at all, and a caller that disconnects
// receives no response; both rules are scoped to it so other operations keep
// theirs.
const routeEvaluationOperationID = "GetRouteEvaluation"

// listRoutesOperationID names the route list operation as the embedded
// specification presents it, capitalized like routeEvaluationOperationID.
const listRoutesOperationID = "ListRoutes"

// maximumDurationParameter is the list operation's optional query parameter
// whose spelling is checked beyond integer request validation.
const maximumDurationParameter = "maxDurationMinutes"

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
// A validation failure answers with the operation's documented 400. An
// operation that documents no 400, such as health, answers with the generic
// 500 instead, because a 400 would itself be an undocumented response — the
// defect this validator exists to prevent.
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
			v.reject(w, nil)
			return
		}

		if refusesQuery(route) && r.URL.RawQuery != "" {
			v.reject(w, route)
			return
		}

		if !acceptsMaximumDurationSpelling(route, r.URL.Query()) {
			v.reject(w, route)
			return
		}

		if err := v.validate(r.Context(), &openapi3filter.RequestValidationInput{
			Request:    r,
			PathParams: pathParams,
			Route:      route,
		}); err != nil {
			v.reject(w, route)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// refusesQuery reports whether route's operation rejects every nonempty query
// string, including undeclared, empty-valued, repeated or malformed
// parameters, which request validation alone would ignore.
func refusesQuery(route *routers.Route) bool {
	return route.Operation != nil && route.Operation.OperationID == routeEvaluationOperationID
}

// acceptsMaximumDurationSpelling reports whether the list operation's
// maximum duration, when present, occurs exactly once as one or more ASCII
// decimal digits naming an integer in 1..2147483647. Leading zeros are
// accepted. Integer request validation alone accepts a sign, so the count
// and spelling are checked here on the decoded values rather than left to
// the validator's or binder's incidental behaviour. Every other operation
// and parameter is left to request validation.
func acceptsMaximumDurationSpelling(route *routers.Route, query url.Values) bool {
	if route.Operation == nil || route.Operation.OperationID != listRoutesOperationID {
		return true
	}
	values, present := query[maximumDurationParameter]
	if !present {
		return true
	}
	if len(values) != 1 || !isASCIIDigits(values[0]) {
		return false
	}
	minutes, err := strconv.ParseInt(values[0], 10, 32)
	return err == nil && minutes >= 1
}

func isASCIIDigits(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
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

// rejectUnboundParameters answers a request whose parameters the generated
// router cannot bind, such as a malformed route id. Binding happens before
// middleware runs, so this refusal never reaches middleware; it answers
// exactly as a failed validation of the same operation would.
func (v *contractValidator) rejectUnboundParameters(w http.ResponseWriter, r *http.Request, _ error) {
	route, _, err := v.router.FindRoute(r)
	if err != nil {
		route = nil
	}
	v.reject(w, route)
}

// reject answers with route's documented 400, or the generic error when the
// route is unknown or documents none, and records the refusal exactly once.
// Neither the response nor the log carries why validation failed.
func (v *contractValidator) reject(w http.ResponseWriter, route *routers.Route) {
	if route != nil && route.Operation.Responses.Status(http.StatusBadRequest) != nil {
		v.logger.Warn("contract request validation failed")
		writeInvalidRequest(w)
		return
	}
	v.logger.Error("contract request validation failed")
	writeGenericError(w)
}
