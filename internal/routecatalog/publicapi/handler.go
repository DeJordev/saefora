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
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	api "github.com/DeJordev/saefora/internal/generated"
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
	return api.GetRoute200JSONResponse{
		Body:    RouteDetail(route),
		Headers: api.GetRoute200ResponseHeaders{CacheControl: cacheControlNoStore},
	}, nil
}

// RouteDetail is the public detail of route as every operation presents it:
// reviewed localized text, attribution, access review day, 1-based evaluation
// points and the complete track as a GeoJSON LineString. It is the single
// projection of a published route, reused by consumers that embed one.
func RouteDetail(route publicroute.Route) api.RouteDetail {
	points := make([]api.EvaluationPoint, len(route.Points))
	for i, p := range route.Points {
		points[i] = api.EvaluationPoint{
			Order:          p.Order,
			Latitude:       p.Coordinate.Latitude,
			Longitude:      p.Coordinate.Longitude,
			AltitudeMeters: p.AltitudeMeters,
		}
	}
	// GeoJSON positions are [longitude, latitude].
	positions := make([][]float64, len(route.Track))
	for i, c := range route.Track {
		positions[i] = []float64{c.Longitude, c.Latitude}
	}
	return api.RouteDetail{
		Id:                      route.ID,
		Name:                    api.LocalizedText{Gl: route.Name.GL, Es: route.Name.ES},
		ShortDescription:        api.LocalizedText{Gl: route.ShortDescription.GL, Es: route.ShortDescription.ES},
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
		EvaluationPoints: points,
		Track:            api.LineString{Type: api.LineStringTypeLineString, Coordinates: positions},
	}
}
