package app

import (
	"context"
	"errors"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/health"
	"github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	evaluationapi "github.com/DeJordev/saefora/internal/routeexperience/publicapi"
)

// apiHandler serves every API operation by delegating to the capability that
// owns it, so health and route-catalog never learn about each other.
type apiHandler struct {
	health.Handler
	routes publicapi.Handler
	// evaluations is nil when composed without route evaluation, which must
	// then fail closed.
	evaluations *evaluationapi.Handler
}

// NewHandler composes the strict API from its capability handlers: health
// checks through checker, route detail through routes and route summaries
// through list. It wires no route evaluation; production composes with
// NewHandlerWithEvaluation.
func NewHandler(checker health.DependencyChecker, routes *publicroute.UseCase, list *publicroute.ListUseCase) api.StrictServerInterface {
	return apiHandler{Handler: health.NewHandler(checker), routes: publicapi.NewHandler(routes, list)}
}

// NewHandlerWithEvaluation composes the strict API like NewHandler and also
// presents route evaluations through evaluations.
func NewHandlerWithEvaluation(checker health.DependencyChecker, routes *publicroute.UseCase, list *publicroute.ListUseCase,
	evaluations evaluationapi.Handler) api.StrictServerInterface {
	return apiHandler{Handler: health.NewHandler(checker), routes: publicapi.NewHandler(routes, list), evaluations: &evaluations}
}

// ListRoutes delegates to route-catalog's public handler.
func (h apiHandler) ListRoutes(ctx context.Context, request api.ListRoutesRequestObject) (api.ListRoutesResponseObject, error) {
	return h.routes.ListRoutes(ctx, request)
}

// GetRoute delegates to route-catalog's public handler.
func (h apiHandler) GetRoute(ctx context.Context, request api.GetRouteRequestObject) (api.GetRouteResponseObject, error) {
	return h.routes.GetRoute(ctx, request)
}

// errRouteEvaluationUnwired fails closed a composition without route
// evaluation, which must never answer the operation.
var errRouteEvaluationUnwired = errors.New("route evaluation is not composed")

// GetRouteEvaluation delegates to route-experience's public adapter, or fails
// closed with the transport's generic 500 when none was composed.
func (h apiHandler) GetRouteEvaluation(ctx context.Context, request api.GetRouteEvaluationRequestObject) (api.GetRouteEvaluationResponseObject, error) {
	if h.evaluations == nil {
		return nil, errRouteEvaluationUnwired
	}
	return h.evaluations.GetRouteEvaluation(ctx, request)
}

// errLocationEvaluationUnwired fails closed the location operation until a
// location consultation is composed; no composition provides one yet.
var errLocationEvaluationUnwired = errors.New("location evaluation is not composed")

// EvaluateLocation fails closed with the transport's generic 500, because no
// composition wires a location consultation yet.
func (apiHandler) EvaluateLocation(context.Context, api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	return nil, errLocationEvaluationUnwired
}
