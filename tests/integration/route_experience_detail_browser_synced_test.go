//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

// detailSmokeSyncedRoute is one synthetic synced route of the detail smoke
// with the public detail it must serve, without its id, points and track.
// The browser expectations in web/tests/e2e/route-detail-smoke.spec.ts repeat
// these facts by hand.
type detailSmokeSyncedRoute struct {
	id        uuid.UUID
	record    syncedroute.Record
	hours     int
	published string
	// private holds stored values that no public surface may carry.
	private []string
}

// detailSmokeExtractedAt is already 1 July 2026 in Galicia.
var detailSmokeExtractedAt = time.Date(2026, 6, 30, 22, 30, 0, 0, time.UTC)

// detailSmokeSyncedRoutes returns a Xunta tourist stage without description,
// of undetermined language and estimated duration, and a Galician OSM route
// with its description and declared duration, dated only by its extraction.
// Both lie in the owned band.
func detailSmokeSyncedRoutes() []detailSmokeSyncedRoute {
	xunta, osm := syncedRecord(1), openStreetMapRecord(2)
	portal := time.Date(2024, 3, 4, 0, 0, 0, 0, time.UTC)
	xunta.Source.ExtractedAt, xunta.Source.PortalUpdatedOn = detailSmokeExtractedAt, &portal
	osm.Source.License, osm.Source.LicenseURL = "ODbL 1.0", "https://opendatacommons.org/licenses/odbl/1-0/"
	osm.Source.Attribution, osm.Source.AttributionURL = "© Contribuidores de OpenStreetMap", "https://www.openstreetmap.org/copyright"
	osm.Source.Author = "Contribuidores de OpenStreetMap"
	for i, record := range []*syncedroute.Record{&xunta, &osm} {
		record.Track, record.DistanceMeters = detailSmokeSyncedTrack(i+1), 690
	}
	hashes := []string{strings.Repeat("ab", 32), strings.Repeat("cd", 32)}
	return []detailSmokeSyncedRoute{
		{record: xunta, hours: 12, private: append(hashes, "9999/e01", "2024-03-04"), published: `{
			"origin": "synced", "name": {"text": "Etapa sintética", "lang": "und"}, "displayName": "Etapa Sintética",
			"distanceMeters": 690, "ascentMeters": 12, "intendedDurationMinutes": 720,
			"rights": {"author": "Turismo de Galicia", "source": "https://abertos.xunta.gal/sintetico",
				"rightsBasis": "open_license", "publicAttribution": "Fonte dos datos: Xunta de Galicia"},
			"source": {"provider": "xunta", "url": "https://abertos.xunta.gal/sintetico",
				"license": "CC BY-SA 4.0", "licenseUrl": "https://creativecommons.org/licenses/by-sa/4.0/",
				"attribution": "Fonte dos datos: Xunta de Galicia", "attributionUrl": "https://abertos.xunta.gal",
				"extractedOn": "2026-07-01", "updatedOn": "2025-05-02", "updatedOnKind": "source_file",
				"durationKind": "estimated", "character": "tourist_route",
				"elevationSource": {"model": "IGN MDT25", "license": "CC BY 4.0",
					"licenseUrl": "https://creativecommons.org/licenses/by/4.0/", "attribution": "scne.es"}}}`},
		{record: osm, hours: 2, private: hashes, published: `{
			"origin": "synced", "name": {"text": "Ruta sintética", "lang": "gl"}, "displayName": "Ruta sintética",
			"shortDescription": {"gl": "Descrición da fonte."},
			"distanceMeters": 690, "ascentMeters": 12, "intendedDurationMinutes": 120,
			"rights": {"author": "Contribuidores de OpenStreetMap", "source": "https://www.openstreetmap.org/relation/999999999001",
				"rightsBasis": "open_license", "publicAttribution": "© Contribuidores de OpenStreetMap"},
			"source": {"provider": "osm", "url": "https://www.openstreetmap.org/relation/999999999001",
				"license": "ODbL 1.0", "licenseUrl": "https://opendatacommons.org/licenses/odbl/1-0/",
				"attribution": "© Contribuidores de OpenStreetMap", "attributionUrl": "https://www.openstreetmap.org/copyright",
				"extractedOn": "2026-07-01", "updatedOn": "2026-07-01", "updatedOnKind": "extraction",
				"durationKind": "declared",
				"elevationSource": {"model": "IGN MDT25", "license": "CC BY 4.0",
					"licenseUrl": "https://creativecommons.org/licenses/by/4.0/", "attribution": "scne.es"}}}`},
	}
}

// detailSmokeSyncedTrack is the five-vertex track i of the owned band.
func detailSmokeSyncedTrack(i int) []routecatalog.Coordinate {
	s := bandTrack(i)
	track := make([]routecatalog.Coordinate, 5)
	for vertex := range track {
		f := float64(vertex) / 4
		track[vertex] = routecatalog.Coordinate{
			Latitude:  s.from.Latitude + f*(s.to.Latitude-s.from.Latitude) + listBandHeight*detailBrowserSmokeBand,
			Longitude: s.from.Longitude + f*(s.to.Longitude-s.from.Longitude),
		}
	}
	return track
}

// publishDetailSmokeSyncedRoutes admits and publishes the owned synced routes
// as a synchronization would, and returns them with their staged targets.
func publishDetailSmokeSyncedRoutes(t *testing.T, f stagingFixture) ([]detailSmokeSyncedRoute, []forecast.TargetRevisionID) {
	t.Helper()
	routes := detailSmokeSyncedRoutes()
	var targets []forecast.TargetRevisionID
	for i := range routes {
		adm := f.admit(t, routes[i].record)
		published, err := f.synced(nil).Publish(context.Background(), adm)
		if err != nil {
			t.Fatalf("publish detail smoke synced route: %v", err)
		}
		routes[i].id = adm.RouteID
		targets = append(targets, stagedTargetIDs(published.Targets)...)
	}
	return routes, targets
}

