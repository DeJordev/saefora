//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/deploy/caddy/caddytest"
	"github.com/DeJordev/saefora/internal/hiking/windows"
	"github.com/DeJordev/saefora/internal/routeexperience/publicationtoken"
)

// detailSmokeOwnerTimeout bounds the owner's HTTP proofs, generation and
// browser smoke.
const detailSmokeOwnerTimeout = 10 * time.Minute

// TestRouteExperienceDetailBrowserSmoke owns one published bilingual route and
// two synced routes in band 16 and a promoted WRF 1 km run over their points,
// then serves them as production does: the real API with a fixed consultation
// clock and a disposable signing key, a generated route release and Caddy with
// the real guard. It proves over real HTTP that list, detail and evaluation agree
// on the published revision, rounded duration, run, candidates and policy, and
// that Caddy serves the routes' pages in both locales without forecast data, then
// writes the manifest and runs the manual and synced walkthroughs of the browser
// smoke in both locales while all of it stays live; it needs the generated web
// output and Chromium, and fails without them. Cleanup restores the promoted run
// and removes only owned rows, failing when any remain.
func TestRouteExperienceDetailBrowserSmoke(t *testing.T) {
	interrupted, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(interrupted, detailSmokeOwnerTimeout)
	defer cancel()
	f := newStagingFixture(t)
	requireDetailSmokeReservations(t, f.pool)
	var routeID uuid.UUID
	// Registered before any write, so it runs after every owned cleanup.
	t.Cleanup(func() { verifyDetailSmokeCleanup(t, f.pool, &routeID) })

	routeID, targets := publishDetailSmokeRoute(t, f)
	synced, syncedTargets := publishDetailSmokeSyncedRoutes(t, f)
	promoteDetailSmokeRun(t, f.pool, append(targets, syncedTargets...))
	key := signingKey(t)
	now := time.Now()
	var clock atomic.Pointer[time.Time]
	clock.Store(&now)
	apiAddr := serveWithAvailability(t, evaluationOperations(f, func() time.Time { return detailSmokeConsultedAt }, key, silentLogger()), f.store, key, &clock)
	apiBase := "http://" + apiAddr

	route := assertDetailSmokeRoute(t, ctx, apiBase, routeID, len(synced))
	assertDetailSmokeSyncedRoutes(t, ctx, apiBase, synced)
	evaluation := assertDetailSmokeEvaluation(t, ctx, apiBase, routeID, expectedToken(t, key, routeID, publicRevisionID(t, f.pool, routeID)))

	output := filepath.Join(t.TempDir(), "route-pages")
	t.Log("Detail smoke generation starting")
	files := releaseFiles(t, mustBuildRoutePagesContext(t, ctx, apiBase, output))
	assertNoRouteData(t, files, detailSmokeRun.Format("2006-01-02T15"), detailSmokeConsultedAt.Format("2006-01-02T15"))
	if ctx.Err() != nil {
		t.Fatalf("detail smoke owner exceeded %s", detailSmokeOwnerTimeout)
	}
	origin := caddytest.StartRelease(t, apiAddr, filepath.Join(output, "current"))
	assertPages(t, origin, map[string]pageCase{
		"gl detail": {path: "/rutas/" + routeID.String() + "/", status: 200, present: []string{detailSmokeNameGL, `lang="gl"`},
			absent: []string{"2097-06-01"}},
		"es detail": {path: "/es/rutas/" + routeID.String() + "/", status: 200, present: []string{detailSmokeNameES, `lang="es"`},
			absent: []string{"2097-06-01"}},
		"api list": {path: "/api/v1/routes?" + listQuery(20, detailBrowserSmokeBand), status: 200, present: []string{routeID.String()}},
	})
	assertDetailSmokeSyncedPages(t, origin, synced)

	manifest := detailSmokeManifest{Version: 1, Origin: origin, Area: bandBBox(detailBrowserSmokeBand), Route: route, Evaluation: evaluation}
	path := writeDetailSmokeManifest(t, manifest)
	assertDetailSmokeManifest(t, path, manifest, key)
	t.Log("Detail smoke browser starting")
	runBrowserSmoke(t, ctx, "run-detail-e2e.mjs", path, detailSmokeVerified)
}

// detailSmokeVerified is the summary of a detail smoke whose report proves
// the manual and synced walkthroughs executed in both locales.
const detailSmokeVerified = "Detail smoke browser run verified: detail-smoke 4 tests."

// detailSmokeManifest is version 1 of the manifest parsed by
// parseDetailSmokeManifest in web/tests/support/scenario.ts. It carries only
// public values: no signing key, revision id or forecast target.
type detailSmokeManifest struct {
	Version    int                   `json:"version"`
	Origin     string                `json:"origin"`
	Area       string                `json:"area"`
	Route      detailSmokeRoute      `json:"route"`
	Evaluation detailSmokeEvaluation `json:"evaluation"`
}

