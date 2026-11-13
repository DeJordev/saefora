//go:build integration

package app

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
)

// Off-grid inputs with distinctive digits. The failure input lies in another
// cell; the exterior input lies outside Galicia.
var (
	interiorInput = forecast.Point{Longitude: -8.5449173, Latitude: 42.8806137}
	failureInput  = forecast.Point{Longitude: -7.5560419, Latitude: 43.0120583}
	exteriorInput = forecast.Point{Longitude: -6.5980271, Latitude: 42.5466183}
)

// leaks returns each forbidden value that text carries, raw or escaped.
func leaks(text string, forbidden []string) []string {
	var found []string
	for _, value := range forbidden {
		if strings.Contains(text, value) || strings.Contains(text, url.QueryEscape(value)) || strings.Contains(text, url.PathEscape(value)) {
			found = append(found, value)
		}
	}
	return found
}

func assertNoLeak(t *testing.T, where, text string, forbidden []string) {
	t.Helper()
	if found := leaks(text, forbidden); len(found) != 0 {
		t.Errorf("%s carries %d forbidden values", where, len(found))
	}
}

// coordinateForms are the shortest and six-decimal renderings of each value.
func coordinateForms(points ...forecast.Point) []string {
	var forms []string
	for _, point := range points {
		for _, value := range []float64{point.Longitude, point.Latitude} {
			forms = append(forms, strconv.FormatFloat(value, 'g', -1, 64), fmt.Sprintf("%.6f", value))
		}
	}
	return forms
}

func visitorValues() []string {
	var values []string
	for _, value := range privacyVisitorHeaders {
		values = append(values, value)
	}
	return values
}

func locationBody(point forecast.Point, hours int) string {
	return fmt.Sprintf(`{"latitude":%s,"longitude":%s,"durationHours":%d}`, strconv.FormatFloat(point.Latitude, 'g', -1, 64),
		strconv.FormatFloat(point.Longitude, 'g', -1, 64), hours)
}

func assertUnchangedExcept(t *testing.T, before, after, permitted storageSnapshot) {
	t.Helper()
	if changed := snapshotChanges(before, after, permitted); len(changed) != 0 {
		t.Errorf("storage changed beyond the permitted cache: %v", changed)
	}
}

// The checkers report a leak in every rendering they cover and any table
// change beyond the permitted rows, so their silence is evidence.
func TestLocationExperiencePrivacyStorageCheckersDetectInjectedLeaks(t *testing.T) {
	forms := coordinateForms(interiorInput)
	injected := []string{"lat=" + forms[3], "coords=" + url.QueryEscape("-8.5449173,42.8806137"), "/items/" + url.PathEscape(sentinelName),
		fmt.Sprintf("%.6f", interiorInput.Longitude)}
	for _, text := range injected {
		if len(leaks("prefix "+text+" suffix", append(forms, sentinelName))) == 0 {
			t.Errorf("leak checker missed %q", text)
		}
	}
	before := storageSnapshot{"forecast_point_generations": {"a"}, "routes": {"r"}}
	cases := map[string]storageSnapshot{
		"extra row":  {"forecast_point_generations": {"a", "b"}, "routes": {"r"}},
		"new table":  {"forecast_point_generations": {"a"}, "routes": {"r"}, "visitors": {}},
		"lost table": {"forecast_point_generations": {"a"}},
	}
	for name, after := range cases {
		if len(snapshotChanges(before, after, nil)) == 0 {
			t.Errorf("snapshot checker missed the %s", name)
		}
	}
	if changed := snapshotChanges(before, cases["extra row"], storageSnapshot{"forecast_point_generations": {"b"}}); len(changed) != 0 {
		t.Errorf("snapshot checker refused a permitted row: %v", changed)
	}
}