// assertDetailSmokeSyncedRoutes requires every synced route to serve exactly
// its public detail within the contract, the same facts in the band list, and
// a ready evaluation of that detail over its rounded duration.
func assertDetailSmokeSyncedRoutes(t *testing.T, ctx context.Context, apiBase string, routes []detailSmokeSyncedRoute) {
	t.Helper()
	listURI, listHeader, listBody := getDetailSmokeBody(t, ctx, apiBase+"/api/v1/routes?"+listQuery(20, detailBrowserSmokeBand))
	validateEvaluationResponse(t, httptest.NewRequest(http.MethodGet, listURI, nil), http.StatusOK, listHeader, listBody)
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(listBody, &list); err != nil {
		t.Fatalf("decode band list: %v", err)
	}
	summaries := make(map[string]map[string]any, len(list.Items))
	for _, item := range list.Items {
		summaries[item["id"].(string)] = item
	}
	for _, route := range routes {
		detail := assertDetailSmokeSyncedDetail(t, ctx, apiBase, route)
		assertDetailSmokeSyncedSummary(t, summaries[route.id.String()], detail)
		assertDetailSmokeSyncedEvaluation(t, ctx, apiBase, route)
	}
}

// assertDetailSmokeSyncedDetail returns the served detail once it matches
// route's public one.
func assertDetailSmokeSyncedDetail(t *testing.T, ctx context.Context, apiBase string, route detailSmokeSyncedRoute) map[string]any {
	t.Helper()
	uri, header, body := getDetailSmokeBody(t, ctx, apiBase+"/api/v1/routes/"+route.id.String())
	validateEvaluationResponse(t, httptest.NewRequest(http.MethodGet, uri, nil), http.StatusOK, header, body)
	var served, want map[string]any
	if err := json.Unmarshal(body, &served); err != nil {
		t.Fatalf("decode synced detail: %v", err)
	}
	if err := json.Unmarshal([]byte(route.published), &want); err != nil {
		t.Fatalf("decode expected synced detail: %v", err)
	}
	points, _ := served["evaluationPoints"].([]any)
	if served["id"] != route.id.String() || len(points) != len(route.record.Points) || served["track"] == nil {
		t.Fatalf("synced detail %s lacks its id, points or track", body)
	}
	for _, field := range []string{"id", "evaluationPoints", "track"} {
		delete(served, field)
	}
	if !reflect.DeepEqual(served, want) {
		t.Fatalf("synced detail =\n%v\nwant\n%v", served, want)
	}
	return served
}

// assertDetailSmokeSyncedSummary requires the list to repeat the detail's
// facts and to leave its provenance and rights to the detail.
func assertDetailSmokeSyncedSummary(t *testing.T, summary, detail map[string]any) {
	t.Helper()
	want := make(map[string]any, len(detail))
	for field, value := range detail {
		if field != "rights" && field != "source" {
			want[field] = value
		}
	}
	delete(summary, "id")
	delete(summary, "bbox")
	if !reflect.DeepEqual(summary, want) {
		t.Fatalf("synced summary = %v, want %v", summary, want)
	}
}

func assertDetailSmokeSyncedEvaluation(t *testing.T, ctx context.Context, apiBase string, route detailSmokeSyncedRoute) {
	t.Helper()
	uri, header, body := getDetailSmokeBody(t, ctx, apiBase+"/api/v1/routes/"+route.id.String()+"/evaluation")
	validateEvaluationResponse(t, httptest.NewRequest(http.MethodGet, uri, nil), http.StatusOK, header, body)
	var served detailSmokeServedEvaluation
	if err := json.Unmarshal(body, &served); err != nil {
		t.Fatalf("decode synced evaluation: %v", err)
	}
	// Hourly starts from run+6h to the last whose window ends by run+49h.
	wantCandidates := 49 - route.hours - 6 + 1
	if served.Evaluation.Status != "ready" || served.EvaluationDurationHours != route.hours || len(served.Evaluation.Candidates) != wantCandidates {
		t.Fatalf("synced evaluation is %s over %d hours with %d candidates, want ready over %d with %d", served.Evaluation.Status,
			served.EvaluationDurationHours, len(served.Evaluation.Candidates), route.hours, wantCandidates)
	}
}

// assertDetailSmokeSyncedPages requires Caddy to serve every synced route's
// generated page in both locales with its provenance, without JavaScript, an
// invented access review or any private value.
func assertDetailSmokeSyncedPages(t *testing.T, origin string, routes []detailSmokeSyncedRoute) {
	t.Helper()
	pages := make(map[string]pageCase)
	for _, route := range routes {
		path := "/rutas/" + route.id.String() + "/"
		source := route.record.Source
		present := []string{route.record.Name.Text, source.URL, source.LicenseURL, source.Attribution}
		absent := append([]string{"2097-06-01", "accessReviewedOn"}, route.private...)
		pages["gl "+path] = pageCase{path: path, status: http.StatusOK, present: append([]string{`lang="gl"`, "Orixe dos datos"}, present...),
			absent: append([]string{"Última revisión do acceso"}, absent...)}
		pages["es "+path] = pageCase{path: "/es" + path, status: http.StatusOK, present: append([]string{`lang="es"`, "Origen de los datos"}, present...),
			absent: append([]string{"Última revisión del acceso"}, absent...)}
	}
	assertPages(t, origin, pages)
}
