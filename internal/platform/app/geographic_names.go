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

// errGeographicNameResolutionUnwired fails closed the resolution operation
// while no composition can serve it.
var errGeographicNameResolutionUnwired = errors.New("geographic name resolution is not composed")

// ResolveGeographicName fails closed with the transport's generic 500: the
// operation is registered in the contract but nothing composes it yet.
func (h apiHandler) ResolveGeographicName(context.Context, api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	return nil, errGeographicNameResolutionUnwired
}
