package contract_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

var (
	publishedRouteID   = uuid.MustParse("6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10")
	unpublishedRouteID = uuid.MustParse("2d6e4b11-0c55-4f0e-8a3a-7b9b5c1e2f30")
	syncedRouteID      = uuid.MustParse("4c7a1d90-5b1e-4a35-8f0d-3e2b9a6c7d10")
	bareSyncedRouteID  = uuid.MustParse("5d8b2ea1-6c2f-4b46-9a1e-4f3cab7d8e21")
	brokenRouteID      = uuid.MustParse("0b8c9e57-3f43-4a3e-9d2e-6f7c1b2a4d90")
)

// routeTable answers publishedRouteID and syncedRouteID with complete records
// that exercise every optional field, bareSyncedRouteID with none of them,
// brokenRouteID with a storage failure and every other id with ErrNotFound.
type routeTable struct{}

func (routeTable) ReadPublicRoute(_ context.Context, id uuid.UUID, _ time.Time) (publicroute.Record, error) {
	switch id {
	case publishedRouteID:
		return publishedRecord(), nil
	case syncedRouteID:
		return syncedRecord(), nil
	case bareSyncedRouteID:
		bare := syncedRecord()
		bare.Synced.DescriptionGL, bare.Synced.Source.Character, bare.Municipalities = nil, "", nil
		return bare, nil
	case brokenRouteID:
		return publicroute.Record{}, errors.New("private storage failure")
	default:
		return publicroute.Record{}, publicroute.ErrNotFound
	}
}

func publishedRecord() publicroute.Record {
	nameES, descriptionES, reviewed := "Ruta del Tambre", "Ruta por la orilla del río.", "reviewed"
	ascent, altitude := 40.0, 310.0
	return publicroute.Record{
		RouteID: publishedRouteID, NameGL: "Ruta do Tambre", ShortDescriptionGL: "Ruta pola beira do río.",
		NameES: &nameES, ShortDescriptionES: &descriptionES, SpanishReviewStatus: &reviewed,
		DistanceMeters: 1234.5, CalculatedAscentMeters: &ascent, IntendedDurationMinutes: 185,
		Author: "Comunidade de Montes", Source: "Federación Galega", RightsBasis: "license",
		PublicAttribution: "Comunidade de Montes (CC-BY-SA 4.0)",
		AccessReviewedOn:  time.Date(2026, 9, 20, 0, 0, 0, 0, time.UTC),
		Points: []publicroute.RecordPoint{
			{Ordinal: 0, GPXIndex: 0}, {Ordinal: 1, GPXIndex: 1, EditorialAltitudeMeters: &altitude}, {Ordinal: 2, GPXIndex: 2},
		},
		Track: []routecatalog.Coordinate{
			{Latitude: 42.60, Longitude: -8.20}, {Latitude: 42.61, Longitude: -8.21}, {Latitude: 42.62, Longitude: -8.22},
		},
		Municipalities: []publicroute.Municipality{
			{Code: "15078", Name: "Santiago de Compostela", Province: "A Coruña"},
			{Code: "36024", Name: "Lalín", Province: "Pontevedra"},
		},
	}
}

// syncedRecord is publishedRecord with a source's content in place of the
// manual one.
func syncedRecord() publicroute.Record {
	manual, description := publishedRecord(), "Descrición da fonte."
	day := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	return publicroute.Record{
		RouteID: syncedRouteID, DistanceMeters: manual.DistanceMeters, CalculatedAscentMeters: manual.CalculatedAscentMeters,
		IntendedDurationMinutes: manual.IntendedDurationMinutes, Points: manual.Points, Track: manual.Track,
		Municipalities: manual.Municipalities,
		Synced: &publicroute.SyncedContent{
			SyncedText: publicroute.NewSyncedText(
				publicroute.SourceName{Text: "Sigüeiro-Santiago", Lang: "und"}, "xunta", "0049/e05", &description,
			),
			Source: publicroute.Source{
				Provider: "xunta", URL: "https://source.example/0049",
				License: "CC BY-SA 4.0", LicenseURL: "https://license.example",
				Attribution: "Fonte dos datos: Xunta de Galicia", AttributionURL: "https://attribution.example",
				Author: "Turismo de Galicia", ExtractedOn: day, UpdatedOn: day, UpdatedOnKind: "extraction",
				DurationKind: "declared", Character: "tourist_route",
				Elevation: publicroute.ElevationSource{
					Model: "IGN MDT25", License: "CC BY 4.0", LicenseURL: "https://elevation.example", Attribution: "scne.es",
				},
			},
		},
	}
}

