package publicapi

import (
	"context"
	"errors"
	"fmt"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// errResolutionFailed replaces an unexpected resolution error, whose cause may
// name the identifier or an upstream request, so no private detail is returned.
var errResolutionFailed = errors.New("geographic name resolution failed")

// Resolver resolves one explicitly selected geographic name within its own
// budget; resolve.Resolver implements it.
type Resolver interface {
	Resolve(ctx context.Context, selection locationexperience.GeographicNameSelection) (locationexperience.GeographicNameResolution, error)
}

// ResolutionHandler answers the generated geographic-name resolution
// operation. Its copies share the injected limit, which a composition also
// shares with name search, so it constructs both from one searchlimit.New
// value. It logs nothing: resolution adds no operational event.
type ResolutionHandler struct {
	resolver Resolver
	limit    searchlimit.Limit
}

// NewResolutionHandler returns a ResolutionHandler that resolves through
// resolver within limit. A zero limit admits nothing, so every valid
// resolution is answered as busy.
func NewResolutionHandler(resolver Resolver, limit searchlimit.Limit) ResolutionHandler {
	return ResolutionHandler{resolver: resolver, limit: limit}
}

// ResolveGeographicName validates the selection before any effect, then admits
// the resolution without waiting, or refuses it as busy, and holds its slot
// through resolution and projection. It answers 200 with the representative
// point, also outside Galicia because eligibility belongs to the later
// confirmation, 404 result_unavailable for an absent or unusable result and 503
// source_unavailable for a source failure or the expiry of the resolver's own
// budget. It returns an error, for the transport's generic 500, for a defect or
// for the caller's cancellation or deadline, which prevail over any later
// outcome, busy included. No enclosing timeout is added here.
func (h ResolutionHandler) ResolveGeographicName(ctx context.Context, request api.ResolveGeographicNameRequestObject) (api.ResolveGeographicNameResponseObject, error) {
	selection, valid := parseSelection(request.Body)
	if !valid {
		return resolutionInvalid(), nil
	}
	var response api.ResolveGeographicNameResponseObject
	err := h.limit.Do(ctx, func(ctx context.Context) error {
		var err error
		response, err = h.resolve(ctx, selection)
		return err
	})
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("geographic name resolution interrupted: %w", ctxErr)
	}
	if errors.Is(err, searchlimit.ErrBusy) {
		return resolutionUnavailable(api.GeographicNameResolutionApiErrorCodeBusy), nil
	}
	return response, err
}

func (h ResolutionHandler) resolve(ctx context.Context, selection locationexperience.GeographicNameSelection) (api.ResolveGeographicNameResponseObject, error) {
	resolution, err := h.resolver.Resolve(ctx, selection)
	switch {
	case errors.Is(err, locationexperience.ErrResultUnavailable):
		return api.ResolveGeographicName404JSONResponse{
			Body:    api.GeographicNameResolutionApiError{Code: api.GeographicNameResolutionApiErrorCodeResultUnavailable},
			Headers: api.ResolveGeographicName404ResponseHeaders{CacheControl: cacheControlNoStore}}, nil
	case errors.Is(err, locationexperience.ErrResolutionUnavailable):
		return resolutionUnavailable(api.GeographicNameResolutionApiErrorCodeSourceUnavailable), nil
	case err != nil:
		return nil, errResolutionFailed
	}
	body, err := ResolutionResponse(selection, resolution)
	if err != nil {
		return nil, fmt.Errorf("present geographic name resolution: %w", err)
	}
	return api.ResolveGeographicName200JSONResponse{Body: body,
		Headers: api.ResolveGeographicName200ResponseHeaders{CacheControl: cacheControlNoStore}}, nil
}

// parseSelection returns the requested selection, reporting false for a
// missing body, an unknown source variant or an identifier outside its
// source's grammar. It keeps the identifier exactly as supplied.
func parseSelection(body *api.GeographicNameResolutionRequest) (locationexperience.GeographicNameSelection, bool) {
	if body == nil {
		return locationexperience.GeographicNameSelection{}, false
	}
	value, err := body.ValueByDiscriminator()
	if err != nil {
		return locationexperience.GeographicNameSelection{}, false
	}
	var selection locationexperience.GeographicNameSelection
	switch variant := value.(type) {
	case api.PopulationGeographicNameSelection:
		selection = locationexperience.GeographicNameSelection{Source: locationexperience.SourceCartoCiudadPopulation, ID: variant.Id}
	case api.NGBEGeographicNameSelection:
		selection = locationexperience.GeographicNameSelection{Source: locationexperience.SourceNGBE, ID: variant.Id}
	}
	return selection, selection.Validate() == nil
}

func resolutionInvalid() api.ResolveGeographicName400JSONResponse {
	return api.ResolveGeographicName400JSONResponse{
		Body:    api.GeographicNameResolutionApiError{Code: api.GeographicNameResolutionApiErrorCodeInvalidRequest},
		Headers: api.ResolveGeographicName400ResponseHeaders{CacheControl: cacheControlNoStore}}
}

func resolutionUnavailable(code api.GeographicNameResolutionApiErrorCode) api.ResolveGeographicName503JSONResponse {
	return api.ResolveGeographicName503JSONResponse{Body: api.GeographicNameResolutionApiError{Code: code},
		Headers: api.ResolveGeographicName503ResponseHeaders{CacheControl: cacheControlNoStore}}
}
