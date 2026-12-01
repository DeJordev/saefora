package app

import (
	"context"
	"errors"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/health"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	observationapi "github.com/DeJordev/saefora/internal/observationhistory/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	evaluationapi "github.com/DeJordev/saefora/internal/routeexperience/publicapi"
	statusapi "github.com/DeJordev/saefora/internal/trustandmethodology/publicapi"
)

// apiHandler serves every API operation by delegating to the capability that
// owns it, so health and route-catalog never learn about each other.
type apiHandler struct {
	health.Handler
	statusapi.ForecastStatusHandler
	observations observationapi.Handler
	routes       publicapi.Handler
	// evaluations is nil when composed without route evaluation, which must
	// then fail closed.
	evaluations *evaluationapi.Handler
	// locations is nil when composed without location evaluation, which
	// must then fail closed.
	locations *locationapi.Handler
	// searches is nil when composed without geographic-name search, which
	// must then fail closed.
	searches *locationapi.SearchHandler
	// resolutions is nil when composed without geographic-name resolution,
	// which must then fail closed.
	resolutions *locationapi.ResolutionHandler
}

// Option composes an optional operation into the strict API.
type Option func(*apiHandler)

// WithLocationEvaluation answers location evaluations through locations.
// Its copies share one admission limit, so a composition constructs it once.
func WithLocationEvaluation(locations locationapi.Handler) Option {
	return func(h *apiHandler) { h.locations = &locations }
}

// WithGeographicNameSearch answers geographic-name searches through searches.
// Its copies share one admission limit, which a composition also gives name
// resolution, so it constructs that limit once.
func WithGeographicNameSearch(searches locationapi.SearchHandler) Option {
	return func(h *apiHandler) { h.searches = &searches }
}

// WithGeographicNameResolution answers selected-name resolutions through
// resolutions. Its copies share one admission limit, which a composition also
// gives name search, so it constructs that limit once.
func WithGeographicNameResolution(resolutions locationapi.ResolutionHandler) Option {
	return func(h *apiHandler) { h.resolutions = &resolutions }
}

func compose(handler apiHandler, options []Option) api.StrictServerInterface {
	for _, option := range options {
		option(&handler)
	}
	return handler
}

// NewHandler composes the strict API from its capability handlers: health
// checks through checker, route detail through routes and route summaries
// through list. It wires no route evaluation; production composes with
// NewHandlerWithEvaluation. Without WithLocationEvaluation,
// WithGeographicNameSearch or WithGeographicNameResolution among options, that
// operation fails closed.
func NewHandler(checker health.DependencyChecker, routes *publicroute.UseCase, list *publicroute.ListUseCase,
	options ...Option) api.StrictServerInterface {
	return compose(apiHandler{Handler: health.NewHandler(checker), routes: publicapi.NewHandler(routes, list)}, options)
}

// NewHandlerWithEvaluation composes the strict API like NewHandler and also
// presents route evaluations through evaluations.
func NewHandlerWithEvaluation(checker health.DependencyChecker, routes *publicroute.UseCase, list *publicroute.ListUseCase,
	evaluations evaluationapi.Handler, options ...Option) api.StrictServerInterface {
	return compose(apiHandler{Handler: health.NewHandler(checker), routes: publicapi.NewHandler(routes, list), evaluations: &evaluations}, options)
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

// errLocationEvaluationUnwired fails closed a composition without location
// evaluation, which must never answer the operation.
var errLocationEvaluationUnwired = errors.New("location evaluation is not composed")

// EvaluateLocation delegates to location-experience's public adapter, or fails
// closed with the transport's generic 500 when none was composed.
func (h apiHandler) EvaluateLocation(ctx context.Context, request api.EvaluateLocationRequestObject) (api.EvaluateLocationResponseObject, error) {
	if h.locations == nil {
		return nil, errLocationEvaluationUnwired
	}
	return h.locations.EvaluateLocation(ctx, request)
}