// The fixture refuses a non-loopback database without naming its address,
// and its cleanup restores the observed run and every table it touched.
func TestLocationExperiencePrivacyStorageFixtureRestoresPriorState(t *testing.T) {
	for _, raw := range []string{"postgres://u:secret-pass@db.example.org/x", "mysql://u:secret-pass@127.0.0.1/x", ":secret-pass",
		"postgres://u:secret-pass@127.0.0.1/x?host=db.example.org",
		"postgres://u:secret-pass@127.0.0.1/x?host=127.0.0.1,db.example.org"} {
		if err := checkLocalDatabaseURL(raw); err == nil || strings.Contains(err.Error(), "secret-pass") {
			t.Errorf("checkLocalDatabaseURL accepted or echoed a refused address: %v", err)
		}
	}
	for _, raw := range []string{"postgres://u:p@127.0.0.1:55432/x", "postgresql://u:p@[::1]/x", "postgres://u:p@localhost/x"} {
		if err := checkLocalDatabaseURL(raw); err != nil {
			t.Errorf("checkLocalDatabaseURL refused a loopback address: %v", err)
		}
	}
	pool, err := pgxpool.New(context.Background(), testDatabaseURL(t))
	if err != nil {
		t.Fatal("open pool failed")
	}
	defer pool.Close()
	observed := `SELECT coalesce((SELECT current_run_id FROM forecast_observed_runs WHERE model = 'WRF' AND grid = '1km'), 0)`
	before, pointer := takeSnapshot(t, pool), collect(t, pool, pgx.RowTo[int64], observed)[0]

	t.Run("owned run", func(t *testing.T) {
		api := startPrivacyAPI(t)
		api.assertAcceptedAt(t, interiorInput, api.cell(t, interiorInput).Center, 2)
		if len(api.ownedCacheRows(t)["forecast_point_generations"]) != 1 {
			t.Fatal("the owned run stored no generation to clean")
		}
	})

	assertUnchangedExcept(t, before, takeSnapshot(t, pool), nil)
	if got := collect(t, pool, pgx.RowTo[int64], observed)[0]; got != pointer {
		t.Fatalf("observed run = %d after cleanup, want %d", got, pointer)
	}
}

// Name search and resolution, whatever their outcome, reach only the name
// sources and leave every table unchanged.
func TestLocationExperiencePrivacyStorageNameOperationsWriteNothing(t *testing.T) {
	api := startPrivacyAPI(t)
	before := takeSnapshot(t, api.pool)
	search := `{"text":"` + sentinelName + `"}`
	found := routed(upstreamReply{status: http.StatusOK, body: "[" + providerPopulationReply + "]"}, upstreamReply{}, upstreamReply{})
	hostile := routed(upstreamReply{status: http.StatusBadGateway, body: hostileBody}, upstreamReply{status: http.StatusBadGateway, body: hostileBody},
		upstreamReply{status: http.StatusBadGateway, body: hostileBody})
	steps := []struct {
		name, path, body string
		reply            func(*http.Request) upstreamReply
		status           int
	}{
		{"search found", geographicNameSearchesPath, search, found, http.StatusOK},
		{"search empty", geographicNameSearchesPath, search, healthySources(), http.StatusOK},
		{"population", geographicNameResolutionsPath, populationSelected, healthySources(), http.StatusOK},
		{"ngbe item", geographicNameResolutionsPath, itemSelected, healthySources(), http.StatusOK},
		{"search failing", geographicNameSearchesPath, search, hostile, http.StatusServiceUnavailable},
		{"resolution failing", geographicNameResolutionsPath, privateItemSelected, hostile, http.StatusServiceUnavailable},
		{"invalid json", geographicNameSearchesPath, `{"text":"` + sentinelName, healthySources(), http.StatusBadRequest},
		{"extra field", geographicNameSearchesPath, `{"text":"` + sentinelName + `","url":"` + sentinelHostileURL + `"}`, healthySources(), http.StatusBadRequest},
		{"query string", geographicNameResolutionsPath + "?id=" + sentinelItemID, privateItemSelected, healthySources(), http.StatusBadRequest},
	}
	forbidden := append(slices.Clone(privateValues), visitorValues()...)
	for _, step := range steps {
		api.names.answer(step.reply)
		status, body := api.post(t, step.path, step.body)
		if status != step.status || (step.name == "search found" && !strings.Contains(body, "San Martiño")) {
			t.Fatalf("%s = %d %s, want %d", step.name, status, body, step.status)
		}
		if status != http.StatusOK {
			assertNoLeak(t, step.name+" answer", body, forbidden)
		}
	}

	assertUnchangedExcept(t, before, takeSnapshot(t, api.pool), nil)
	if got := len(api.weather.recorded()); got != 0 {
		t.Fatalf("name operations reached the weather source %d times", got)
	}
	api.assertNameRequests(t)
	logs := api.logs.String()
	if !strings.Contains(logs, "msg=location.search") {
		t.Fatal("log capture missed the search's aggregate record")
	}
	assertNoLeak(t, "logs", logs, forbidden)
}