type detailSmokeRoute struct {
	ID                      uuid.UUID         `json:"id"`
	Name                    map[string]string `json:"name"`
	IntendedDurationMinutes int               `json:"intendedDurationMinutes"`
	DistanceMeters          float64           `json:"distanceMeters"`
	AscentMeters            float64           `json:"ascentMeters"`
}

type detailSmokeEvaluation struct {
	EvaluationDurationHours int                    `json:"evaluationDurationHours"`
	PolicyVersion           string                 `json:"policyVersion"`
	Forecast                detailSmokeForecast    `json:"forecast"`
	ConsultedAt             time.Time              `json:"consultedAt"`
	Candidates              []detailSmokeCandidate `json:"candidates"`
}

type detailSmokeForecast struct {
	Model         string    `json:"model"`
	ReferenceTime time.Time `json:"referenceTime"`
}

type detailSmokeCandidate struct {
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Category string    `json:"category"`
}

// assertDetailSmokeRoute requires the band list to serve only the owned route
// and others more, with the same facts as its detail, and those facts to match
// the fixture: reviewed names, 220 minutes and the track's 40 m ascent.
func assertDetailSmokeRoute(t *testing.T, ctx context.Context, apiBase string, routeID uuid.UUID, others int) detailSmokeRoute {
	t.Helper()
	var list struct {
		Items      []detailSmokeRoute `json:"items"`
		NextCursor *string            `json:"nextCursor"`
	}
	getDetailSmokeJSON(t, ctx, apiBase+"/api/v1/routes?"+listQuery(20, detailBrowserSmokeBand), &list)
	var detail detailSmokeRoute
	getDetailSmokeJSON(t, ctx, apiBase+"/api/v1/routes/"+routeID.String(), &detail)
	if len(list.Items) != 1+others || list.NextCursor != nil || !slices.ContainsFunc(list.Items, func(item detailSmokeRoute) bool { return reflect.DeepEqual(item, detail) }) {
		t.Fatalf("band list %+v (cursor %v) does not serve the detail %+v and %d routes more", list.Items, list.NextCursor, detail, others)
	}
	want := map[string]string{"gl": detailSmokeNameGL, "es": detailSmokeNameES}
	if detail.ID != routeID || !reflect.DeepEqual(detail.Name, want) || detail.IntendedDurationMinutes != detailSmokeMinutes ||
		detail.AscentMeters != detailSmokeAscent || detail.DistanceMeters <= 0 {
		t.Fatalf("route detail %+v, want %s named %v lasting %d minutes with %d m ascent and a distance", detail, routeID, want, detailSmokeMinutes, detailSmokeAscent)
	}
	return detail
}

// detailSmokeServedEvaluation is the part of a ready evaluation the owner
// checks and records.
type detailSmokeServedEvaluation struct {
	Route                   json.RawMessage `json:"route"`
	PublicationToken        string          `json:"publicationToken"`
	ConsultedAt             time.Time       `json:"consultedAt"`
	EvaluationDurationHours int             `json:"evaluationDurationHours"`
	Evaluation              struct {
		Status        string `json:"status"`
		PolicyVersion string `json:"policyVersion"`
		Forecast      struct {
			Model         string    `json:"model"`
			Grid          string    `json:"grid"`
			ReferenceTime time.Time `json:"referenceTime"`
		} `json:"forecast"`
		Candidates []detailSmokeCandidate `json:"candidates"`
	} `json:"evaluation"`
}

// detailSmokeSummary is the comparable publication, consultation, duration,
// policy and run of an evaluation.
type detailSmokeSummary struct {
	token       string
	consultedAt time.Time
	hours       int
	status      string
	policy      string
	model       string
	grid        string
	run         time.Time
}

