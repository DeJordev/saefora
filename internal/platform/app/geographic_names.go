package app

import (
	"context"
	"errors"

	api "github.com/DeJordev/saefora/internal/generated"
)

// errGeographicNameSearchUnwired fails closed a composition without
// geographic-name search, which must never answer the operation.
var errGeographicNameSearchUnwired = errors.New("geographic name search is not composed")

// SearchGeographicNames delegates to location-experience's search adapter,
// or fails closed with the transport's generic 500 when none was composed.
func (h apiHandler) SearchGeographicNames(ctx context.Context, request api.SearchGeographicNamesRequestObject) (api.SearchGeographicNamesResponseObject, error) {
	if h.searches == nil {
		return nil, errGeographicNameSearchUnwired
	}
	return h.searches.SearchGeographicNames(ctx, request)
}

// errGeographicNameResolutionUnwired fails closed a composition without
// geographic-name resolution, which must never answer the operation.
var errGeographicNameResolutionUnwired = errors.New("geographic name resolution is not composed")

// ResolveGeographicName delegates to location-experience's resolution adapter,
// or fails closed with the transport's generic 500 when none was composed.
func (h apiHandler) ResolveGeographicName(ctx context.Context, request api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	if h.resolutions == nil {
		return nil, errGeographicNameResolutionUnwired
	}
	return h.resolutions.ResolveGeographicName(ctx, request)
}
