package app

import (
	"context"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/health"
	"github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// apiHandler serves every API operation by delegating to the capability that
// owns it, so health and route-catalog never learn about each other.
type apiHandler struct {
	health.Handler
	routes publicapi.Handler
}

// NewHandler composes the strict API from its capability handlers: health
// checks through checker and public routes through routes.
func NewHandler(checker health.DependencyChecker, routes *publicroute.UseCase) api.StrictServerInterface {
	return apiHandler{Handler: health.NewHandler(checker), routes: publicapi.NewHandler(routes)}
}

// GetRoute delegates to route-catalog's public handler.
func (h apiHandler) GetRoute(ctx context.Context, request api.GetRouteRequestObject) (api.GetRouteResponseObject, error) {
	return h.routes.GetRoute(ctx, request)
}