// assertDetailSmokeEvaluation requires the contract-valid evaluation to pair
// the published detail and token with the owned run, the hiking policy, four
// rounded hours and exactly the expected hourly candidates.
func assertDetailSmokeEvaluation(t *testing.T, ctx context.Context, apiBase string, routeID uuid.UUID, token string) detailSmokeEvaluation {
	t.Helper()
	uri, header, body := getDetailSmokeBody(t, ctx, apiBase+"/api/v1/routes/"+routeID.String()+"/evaluation")
	validateEvaluationResponse(t, httptest.NewRequest(http.MethodGet, uri, nil), http.StatusOK, header, body)
	var served detailSmokeServedEvaluation
	if err := json.Unmarshal(body, &served); err != nil {
		t.Fatalf("decode evaluation: %v", err)
	}
	_, _, detail := getDetailSmokeBody(t, ctx, apiBase+"/api/v1/routes/"+routeID.String())
	var pairedRoute, publishedRoute any
	if json.Unmarshal(served.Route, &pairedRoute) != nil || json.Unmarshal(detail, &publishedRoute) != nil || !reflect.DeepEqual(pairedRoute, publishedRoute) {
		t.Fatalf("evaluation pairs route %s, not the published detail %s", served.Route, detail)
	}
	e := served.Evaluation
	got := detailSmokeSummary{served.PublicationToken, served.ConsultedAt.UTC(), served.EvaluationDurationHours,
		e.Status, e.PolicyVersion, e.Forecast.Model, e.Forecast.Grid, e.Forecast.ReferenceTime.UTC()}
	want := detailSmokeSummary{token, detailSmokeConsultedAt, detailSmokeHours, "ready", windows.PolicyVersion, "WRF", "1km", detailSmokeRun}
	if got != want {
		t.Fatalf("evaluation %+v, want the published token over the owned run: %+v", got, want)
	}
	return detailSmokeEvaluation{EvaluationDurationHours: detailSmokeHours, PolicyVersion: windows.PolicyVersion,
		Forecast:    detailSmokeForecast{Model: "WRF", ReferenceTime: detailSmokeRun},
		ConsultedAt: detailSmokeConsultedAt, Candidates: expectedDetailSmokeCandidates(t, e.Candidates)}
}

// expectedDetailSmokeCandidates requires served to be exactly the expected
// hourly four-hour candidates with public categories and returns them as
// fixture expectations.
func expectedDetailSmokeCandidates(t *testing.T, served []detailSmokeCandidate) []detailSmokeCandidate {
	t.Helper()
	starts := detailSmokeCandidateStarts()
	if len(served) != len(starts) {
		t.Fatalf("evaluation serves %d candidates, want %d hourly from %s", len(served), len(starts), starts[0])
	}
	candidates := make([]detailSmokeCandidate, len(starts))
	for i, start := range starts {
		got := served[i]
		end := start.Add(detailSmokeHours * time.Hour)
		if !got.Start.Equal(start) || !got.End.Equal(end) || got.Category != detailSmokeCategory(start) {
			t.Fatalf("candidate %d is %+v, want %s to %s with category %s", i, got, start, end, detailSmokeCategory(start))
		}
		candidates[i] = detailSmokeCandidate{Start: start, End: end, Category: detailSmokeCategory(start)}
	}
	return candidates
}

// detailSmokeCategory is independent fixture evidence: 14 °C, 3 m/s wind
// and no precipitation are favorable. With solar times 04:59–20:08 UTC,
// only four-hour starts at 05–16 fit in daylight; other whole-hour starts
// exceed even hiking-v1's 30-minute margin. No mixed category is expected.
func detailSmokeCategory(start time.Time) string {
	if hour := start.UTC().Hour(); hour >= 5 && hour <= 16 {
		return "favorable"
	}
	return "unfavorable"
}

// getDetailSmokeBody requests url from the owned API listener, requires a
// no-store 200 and returns the request URI, header and body.
func getDetailSmokeBody(t *testing.T, ctx context.Context, url string) (string, http.Header, []byte) {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("build request %s: %v", url, err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("request %s: %v", url, err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%s answered %d (Cache-Control %q, %v): %s", url, response.StatusCode, response.Header.Get("Cache-Control"), err, body)
	}
	return request.URL.RequestURI(), response.Header, body
}

func getDetailSmokeJSON(t *testing.T, ctx context.Context, url string, into any) {
	t.Helper()
	if _, _, body := getDetailSmokeBody(t, ctx, url); json.Unmarshal(body, into) != nil {
		t.Fatalf("decode %s: %s", url, body)
	}
}

// assertDetailSmokeManifest requires the written manifest to decode, with no
// field beyond version 1's, into exactly manifest, and to carry no encoding
// of the signing key.
func assertDetailSmokeManifest(t *testing.T, path string, manifest detailSmokeManifest, key [publicationtoken.KeySize]byte) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read detail smoke manifest: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var written detailSmokeManifest
	if err := decoder.Decode(&written); err != nil || !reflect.DeepEqual(written, manifest) {
		t.Fatalf("detail smoke manifest %s does not round-trip (%v)", body, err)
	}
	for _, secret := range []string{hex.EncodeToString(key[:]), base64.StdEncoding.EncodeToString(key[:]), base64.RawURLEncoding.EncodeToString(key[:])} {
		if strings.Contains(string(body), secret) {
			t.Fatalf("detail smoke manifest carries the signing key")
		}
	}
}