// assertNameRequests requires the fixed identity on every name request, the
// search text to reach the candidate search, and no item request to carry it.
func (a *privacyAPI) assertNameRequests(t *testing.T) {
	t.Helper()
	searched := false
	for _, sent := range a.names.upstream.recorded() {
		assertOnlyFixedIdentity(t, sent)
		assertOfficialDestination(t, sent)
		decoded, _ := url.QueryUnescape(sent.URL.String())
		carriesText := strings.Contains(decoded, sentinelName)
		if strings.Contains(sent.URL.Path, "/items/") && carriesText {
			t.Fatal("an item request carried the search text")
		}
		searched = searched || carriesText
		assertNoLeak(t, "name request", decoded, visitorValues())
	}
	if !searched {
		t.Fatal("the search text never reached the candidate search")
	}
}

// An accepted interior consultation stores only the owned run's technical
// generation, reused by a second exact input in the same cell; refusals,
// malformed requests and a failing source store nothing.
func TestLocationExperiencePrivacyStorageConsultationKeepsOnlyTechnicalCache(t *testing.T) {
	api := startPrivacyAPI(t)
	cell := api.cell(t, interiorInput)
	sameCell := forecast.Point{Longitude: cell.Center.Longitude - 0.00071234, Latitude: cell.Center.Latitude + 0.00043217}
	if other := api.cell(t, sameCell); other.EastingIndex != cell.EastingIndex || other.NorthingIndex != cell.NorthingIndex {
		t.Fatal("fixture inputs do not share a cell")
	}
	before := takeSnapshot(t, api.pool)

	api.assertAcceptedAt(t, interiorInput, cell.Center, 2)
	api.assertAcceptedAt(t, sameCell, cell.Center, 4)
	if got := api.weather.numeric.Load(); got != 1 {
		t.Fatalf("numeric requests = %d, want one miss reused by the same cell", got)
	}
	api.assertRefusals(t)
	api.weather.fail(true)
	status, body := api.post(t, locationEvaluationsPath, locationBody(failureInput, 4))
	api.weather.fail(false)
	if status != http.StatusOK || !strings.Contains(body, `"status":"temporary_failure"`) {
		t.Fatalf("failing source = %d %s, want a temporary failure", status, body)
	}

	owned := api.ownedCacheRows(t)
	if cells := api.ownedGenerationCells(t); !slices.Equal(cells, [][2]int64{{cell.EastingIndex, cell.NorthingIndex}}) {
		t.Fatalf("owned generations at %v, want one for the interior cell", cells)
	}
	assertUnchangedExcept(t, before, takeSnapshot(t, api.pool), owned)
	forbidden := append(coordinateForms(interiorInput, sameCell, failureInput, exteriorInput), visitorValues()...)
	api.assertCacheContents(t, cell.Center, append(forbidden, hostileWeatherDetail))
	api.assertWeatherRequests(t, []forecast.Point{cell.Center, api.cell(t, failureInput).Center}, forbidden)
	logs := api.logs.String()
	if !strings.Contains(logs, "location forecast evaluation temporarily failed") {
		t.Fatal("log capture missed the temporary failure")
	}
	assertNoLeak(t, "logs", logs, append(forbidden, hostileWeatherDetail, privacyForecastKey, os.Getenv("DATABASE_URL")))
}

