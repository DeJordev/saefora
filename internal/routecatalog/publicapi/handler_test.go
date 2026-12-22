package publicapi_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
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

	want := api.ManualRouteDetail{
		Id:                      routeID,
		Origin:                  api.ManualRouteDetailOriginManual,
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
		EvaluationPoints: wantPoints(),
		Track:            wantTrack(),
	}
	got, err := detailOf(t, response).AsManualRouteDetail()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("detail =\n%+v, %v\nwant\n%+v", got, err, want)
	}
}

// detailOf returns the route of a no-store 200.
func detailOf(t *testing.T, response api.GetRouteResponseObject) api.RouteDetail {
	t.Helper()
	ok, is200 := response.(api.GetRoute200JSONResponse)
	if !is200 || ok.Headers.CacheControl != "no-store" {
		t.Fatalf("response = %+v, want a no-store 200", response)
	}
	return ok.Body
}

func wantPoints() []api.EvaluationPoint {
	return []api.EvaluationPoint{
		{Order: 1, Latitude: 42.60, Longitude: -8.20, AltitudeMeters: ptr(300.0)},
		{Order: 2, Latitude: 42.62, Longitude: -8.22},
		{Order: 3, Latitude: 42.63, Longitude: -8.23, AltitudeMeters: ptr(330.0)},
	}
}

func wantTrack() api.LineString {
	return api.LineString{
		Type:        api.LineStringTypeLineString,
		Coordinates: [][]float64{{-8.20, 42.60}, {-8.21, 42.61}, {-8.22, 42.62}, {-8.23, 42.63}},
	}
}

// syncedRecord is record without manual content, as a tourist stage whose
// source dates its file and gives no Galician description.
func syncedRecord() publicroute.Record {
	manual := record()
	return publicroute.Record{
		RouteID: routeID, DistanceMeters: manual.DistanceMeters, CalculatedAscentMeters: ptr(80.0),
		IntendedDurationMinutes: manual.IntendedDurationMinutes, Points: manual.Points, Track: manual.Track,
		Synced: &publicroute.SyncedContent{
			SyncedText: publicroute.NewSyncedText(publicroute.SourceName{Text: "Sigüeiro-Santiago", Lang: "und"}, "xunta", "0049/e05", nil),
			Source: publicroute.Source{
				Provider: "xunta", URL: "https://source.example/0049",
				License: "CC BY-SA 4.0", LicenseURL: "https://license.example",
				Attribution: "Fonte dos datos: Xunta de Galicia", AttributionURL: "https://attribution.example",
				Author:      "Turismo de Galicia",
				ExtractedOn: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
				UpdatedOn:   time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC), UpdatedOnKind: "source_file",
				DurationKind: "estimated", Character: "tourist_route",
				Elevation: publicroute.ElevationSource{
					Model: "IGN MDT25", License: "CC BY 4.0",
					LicenseURL: "https://elevation.example", Attribution: "scne.es",
				},
			},
		},
	}
}

func TestGetRouteMapsASyncedDetailToTheContract(t *testing.T) {
	want := api.SyncedRouteDetail{
		Id:                      routeID,
		Origin:                  api.SyncedRouteDetailOriginSynced,
		Name:                    api.SourceName{Text: "Sigüeiro-Santiago", Lang: api.Und},
		DisplayName:             "Sigüeiro – Santiago",
		Camino:                  ptr(api.Ingles),
		DistanceMeters:          1234.5,
		AscentMeters:            80,
		IntendedDurationMinutes: 185,
		Rights: api.SyncedRouteRights{
			Author:            "Turismo de Galicia",
			Source:            "https://source.example/0049",
			RightsBasis:       api.OpenLicense,
			PublicAttribution: "Fonte dos datos: Xunta de Galicia",
		},
		Source: api.RouteSource{
			Provider: api.Xunta, Url: "https://source.example/0049",
			License: "CC BY-SA 4.0", LicenseUrl: "https://license.example",
			Attribution: "Fonte dos datos: Xunta de Galicia", AttributionUrl: "https://attribution.example",
			ExtractedOn:   openapi_types.Date{Time: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)},
			UpdatedOn:     openapi_types.Date{Time: time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)},
			UpdatedOnKind: api.SourceFile, DurationKind: api.Estimated, Character: ptr(api.TouristRoute),
			ElevationSource: api.ElevationSource{
				Model: "IGN MDT25", License: "CC BY 4.0",
				LicenseUrl: "https://elevation.example", Attribution: "scne.es",
			},
		},
		EvaluationPoints: wantPoints(),
		Track:            wantTrack(),
	}
	described := syncedRecord()
	described.Synced.DescriptionGL, described.Synced.Source.Character = ptr("Descrición da fonte."), ""
	wantDescribed := want
	wantDescribed.ShortDescription, wantDescribed.Source.Character = &api.LocalizedText{Gl: "Descrición da fonte."}, nil

	for name, tc := range map[string]struct {
		record publicroute.Record
		want   api.SyncedRouteDetail
	}{
		"tourist stage without description": {syncedRecord(), want},
		"described route":                   {described, wantDescribed},
	} {
		t.Run(name, func(t *testing.T) {
			response, err := handlerFor(stubReader{record: tc.record}).GetRoute(context.Background(), api.GetRouteRequestObject{RouteId: routeID})
			if err != nil {
				t.Fatalf("get route: %v", err)
			}
			got, err := detailOf(t, response).AsSyncedRouteDetail()
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("detail =\n%+v, %v\nwant\n%+v", got, err, tc.want)
			}
		})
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

// unencodableRecord has a distance JSON cannot carry.
func unencodableRecord() publicroute.Record {
	r := record()
	r.DistanceMeters = math.NaN()
	return r
}

// Any other failure is returned for the transport's generic 500, which
// never carries the cause.
func TestGetRouteReturnsOtherFailuresToTheTransport(t *testing.T) {
	for name, reader := range map[string]stubReader{
		"storage failure": {err: errors.New("connection reset")},
		"corrupt data":    {record: publicroute.Record{RouteID: routeID}},
		"unencodable":     {record: unencodableRecord()},
	} {
		t.Run(name, func(t *testing.T) {
			response, err := handlerFor(reader).GetRoute(context.Background(), api.GetRouteRequestObject{RouteId: routeID})
			if err == nil || response != nil {
				t.Fatalf("response %+v, err %v; want only an error", response, err)
			}
		})
	}
}

func TestRouteDetailCarriesTheMunicipalitiesOfEitherOrigin(t *testing.T) {
	want := `"municipalities":[{"code":"15078","name":"Santiago de Compostela","province":"A Coruña"}]`
	municipalities := []publicroute.Municipality{{Code: "15078", Name: "Santiago de Compostela", Province: "A Coruña"}}
	synced := publicroute.Route{Synced: syncedRecord().Synced, Municipalities: municipalities}
	for name, route := range map[string]publicroute.Route{"manual": {Municipalities: municipalities}, "synced": synced} {
		detail, err := publicapi.RouteDetail(route)
		if err != nil {
			t.Fatalf("%s: RouteDetail() error = %v", name, err)
		}
		body, err := detail.MarshalJSON()
		if err != nil || !strings.Contains(string(body), want) {
			t.Fatalf("%s: body = %s, error = %v", name, body, err)
		}
	}
	detail, err := publicapi.RouteDetail(publicroute.Route{})
	if err != nil {
		t.Fatalf("RouteDetail() error = %v", err)
	}
	if body, err := detail.MarshalJSON(); err != nil || strings.Contains(string(body), "municipalities") {
		t.Fatalf("unassigned body = %s, error = %v", body, err)
	}
}