func TestServedSyncedRoutesSatisfyTheContract(t *testing.T) {
	for _, id := range []uuid.UUID{syncedRouteID, bareSyncedRouteID} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+id.String(), nil)
		response := serve(t, readyChecker{}, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"origin":"synced"`) {
			t.Fatalf("response = %d %s, want a synced route", response.Code, response.Body)
		}
		if err := validateResponse(t, request, response.Code, response.Header(), response.Body.Bytes()); err != nil {
			t.Fatalf("served response does not satisfy the contract: %v", err)
		}
	}
}

// Each origin keeps its own required and excluded fields, so a client can
// rely on the branch that origin names.
func TestRouteDetailOfOneOriginWithFieldsOfTheOtherFailsValidation(t *testing.T) {
	served := serve(t, readyChecker{}, httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+bareSyncedRouteID.String(), nil)).Body.String()
	manual := routeDetailWith("")
	for name, body := range map[string]string{
		"manual without origin":                 strings.Replace(manual, `"origin":"manual",`, "", 1),
		"manual without description":            strings.Replace(manual, `"shortDescription":{"gl":"Ruta pola beira do río."},`, "", 1),
		"manual without access review":          strings.Replace(manual, `"accessReviewedOn":"2026-09-20",`, "", 1),
		"manual with an open license basis":     strings.Replace(manual, `"rightsBasis":"license"`, `"rightsBasis":"open_license"`, 1),
		"manual labelled synced":                strings.Replace(manual, `"origin":"manual"`, `"origin":"synced"`, 1),
		"synced labelled manual":                strings.Replace(served, `"origin":"synced"`, `"origin":"manual"`, 1),
		"synced with an access review":          strings.Replace(served, `"origin"`, `"accessReviewedOn":"2026-09-20","origin"`, 1),
		"synced with a private source key":      strings.Replace(served, `"provider"`, `"sourceKey":"0049/e05","provider"`, 1),
		"synced with an unsafe source URL":      strings.Replace(served, `"url":"https:`, `"url":"javascript:`, 1),
		"synced with another name language":     strings.Replace(served, `"lang":"und"`, `"lang":"pt"`, 1),
		"synced without a display name":         strings.Replace(served, `"displayName":"Sigüeiro – Santiago",`, "", 1),
		"synced on an unknown Camiño":           strings.Replace(served, `"camino":"ingles"`, `"camino":"0049"`, 1),
		"synced with a multi-day duration":      strings.Replace(served, `"intendedDurationMinutes":185`, `"intendedDurationMinutes":721`, 1),
		"synced without a source update kind":   strings.Replace(served, `"updatedOnKind":"extraction",`, "", 1),
		"synced with empty municipalities":      strings.Replace(served, `"origin":"synced"`, `"municipalities":[],"origin":"synced"`, 1),
		"synced with invalid municipality code": strings.Replace(served, `"origin":"synced"`, `"municipalities":[{"code":"1507","name":"Santiago de Compostela","province":"A Coruña"}],"origin":"synced"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if body == manual || body == served {
				t.Fatal("the case does not change its body")
			}
			request := httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+publishedRouteID.String(), nil)
			if err := validateResponse(t, request, http.StatusOK, contractualHeaders(), []byte(body)); err == nil {
				t.Fatalf("the body satisfied the contract: %s", body)
			}
		})
	}
}

// The negative case that adds a private field to routeDetailWith's body is
// meaningful only if the same body without it satisfies the contract.
func TestRouteDetailFixtureSatisfiesTheContract(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+publishedRouteID.String(), nil)
	if err := validateResponse(t, request, http.StatusOK, contractualHeaders(), []byte(routeDetailWith(""))); err != nil {
		t.Fatalf("fixture body breaks the contract: %v", err)
	}
}

// routeDetailWith returns a valid route detail body with extra, when not
// empty, appended to its top-level object.
func routeDetailWith(extra string) string {
	valid := `{"id":"` + publishedRouteID.String() + `","origin":"manual","name":{"gl":"Ruta do Tambre"},` +
		`"shortDescription":{"gl":"Ruta pola beira do río."},"distanceMeters":1234.5,"ascentMeters":40,` +
		`"intendedDurationMinutes":185,"rights":{"author":"A","source":"S","rightsBasis":"license","publicAttribution":"P"},` +
		`"accessReviewedOn":"2026-09-20","evaluationPoints":[{"order":1,"latitude":42.6,"longitude":-8.2},` +
		`{"order":2,"latitude":42.61,"longitude":-8.21},{"order":3,"latitude":42.62,"longitude":-8.22}],` +
		`"track":{"type":"LineString","coordinates":[[-8.2,42.6],[-8.21,42.61]]}}`
	if extra == "" {
		return valid
	}
	return strings.TrimSuffix(valid, "}") + "," + extra + "}"
}
