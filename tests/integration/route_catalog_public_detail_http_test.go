//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

const (
	notFoundBody          = "{\"code\":\"not_found\"}\n"
	rightsDescriptionMark = "SENTINEL-RIGHTS-DESCRIPTION"
	evidenceMark          = "SENTINEL-PERMISSION-EVIDENCE"
)

type alwaysReady struct{}

func (alwaysReady) Ready(context.Context) error { return nil }

// publicAPI serves the composed API over f's database, judging eligibility at
// whatever instant *now holds when a request arrives.
func publicAPI(t *testing.T, f stagingFixture, now *time.Time) http.Handler {
	t.Helper()
	clock := func() time.Time { return *now }
	routes := publicroute.NewUseCase(f.store, clock)
	list := publicroute.NewListUseCase(f.store, clock)
	server, err := httpserver.New("", app.NewHandler(alwaysReady{}, routes, list), silentLogger())
	if err != nil {
		t.Fatalf("create API server: %v", err)
	}
	return server.Handler
}

func getRoute(t *testing.T, api http.Handler, routeID uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	api.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/routes/"+routeID.String(), nil))
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	return response
}

type routeDetailBody struct {
	ID               uuid.UUID         `json:"id"`
	Name             map[string]string `json:"name"`
	ShortDescription map[string]string `json:"shortDescription"`
	AccessReviewedOn string            `json:"accessReviewedOn"`
	EvaluationPoints []struct {
		Order               int
		Latitude, Longitude float64
	} `json:"evaluationPoints"`
	Track struct {
		Type        string      `json:"type"`
		Coordinates [][]float64 `json:"coordinates"`
	} `json:"track"`
}

func decodeDetail(t *testing.T, response *httptest.ResponseRecorder) routeDetailBody {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body)
	}
	var body routeDetailBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode route detail: %v", err)
	}
	return body
}

func assertRouteNotFound(t *testing.T, name string, response *httptest.ResponseRecorder) {
	t.Helper()
	if response.Code != http.StatusNotFound || response.Body.String() != notFoundBody {
		t.Errorf("%s: %d %q, want the shared 404", name, response.Code, response.Body)
	}
}

// importPrivatePublicDetailTrack imports slot's track with reviewed Spanish
// and sentinel private values, approves revision 1 and schedules cleanup.
func (f stagingFixture) importPrivatePublicDetailTrack(t *testing.T, slot int) uuid.UUID {
	t.Helper()
	imported := f.importReady(t, publicDetailTrackGPX(slot))
	t.Cleanup(func() { deleteRouteForecastReferences(t, f.pool, imported.RouteID) })
	f.seedReviewedSpanishAndSentinels(t, imported.RouteID)
	f.approve(t, imported.RouteID, 1)
	return imported.RouteID
}

// seedReviewedSpanishAndSentinels gives draft revision 1 of routeID reviewed
// Spanish text and sentinel values in its private rights fields.
func (f stagingFixture) seedReviewedSpanishAndSentinels(t *testing.T, routeID uuid.UUID) {
	t.Helper()
	_, err := f.drafts.Edit(context.Background(), drafts.EditInput{
		RouteID: routeID, RevisionNumber: 1,
		NameES: drafts.Set("Ruta del Tambre"), ShortDescriptionES: drafts.Set("Ruta por la orilla del Tambre."),
		RightsDescription:           drafts.Set(rightsDescriptionMark),
		PermissionEvidenceReference: drafts.Set(evidenceMark),
	})
	if err != nil {
		t.Fatalf("add Spanish and private sentinels: %v", err)
	}
	// Changing Spanish resets its review, so the review is a later edit.
	reviewed := true
	if _, err := f.drafts.Edit(context.Background(), drafts.EditInput{RouteID: routeID, RevisionNumber: 1, SpanishReviewed: &reviewed}); err != nil {
		t.Fatalf("review Spanish: %v", err)
	}
}

