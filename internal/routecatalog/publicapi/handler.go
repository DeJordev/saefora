// Package publicapi serves route-catalog's public HTTP operations by mapping
// the publicroute use cases onto the generated API contract.
//
// It owns only the translation between domain results and generated types:
// eligibility, request validation and the public presentation rules stay in
// publicroute, and the transport's generic 500 answers every failure other
// than a missing route or an invalid list request.
package publicapi

import (
	"context"
	"errors"
	"fmt"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

const cacheControlNoStore = "no-store"

// routeReadTimeout bounds pool acquisition and queries, leaving time to render
// the response before the transport's ten-second write deadline.
const routeReadTimeout = 5 * time.Second

// Handler implements the generated strict route operations.
type Handler struct {
	routes *publicroute.UseCase
	list   *publicroute.ListUseCase
}

// NewHandler returns a Handler that reads route detail through routes and
// pages of summaries through list.
func NewHandler(routes *publicroute.UseCase, list *publicroute.ListUseCase) Handler {
	return Handler{routes: routes, list: list}
}

// GetRoute answers the public detail of an eligible route, the documented 404
// for any route without one, or an error for the transport's generic 500.
func (h Handler) GetRoute(ctx context.Context, request api.GetRouteRequestObject) (api.GetRouteResponseObject, error) {
	ctx, cancel := context.WithTimeout(ctx, routeReadTimeout)
	defer cancel()
	route, err := h.routes.Get(ctx, request.RouteId)
	if errors.Is(err, publicroute.ErrNotFound) {
		return api.GetRoute404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{
			Body:    api.ApiError{Code: api.ApiErrorCodeNotFound},
			Headers: api.NotFoundResponseHeaders{CacheControl: cacheControlNoStore},
		}}, nil
	}
	if err != nil {
		return nil, err
	}
	detail, err := RouteDetail(route)
	if err != nil {
		return nil, err
	}
	return api.GetRoute200JSONResponse{
		Body:    detail,
		Headers: api.GetRoute200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

// RouteDetail is the public detail of route as every operation presents it,
// in the variant its origin names: attribution, 1-based evaluation points and
// the complete track as a GeoJSON LineString, with reviewed localized text and
// an access review day on a manual route or its source on a synced one. It is
// the single projection of a published route, reused by consumers that embed
// one. It fails only when a value cannot be encoded.
func RouteDetail(route publicroute.Route) (api.RouteDetail, error) {
	var detail api.RouteDetail
	var err error
	if route.Synced != nil {
		err = detail.FromSyncedRouteDetail(syncedDetail(route, *route.Synced))
	} else {
		err = detail.FromManualRouteDetail(manualDetail(route))
	}
	return detail, encoded(err)
}

// encoded reports a route variant that could not be encoded, such as one
// holding a non-finite number.
func encoded(err error) error {
	if err != nil {
		return fmt.Errorf("encode public route: %w", err)
	}
	return nil
}

func manualDetail(route publicroute.Route) api.ManualRouteDetail {
	return api.ManualRouteDetail{
		Id:                      route.ID,
		Origin:                  api.ManualRouteDetailOriginManual,
		Name:                    localizedText(route.Name),
		ShortDescription:        localizedText(route.ShortDescription),
		DistanceMeters:          route.DistanceMeters,
		AscentMeters:            route.AscentMeters,
		IntendedDurationMinutes: route.IntendedDurationMinutes,
		Rights: api.RouteRights{
			Author:            route.Rights.Author,
			Source:            route.Rights.Source,
			RightsBasis:       api.RouteRightsRightsBasis(route.Rights.Basis),
			PublicAttribution: route.Rights.PublicAttribution,
		},
		AccessReviewedOn: openapi_types.Date{Time: route.AccessReviewedOn},
		Municipalities:   municipalities(route.Municipalities),
		EvaluationPoints: evaluationPoints(route.Points),
		Track:            lineString(route.Track),
	}
}

func syncedDetail(route publicroute.Route, synced publicroute.SyncedContent) api.SyncedRouteDetail {
	return api.SyncedRouteDetail{
		Id:                      route.ID,
		Origin:                  api.SyncedRouteDetailOriginSynced,
		Name:                    sourceName(synced.Name),
		DisplayName:             synced.DisplayName,
		Camino:                  camino(synced.Camino),
		ShortDescription:        sourceDescription(synced.DescriptionGL),
		DistanceMeters:          route.DistanceMeters,
		AscentMeters:            route.AscentMeters,
		IntendedDurationMinutes: route.IntendedDurationMinutes,
		Rights: api.SyncedRouteRights{
			Author:            route.Rights.Author,
			Source:            route.Rights.Source,
			RightsBasis:       api.SyncedRouteRightsRightsBasis(route.Rights.Basis),
			PublicAttribution: route.Rights.PublicAttribution,
		},
		Source:           routeSource(synced.Source),
		Municipalities:   municipalities(route.Municipalities),
		EvaluationPoints: evaluationPoints(route.Points),
		Track:            lineString(route.Track),
	}
}

func routeSource(source publicroute.Source) api.RouteSource {
	projected := api.RouteSource{
		Provider:       api.RouteSourceProvider(source.Provider),
		Url:            source.URL,
		License:        source.License,
		LicenseUrl:     source.LicenseURL,
		Attribution:    source.Attribution,
		AttributionUrl: source.AttributionURL,
		ExtractedOn:    openapi_types.Date{Time: source.ExtractedOn},
		UpdatedOn:      openapi_types.Date{Time: source.UpdatedOn},
		UpdatedOnKind:  api.RouteSourceUpdatedOnKind(source.UpdatedOnKind),
		DurationKind:   api.RouteSourceDurationKind(source.DurationKind),
		ElevationSource: api.ElevationSource{
			Model:       source.Elevation.Model,
			License:     source.Elevation.License,
			LicenseUrl:  source.Elevation.LicenseURL,
			Attribution: source.Elevation.Attribution,
		},
	}
	if source.Character != "" {
		character := api.RouteSourceCharacter(source.Character)
		projected.Character = &character
	}
	return projected
}

func localizedText(text publicroute.Text) api.LocalizedText {
	return api.LocalizedText{Gl: text.GL, Es: text.ES}
}

func sourceName(name publicroute.SourceName) api.SourceName {
	return api.SourceName{Text: name.Text, Lang: api.SourceNameLang(name.Lang)}
}

// camino is nil for a route that is not a stage of a known Camiño.
func camino(code string) *api.Camino {
	if code == "" {
		return nil
	}
	projected := api.Camino(code)
	return &projected
}

// sourceDescription is nil when the source has no Galician description.
func sourceDescription(descriptionGL *string) *api.LocalizedText {
	if descriptionGL == nil {
		return nil
	}
	return &api.LocalizedText{Gl: *descriptionGL}
}

func evaluationPoints(points []publicroute.Point) []api.EvaluationPoint {
	projected := make([]api.EvaluationPoint, len(points))
	for i, p := range points {
		projected[i] = api.EvaluationPoint{
			Order:          p.Order,
			Latitude:       p.Coordinate.Latitude,
			Longitude:      p.Coordinate.Longitude,
			AltitudeMeters: p.AltitudeMeters,
		}
	}
	return projected
}

// municipalities is nil for an unassigned route, which omits its territory.
func municipalities(crossed []publicroute.Municipality) *[]api.RouteMunicipality {
	if len(crossed) == 0 {
		return nil
	}
	projected := make([]api.RouteMunicipality, len(crossed))
	for i, m := range crossed {
		projected[i] = api.RouteMunicipality{Code: m.Code, Name: m.Name, Province: m.Province}
	}
	return &projected
}

// lineString positions are GeoJSON [longitude, latitude].
func lineString(track []routecatalog.Coordinate) api.LineString {
	positions := make([][]float64, len(track))
	for i, c := range track {
		positions[i] = []float64{c.Longitude, c.Latitude}
	}
	return api.LineString{Type: api.LineStringTypeLineString, Coordinates: positions}
}