func (a *privacyAPI) assertAcceptedAt(t *testing.T, input, centre forecast.Point, hours int) {
	t.Helper()
	status, body := a.post(t, locationEvaluationsPath, locationBody(input, hours))
	want := fmt.Sprintf(`"forecastCoordinate":{"latitude":%s,"longitude":%s}`, strconv.FormatFloat(centre.Latitude, 'g', -1, 64),
		strconv.FormatFloat(centre.Longitude, 'g', -1, 64))
	if status != http.StatusOK || !strings.Contains(body, `"status":"ready"`) || !strings.Contains(body, want) {
		t.Fatalf("interior consultation = %d %s, want ready at the cell centre", status, body)
	}
}

// assertRefusals sends an exterior point and malformed requests, which reach
// no source and answer without echoing the input.
func (a *privacyAPI) assertRefusals(t *testing.T) {
	t.Helper()
	sent := len(a.weather.recorded())
	interior := locationBody(interiorInput, 2)
	cases := []struct{ name, path, body, code string }{
		{"exterior", locationEvaluationsPath, locationBody(exteriorInput, 2), "outside_galicia"},
		{"invalid json", locationEvaluationsPath, interior[:len(interior)-1], ""},
		{"extra field", locationEvaluationsPath, strings.Replace(interior, "}", `,"label":"`+sentinelName+`"}`, 1), ""},
		{"query string", locationEvaluationsPath + "?latitude=" + strconv.FormatFloat(interiorInput.Latitude, 'g', -1, 64), interior, ""},
	}
	for _, test := range cases {
		status, body := a.post(t, test.path, test.body)
		if status < 400 || status >= 500 || !strings.Contains(body, test.code) {
			t.Fatalf("%s = %d %s, want a client refusal %q", test.name, status, body, test.code)
		}
		assertNoLeak(t, test.name+" answer", body, append(coordinateForms(interiorInput, exteriorInput), sentinelName))
	}
	if len(a.weather.recorded()) != sent {
		t.Fatal("a refused consultation reached the weather source")
	}
}

// assertCacheContents requires every stored effective point to be one the
// source returned for centre, and the stored free text to hold the centre
// but no forbidden value.
func (a *privacyAPI) assertCacheContents(t *testing.T, centre forecast.Point, forbidden []string) {
	t.Helper()
	stored := a.ownedEffectivePoints(t)
	for _, point := range stored {
		if !slices.Contains(effectivePoints(centre), point) {
			t.Errorf("stored effective point %v is not one the source returned", point)
		}
	}
	text, responses := a.ownedCacheText(t)
	if len(stored) == 0 || responses == 0 || !strings.Contains(text, strconv.FormatFloat(centre.Latitude, 'g', -1, 64)) {
		t.Fatalf("cache holds %d effective points and %d raw responses, want the centre's", len(stored), responses)
	}
	assertNoLeak(t, "stored cache", text, forbidden)
}

// assertWeatherRequests requires every weather request to ask for one of the
// cell centres with the fixed identity and nothing of the visitor or input.
func (a *privacyAPI) assertWeatherRequests(t *testing.T, centres []forecast.Point, forbidden []string) {
	t.Helper()
	for _, sent := range a.weather.recorded() {
		centre, ok := requestedCentre(sent.url.Query().Get("coords"))
		if !ok || !slices.Contains(centres, centre) {
			t.Errorf("weather request asked for %q, want a cell centre", sent.url.Query().Get("coords"))
		}
		if got := sent.header.Values("User-Agent"); !slices.Equal(got, []string{"saefora"}) {
			t.Errorf("weather request User-Agent = %v, want saefora", got)
		}
		assertNoLeak(t, "weather request", sent.url.String()+fmt.Sprint(sent.header), forbidden)
	}
}

// A content update must invalidate a snapshot even when every row count stays fixed.
func TestLocationExperiencePrivacyStorageSnapshotDetectsUpdatedRow(t *testing.T) {
	api := startPrivacyAPI(t)
	before := takeSnapshot(t, api.pool)
	_, err := api.pool.Exec(context.Background(), `UPDATE forecast_runs SET model_run = model_run + interval '1 minute' WHERE id = $1`, api.runID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(snapshotChanges(before, takeSnapshot(t, api.pool), nil), "forecast_runs") {
		t.Fatal("snapshot missed a changed existing row")
	}
}