func TestRouteCatalogPublicDetail_ServesPublicationReplacementAndWithdrawalOverHTTP(t *testing.T) {
	f := newStagingFixture(t)
	ctx := context.Background()
	now := time.Now()
	api := publicAPI(t, f, &now)
	routeID := f.importPrivatePublicDetailTrack(t, 4)

	assertRouteNotFound(t, "approved but unpublished", getRoute(t, api, routeID))
	f.publishFirst(t, routeID)

	published := getRoute(t, api, routeID)
	assertNoPrivateData(t, published.Body.String(), routeID)
	first := decodeDetail(t, published)
	track := publicDetailTrack(4)
	if first.ID != routeID || first.Name["es"] != "Ruta del Tambre" || first.Track.Type != "LineString" || len(first.Track.Coordinates) != len(track) {
		t.Fatalf("first publication = %+v", first)
	}
	if got := first.Track.Coordinates[4]; !sameCoordinate(routecatalog.Coordinate{Latitude: got[1], Longitude: got[0]}, track[4]) {
		t.Fatalf("track vertex 4 = %v, want [longitude, latitude] of %+v", got, track[4])
	}
	assertPointVertices(t, first, track, 0, 1, 2)

	derivePointCorrection(t, f, routeID)
	f.stage(t, routeID, 2)
	if _, err := f.publisher(time.Now()).Promote(ctx, replacement(routeID, 2, publication.RouteState{PublicRevision: 1})); err != nil {
		t.Fatalf("replace with revision 2: %v", err)
	}
	assertPointVertices(t, decodeDetail(t, getRoute(t, api, routeID)), track, 1, 2, 3)

	if _, err := f.publisher(time.Now()).Withdraw(ctx, withdrawal(routeID, 2)); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	assertRouteNotFound(t, "withdrawn", getRoute(t, api, routeID))
}

func assertPointVertices(t *testing.T, body routeDetailBody, track []routecatalog.Coordinate, vertices ...int) {
	t.Helper()
	if len(body.EvaluationPoints) != len(vertices) {
		t.Fatalf("points = %+v, want vertices %v", body.EvaluationPoints, vertices)
	}
	for i, v := range vertices {
		p := body.EvaluationPoints[i]
		if p.Order != i+1 || !sameCoordinate(routecatalog.Coordinate{Latitude: p.Latitude, Longitude: p.Longitude}, track[v]) {
			t.Fatalf("point %d = %+v, want vertex %d %+v", i+1, p, v, track[v])
		}
	}
}

// assertNoPrivateData checks a public body for every private value the
// fixture stored: sentinels, the original GPX, actors and source references.
func assertNoPrivateData(t *testing.T, body string, routeID uuid.UUID) {
	t.Helper()
	for _, private := range []string{
		rightsDescriptionMark, evidenceMark, reviewSecret, "<gpx", "public-detail",
		"editora", "route/" + routeID.String(), "permission", "revision", "targets", "Expires",
	} {
		if strings.Contains(body, private) {
			t.Errorf("public body exposes %q: %s", private, body)
		}
	}
}

func TestRouteCatalogPublicDetail_HidesDraftsAndExpiredRoutesOverHTTP(t *testing.T) {
	f := newStagingFixture(t)
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)
	now := expires.Add(-time.Microsecond)
	api := publicAPI(t, f, &now)

	draft := f.importReady(t, publicDetailTrackGPX(5)).RouteID
	validated := f.importReady(t, publicDetailTrackGPX(7)).RouteID
	if _, err := f.review.Validate(context.Background(), review.ValidateInput{RouteID: validated, RevisionNumber: 1, Actor: "editora", DecidedAt: reviewTime}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	expiring := f.importExpiringPublicDetailTrack(t, 6, expires)
	f.publishFirst(t, expiring)

	assertRouteNotFound(t, "absent", getRoute(t, api, uuid.New()))
	assertRouteNotFound(t, "draft", getRoute(t, api, draft))
	assertRouteNotFound(t, "validated", getRoute(t, api, validated))
	decodeDetail(t, getRoute(t, api, expiring))

	now = expires
	assertRouteNotFound(t, "at expiry", getRoute(t, api, expiring))
	now = expires.Add(time.Hour)
	assertRouteNotFound(t, "after expiry", getRoute(t, api, expiring))
}
