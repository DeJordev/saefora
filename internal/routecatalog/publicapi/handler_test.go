package publicapi_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	api "github.com/DeJordev/saefora/internal/generated"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publicapi"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

var routeID = uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")

type stubReader struct {
	record publicroute.Record
	err    error
}

func (s stubReader) ReadPublicRoute(context.Context, uuid.UUID, time.Time) (publicroute.Record, error) {
	return s.record, s.err
}

func ptr[T any](v T) *T { return &v }

func handlerFor(reader publicroute.Reader) publicapi.Handler {
	return publicapi.NewHandler(publicroute.NewUseCase(reader, time.Now), nil)
}

func record() publicroute.Record {
	return publicroute.Record{
		RouteID:                 routeID,
		NameGL:                  "Ruta do Tambre",
		ShortDescriptionGL:      "Ruta pola beira do río.",
		NameES:                  ptr("Ruta del Tambre"),
		ShortDescriptionES:      ptr("Ruta por la orilla del río."),
		SpanishReviewStatus:     ptr("reviewed"),
		DistanceMeters:          1234.5,
		EditorialAscentMeters:   ptr(80.0),
		IntendedDurationMinutes: 185,
		Author:                  "Comunidade de Montes",
		Source:                  "Federación Galega",
		RightsBasis:             "express_permission",
		PublicAttribution:       "Comunidade de Montes",
		AccessReviewedOn:        time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC),
		Points: []publicroute.RecordPoint{
			{Ordinal: 0, GPXIndex: 0, GPXElevationMeters: ptr(300.0)},
			{Ordinal: 1, GPXIndex: 2},
			{Ordinal: 2, GPXIndex: 3, EditorialAltitudeMeters: ptr(330.0)},
		},
		Track: []routecatalog.Coordinate{
			{Latitude: 42.60, Longitude: -8.20},
			{Latitude: 42.61, Longitude: -8.21},
			{Latitude: 42.62, Longitude: -8.22},
			{Latitude: 42.63, Longitude: -8.23},
		},
	}
}

func TestGetRouteMapsThePublicDetailToTheContract(t *testing.T) {
	response, err := handlerFor(stubReader{record: record()}).GetRoute(context.Background(), api.GetRouteRequestObject{RouteId: routeID})
	if err != nil {
		t.Fatalf("get route: %v", err)
	}

	want := api.GetRoute200JSONResponse{
		Headers: api.GetRoute200ResponseHeaders{CacheControl: "no-store"},
		Body: api.RouteDetail{
			Id:                      routeID,
			Name:                    api.LocalizedText{Gl: "Ruta do Tambre", Es: ptr("Ruta del Tambre")},
			ShortDescription:        api.LocalizedText{Gl: "Ruta pola beira do río.", Es: ptr("Ruta por la orilla del río.")},
			DistanceMeters:          1234.5,
			AscentMeters:            80,
			IntendedDurationMinutes: 185,
			Rights: api.RouteRights{
				Author:            "Comunidade de Montes",
				Source:            "Federación Galega",
				RightsBasis:       api.ExpressPermission,
				PublicAttribution: "Comunidade de Montes",
			},
			AccessReviewedOn: openapi_types.Date{Time: time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC)},
			EvaluationPoints: []api.EvaluationPoint{
				{Order: 1, Latitude: 42.60, Longitude: -8.20, AltitudeMeters: ptr(300.0)},
				{Order: 2, Latitude: 42.62, Longitude: -8.22},
				{Order: 3, Latitude: 42.63, Longitude: -8.23, AltitudeMeters: ptr(330.0)},
			},
			Track: api.LineString{
				Type:        api.LineStringTypeLineString,
				Coordinates: [][]float64{{-8.20, 42.60}, {-8.21, 42.61}, {-8.22, 42.62}, {-8.23, 42.63}},
			},
		},
	}
	if !reflect.DeepEqual(response, want) {
		t.Fatalf("response =\n%+v\nwant\n%+v", response, want)
	}
}

func TestGetRouteAnswersTheDocumentedNotFound(t *testing.T) {
	response, err := handlerFor(stubReader{err: publicroute.ErrNotFound}).GetRoute(context.Background(), api.GetRouteRequestObject{RouteId: routeID})
	if err != nil {
		t.Fatalf("get route: %v", err)
	}

	want := api.GetRoute404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse{
		Body:    api.ApiError{Code: api.ApiErrorCodeNotFound},
		Headers: api.NotFoundResponseHeaders{CacheControl: "no-store"},
	}}
	if !reflect.DeepEqual(response, want) {
		t.Fatalf("response = %+v, want %+v", response, want)
	}
}

// Any other failure is returned for the transport's generic 500, which
// never carries the cause.
func TestGetRouteReturnsOtherFailuresToTheTransport(t *testing.T) {
	for name, reader := range map[string]stubReader{
		"storage failure": {err: errors.New("connection reset")},
		"corrupt data":    {record: publicroute.Record{RouteID: routeID}},
	} {
		t.Run(name, func(t *testing.T) {
			response, err := handlerFor(reader).GetRoute(context.Background(), api.GetRouteRequestObject{RouteId: routeID})
			if err == nil || response != nil {
				t.Fatalf("response %+v, err %v; want only an error", response, err)
			}
		})
	}
}
