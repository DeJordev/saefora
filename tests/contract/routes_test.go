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
	brokenRouteID      = uuid.MustParse("0b8c9e57-3f43-4a3e-9d2e-6f7c1b2a4d90")
)

// routeTable answers publishedRouteID with a complete record that exercises
// every optional field, brokenRouteID with a storage failure and every other
// id with ErrNotFound.
type routeTable struct{}

func (routeTable) ReadPublicRoute(_ context.Context, id uuid.UUID, _ time.Time) (publicroute.Record, error) {
	switch id {
	case publishedRouteID:
		return publishedRecord(), nil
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
	valid := `{"id":"` + publishedRouteID.String() + `","name":{"gl":"Ruta do Tambre"},` +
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
