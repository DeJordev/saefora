package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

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

// locationEvaluationOperationID names the location evaluation operation,
// capitalized like routeEvaluationOperationID. Its coordinate travels only in
// the body, so it too accepts no query parameters at all.
const locationEvaluationOperationID = "EvaluateLocation"

// geographicNameSearchOperationID names the geographic-name search operation,
// capitalized like routeEvaluationOperationID. Its text travels only in the
// body, which must also be well-formed before any decoder reads it.
const geographicNameSearchOperationID = "SearchGeographicNames"

// geographicNameResolutionOperationID names the geographic-name resolution
// operation, capitalized like routeEvaluationOperationID. Its selection travels
// only in the body, which must also be well-formed before any decoder reads it.
const geographicNameResolutionOperationID = "ResolveGeographicName"

// listRoutesOperationID names the route list operation as the embedded
// specification presents it, capitalized like routeEvaluationOperationID.
const listRoutesOperationID = "ListRoutes"

// maximumDurationParameter is the list operation's optional query parameter
// whose spelling is checked beyond integer request validation.
const maximumDurationParameter = "maxDurationMinutes"

// maxRequestBodyBytes bounds how much of a documented request's body
// validation may read. It is a streaming bound, independent of any announced
// Content-Length.
const maxRequestBodyBytes = 1024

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
// The body of a documented request is bounded to maxRequestBodyBytes before
// validation reads it, so a body past the bound fails validation without being
// read in full. An undocumented request's body is neither bounded nor read.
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

		if !acceptsMaximumDurationSpelling(route, r.URL.RawQuery) {
			v.reject(w, route)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		if requiresWellFormedBody(route) && !readsWellFormedJSON(r) {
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
	if route.Operation == nil {
		return false
	}
	id := route.Operation.OperationID
	return id == routeEvaluationOperationID || id == locationEvaluationOperationID ||
		id == geographicNameSearchOperationID || id == geographicNameResolutionOperationID
}

// requiresWellFormedBody reports whether route's operation carries personal
// input in a body whose raw bytes must be checked before decoding. Other
// operations keep the decoder's existing treatment of the same bytes.
func requiresWellFormedBody(route *routers.Route) bool {
	id := route.Operation.OperationID
	return id == geographicNameSearchOperationID || id == geographicNameResolutionOperationID
}

// readsWellFormedJSON reads r's already bounded body in full and reports
// whether it is valid UTF-8 holding exactly one JSON value. JSON decoding
// alone would replace invalid bytes with U+FFFD and ignore content after the
// first value, so a different text would reach the operation. The read bytes
// replace the body, so validation and generated decoding still see them.
func readsWellFormedJSON(r *http.Request) bool {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(data))
	r.GetBody = nil
	return utf8.Valid(data) && json.Valid(data)
}

// acceptsMaximumDurationSpelling reports whether the list operation's
// maximum duration, when present, occurs exactly once as one or more ASCII
// decimal digits naming an integer in 1..2147483647. Leading zeros are
// accepted. Inspect matching raw fields before decoding their values: URL.Query
// silently drops malformed fields, which would hide presence or repetition.
// Every other operation and parameter retains its existing validation.
func acceptsMaximumDurationSpelling(route *routers.Route, rawQuery string) bool {
	if route.Operation == nil || route.Operation.OperationID != listRoutesOperationID {
		return true
	}
	present := false
	for field := range strings.SplitSeq(rawQuery, "&") {
		rawName, _, _ := strings.Cut(field, "=")
		name, _ := url.QueryUnescape(rawName)
		if name != maximumDurationParameter {
			continue
		}
		if present {
			return false
		}
		present = true
		query, err := url.ParseQuery(field)
		if err != nil {
			return false
		}
		value := query.Get(maximumDurationParameter)
		if strings.TrimLeft(value, "0123456789") != "" {
			return false
		}
		minutes, err := strconv.ParseInt(value, 10, 32)
		if err != nil || minutes < 1 {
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
