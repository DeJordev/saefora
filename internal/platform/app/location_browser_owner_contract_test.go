//go:build integration

package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// Over the real proxy, API and database, every journey fills its cell once,
// reuses it for 2→4→6 h and a refresh, and the failure journey proves a real
// miss, a safe temporary failure and a refill. Cleanup restores everything.
func TestLocationExperienceBrowserOwnerServesCachedJourneysAndRecovers(t *testing.T) {
	pool := outsidePool(t)
	before := takeSnapshot(t, pool)
	t.Run("journeys", func(t *testing.T) {
		owner, err := startSmokeOwner(t, smokeOwnerOptions{publicRoot: generatedPublicRoot(t), journeys: smokeJourneys})
		if err != nil {
			t.Fatalf("start owner: %v", err)
		}
		driver := newSmokeDriver(t, owner)
		for _, journey := range smokeJourneys {
			driver.run(t, journey)
		}
		if err := owner.control.verify(); err != nil {
			t.Fatalf("control: %v", err)
		}
		owner.assertPrivateDiagnostics(t)
	})
	assertReleased(t, pool, before)
}

// A failure after the run is owned (here, missing generated pages) is
// reported as an error, and cleanup still restores the database.
func TestLocationExperienceBrowserOwnerReleasesPartialStartup(t *testing.T) {
	pool := outsidePool(t)
	before := takeSnapshot(t, pool)
	t.Run("partial", func(t *testing.T) {
		_, err := startSmokeOwner(t, smokeOwnerOptions{publicRoot: t.TempDir(), journeys: smokeJourneys})
		if err == nil || !strings.Contains(err.Error(), "readiness") {
			t.Fatalf("start = %v, want a readiness failure", err)
		}
	})
	assertReleased(t, pool, before)
}

// The cold checkpoint must reject even a single corrupted effective coordinate
// or extra raw response among otherwise valid, owned cache rows.
func TestLocationExperienceBrowserOwnerRejectsCorruptedColdCache(t *testing.T) {
	pool := outsidePool(t)
	before := takeSnapshot(t, pool)
	t.Run("owned cache", func(t *testing.T) {
		owner, err := startSmokeOwner(t, smokeOwnerOptions{publicRoot: generatedPublicRoot(t), journeys: smokeJourneys})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		journey := smokeJourneys[0]
		cell := journey.point.cell
		driver := newSmokeDriver(t, owner)
		if err := owner.begin(ctx, cell); err != nil {
			t.Fatal(err)
		}
		driver.consultReady(t, journey, journey.point.selected, 2)
		assertCorruptedSmokeCache(t, ctx, owner, cell)
		assertUnexpectedSmokeStorage(t, ctx, owner)
	})
	assertReleased(t, pool, before)
}

func assertUnexpectedSmokeStorage(t *testing.T, ctx context.Context, owner *smokeOwner) {
	t.Helper()
	storage := owner.storage
	// Register exact-row cleanup before inserting a monitored raw response.
	// Its table has no foreign key to the owned run.
	marker := make([]byte, 16)
	if _, err := rand.Read(marker); err != nil {
		t.Fatal("generate monitored response marker")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
		defer cancel()
		if _, err := storage.pool.Exec(cleanup, `DELETE FROM forecast_raw_responses
			WHERE model = $1 AND grid = $2 AND model_run = $3 AND compressed_response = $4`,
			smokeModel, smokeGrid, owner.schedule.modelRun, marker); err != nil {
			t.Errorf("remove owned monitored raw response: %v", err)
		}
	})
	if _, err := storage.pool.Exec(ctx, `INSERT INTO forecast_raw_responses
		(model, grid, model_run, retrieved_at, compressed_response) VALUES ($1, $2, $3, $3, $4)`,
		smokeModel, smokeGrid, owner.schedule.modelRun, marker); err != nil {
		t.Fatalf("insert monitored response sentinel: %v", err)
	}
	if err := storage.onlyOwnedCacheChanged(ctx); err == nil || !strings.Contains(err.Error(), "forecast_raw_responses") {
		t.Errorf("storage check did not detect monitored raw response: %v", err)
	}
	if _, err := storage.pool.Exec(ctx, `INSERT INTO forecast_point_generations (run_id, easting_index, northing_index)
		VALUES ($1, 0, 0)`, storage.runID); err != nil {
		t.Fatalf("insert extra cell sentinel: %v", err)
	}
	if err := storage.onlyOwnedCacheChanged(ctx); err == nil || !strings.Contains(err.Error(), "forecast_point_generations") {
		t.Errorf("storage check did not detect an extra cell: %v", err)
	}
}

func assertCorruptedSmokeCache(t *testing.T, ctx context.Context, owner *smokeOwner, cell smokeCell) {
	t.Helper()
	if err := owner.checkpoint(ctx, cell, "cold"); err != nil {
		t.Fatalf("pristine checkpoint: %v", err)
	}
	const owned = `SELECT id FROM forecast_point_generations WHERE run_id = $1`
	pool, runID := owner.storage.pool, owner.storage.runID
	var extraID int64
	err := pool.QueryRow(ctx, `INSERT INTO forecast_point_raw_responses (generation_id, retrieved_at, compressed_response)
		SELECT generation_id, retrieved_at, compressed_response FROM forecast_point_raw_responses
		WHERE generation_id IN (`+owned+`) RETURNING id`, runID).Scan(&extraID)
	if err != nil {
		t.Fatalf("duplicate owned raw response: %v", err)
	}
	if err := owner.checkpoint(ctx, cell, "cold"); err == nil {
		t.Error("cold checkpoint accepted an extra raw response")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_point_raw_responses WHERE id = $2 AND generation_id IN (`+owned+`)`, runID, extraID); err != nil {
		t.Fatalf("remove duplicate owned raw response: %v", err)
	}
	if err := owner.checkpoint(ctx, cell, "cold"); err != nil {
		t.Fatalf("restored checkpoint: %v", err)
	}
	result, err := pool.Exec(ctx, `UPDATE forecast_point_values SET effective_latitude = effective_latitude + 0.01 WHERE id =
		(SELECT min(id) FROM forecast_point_values WHERE generation_id IN (`+owned+`))`, runID)
	if err != nil || result.RowsAffected() != 1 {
		t.Fatalf("alter one owned effective point: %v", err)
	}
	if err := owner.checkpoint(ctx, cell, "cold"); err == nil {
		t.Error("cold checkpoint accepted a mismatched effective coordinate")
	}
}

// Another active smoke holds the reservation: the owner refuses before any write.
func TestLocationExperienceBrowserOwnerRefusesAnotherActiveSmoke(t *testing.T) {
	pool := outsidePool(t)
	ctx, cancel := context.WithTimeout(context.Background(), smokeDatabaseBound)
	defer cancel()
	holder, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire holder: %v", err)
	}
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_lock($1)`, smokeReservationKey); err != nil {
		t.Fatalf("hold reservation: %v", err)
	}
	before := takeSnapshot(t, pool)
	t.Run("refused", func(t *testing.T) {
		_, err := startSmokeOwner(t, smokeOwnerOptions{publicRoot: generatedPublicRoot(t), journeys: smokeJourneys})
		if !errors.Is(err, errSmokeReserved) {
			t.Fatalf("start = %v, want the reservation refusal", err)
		}
	})
	if changed := snapshotChanges(before, takeSnapshot(t, pool), nil); len(changed) != 0 {
		t.Errorf("refused owner wrote %v", changed)
	}
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_unlock($1)`, smokeReservationKey); err != nil {
		t.Errorf("release holder: %v", err)
	}
	holder.Release()
}

// smokeDriver acts as the browser over HTTP: it sends the page's requests
// through the proxy and the Node process's phases to the control channel.
type smokeDriver struct {
	owner  *smokeOwner
	client *http.Client
}

func newSmokeDriver(t *testing.T, owner *smokeOwner) *smokeDriver {
	t.Helper()
	client := &http.Client{Timeout: 30 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	return &smokeDriver{owner: owner, client: client}
}

// run walks one journey through its control phases, consulting 2→4→6 h
// and refreshing, then failing and recovering when the journey proves it.
func (d *smokeDriver) run(t *testing.T, journey smokeJourney) {
	t.Helper()
	steps := journey.steps()
	next := func() {
		step := steps[0]
		steps = steps[1:]
		control := d.owner.control
		if status := control.send(t, control.token, step.request(control.run, journey.id)); status != http.StatusNoContent {
			t.Fatalf("%s %s = %d: %v", journey.id, step, status, control.verify())
		}
	}
	next()
	point := d.selectPoint(t, journey)
	for _, hours := range []int{2, 4, 6} {
		d.consultReady(t, journey, point, hours)
		if hours == 2 {
			next()
		}
	}
	next()
	d.consultReady(t, journey, point, 6)
	next()
	if journey.failure {
		next()
		status, body := d.post(t, locationEvaluationsPath, locationBody(point, 6))
		var failed smokeAnswer
		if status != http.StatusOK || json.Unmarshal([]byte(body), &failed) != nil || failed.Evaluation.Status != "temporary_failure" {
			t.Fatalf("failing refresh = %d %s, want the safe temporary failure", status, body)
		}
		next()
		d.consultReady(t, journey, point, 6)
	}
	next()
}

// selectPoint is the journey's confirmed point: the typed coordinate, or
// the explicitly chosen non-first NGBE result after search and resolution.
func (d *smokeDriver) selectPoint(t *testing.T, journey smokeJourney) forecast.Point {
	t.Helper()
	if journey.point.id != smokeNamedCase.id {
		return journey.point.selected
	}
	status, body := d.post(t, geographicNameSearchesPath, `{"text":"`+smokeSearchText+`"}`)
	var found struct {
		Results []struct{ Source, ID, Name string } `json:"results"`
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &found) != nil {
		t.Fatalf("search = %d %s", status, body)
	}
	var shown []string
	for _, result := range found.Results {
		shown = append(shown, result.Source+":"+result.ID+":"+result.Name)
	}
	if !slices.Equal(shown, smokeExpectedSearchResults) {
		t.Fatalf("search results = %q, want %q", shown, smokeExpectedSearchResults)
	}
	status, body = d.post(t, geographicNameResolutionsPath, `{"source":"ngbe","id":"`+smokeNamedSelection.id+`"}`)
	var resolved struct {
		Name       string          `json:"name"`
		Coordinate smokeCoordinate `json:"coordinate"`
	}
	if status != http.StatusOK || json.Unmarshal([]byte(body), &resolved) != nil || resolved.Name != smokeNamedSelection.name ||
		resolved.Coordinate.point() != journey.point.selected {
		t.Fatalf("resolution = %d %s, want %q at %+v", status, body, smokeNamedSelection.name, journey.point.selected)
	}
	return resolved.Coordinate.point()
}

type smokeCoordinate struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (c smokeCoordinate) point() forecast.Point {
	return forecast.Point{Longitude: c.Longitude, Latitude: c.Latitude}
}

// smokeAnswer is the part of a ready location answer the smoke checks.
type smokeAnswer struct {
	Selected      smokeCoordinate `json:"selected"`
	DurationHours int             `json:"durationHours"`
	ConsultedAt   time.Time       `json:"consultedAt"`
	Evaluation    struct {
		Status        string `json:"status"`
		PolicyVersion string `json:"policyVersion"`
		Forecast      struct {
			Model         string    `json:"model"`
			Grid          string    `json:"grid"`
			ReferenceTime time.Time `json:"referenceTime"`
		} `json:"forecast"`
		Point struct {
			ForecastCoordinate smokeCoordinate `json:"forecastCoordinate"`
			EffectivePoints    []struct {
				Variable   string          `json:"variable"`
				Coordinate smokeCoordinate `json:"coordinate"`
			} `json:"effectivePoints"`
		} `json:"point"`
		Candidates []struct {
			Start    time.Time `json:"start"`
			End      time.Time `json:"end"`
			Category string    `json:"category"`
		} `json:"candidates"`
	} `json:"evaluation"`
}

// consultReady requires a ready answer whose provenance and selected-day
// windows equal the independent expectations.
func (d *smokeDriver) consultReady(t *testing.T, journey smokeJourney, point forecast.Point, hours int) {
	t.Helper()
	sent := time.Now()
	status, body := d.post(t, locationEvaluationsPath, locationBody(point, hours))
	received := time.Now()
	var answer smokeAnswer
	if status != http.StatusOK || json.Unmarshal([]byte(body), &answer) != nil || answer.Evaluation.Status != "ready" {
		t.Fatalf("%s %d h = %d %s, want ready", journey.id, hours, status, body)
	}
	if !answer.matchesProvenance(journey, point, hours, d.owner.schedule) {
		t.Fatalf("%s %d h provenance differs: %s", journey.id, hours, body)
	}
	if answer.ConsultedAt.Before(sent.Truncate(time.Second)) || answer.ConsultedAt.After(received) {
		t.Errorf("%s %d h consulted at %s, outside %s..%s", journey.id, hours, answer.ConsultedAt, sent, received)
	}
	if day, want := answer.selectedDay(d.owner.schedule), d.owner.schedule.expectedWindows(hours); !slices.Equal(day, want) {
		t.Errorf("%s %d h selected-day windows = %v, want %v", journey.id, hours, day, want)
	}
}

// matchesProvenance compares the answer's input, policy, run and point with
// the reviewed values: the cell centre and only the source's anchors.
func (a smokeAnswer) matchesProvenance(journey smokeJourney, point forecast.Point, hours int, schedule smokeSchedule) bool {
	evaluation := a.Evaluation
	matches := a.Selected.point() == point && a.DurationHours == hours && evaluation.PolicyVersion == smokePolicy &&
		evaluation.Forecast.Model == smokeModel && evaluation.Forecast.Grid == smokeGrid && evaluation.Forecast.ReferenceTime.Equal(schedule.modelRun) &&
		nearPoint(evaluation.Point.ForecastCoordinate.point(), journey.point.cell.centre, 1e-9)
	return matches && a.matchesEffectivePoints(journey.point.cell)
}

// matchesEffectivePoints requires each canonical variable exactly once at its
// reviewed anchor; wind speed and direction deliberately share an anchor.
func (a smokeAnswer) matchesEffectivePoints(cell smokeCell) bool {
	expected := cell.effectiveByVariable()
	for _, effective := range a.Evaluation.Point.EffectivePoints {
		point, known := expected[effective.Variable]
		if !known || !nearPoint(effective.Coordinate.point(), point, 1e-9) {
			return false
		}
		delete(expected, effective.Variable)
	}
	return len(expected) == 0
}

// selectedDay lists the answer's windows starting on the selected Madrid day.
func (a smokeAnswer) selectedDay(schedule smokeSchedule) []smokeWindow {
	var day []smokeWindow
	for _, candidate := range a.Evaluation.Candidates {
		if local := candidate.Start.In(smokeMadrid); local.Year() == schedule.day.Year() && local.YearDay() == schedule.day.YearDay() {
			day = append(day, smokeWindow{start: candidate.Start.UTC(), end: candidate.End.UTC(), category: candidate.Category})
		}
	}
	return day
}

// post sends body through the proxy as the page does; every answer must forbid caching.
func (d *smokeDriver) post(t *testing.T, path, body string) (int, string) {
	t.Helper()
	response, err := d.client.Post(d.owner.site+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()
	served, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("POST %s: Cache-Control %q, %v; want a no-store answer", path, response.Header.Get("Cache-Control"), err)
	}
	return response.StatusCode, string(served)
}

// Every variable must retain its own reviewed anchor, even when two variables
// share a coordinate. A subset or reassignment cannot prove provenance.
func TestLocationExperienceBrowserOwnerRejectsIncompleteOrReassignedProvenance(t *testing.T) {
	schedule := newSmokeSchedule(smokeContractBaseline)
	journey := smokeJourneys[0]
	var answer smokeAnswer
	body := `{"selected":{"latitude":42.87734,"longitude":-8.04813},"durationHours":2,
 "evaluation":{"policyVersion":"hiking-v1","forecast":{"model":"WRF","grid":"1km","referenceTime":"2026-11-15T09:00:00Z"},
 "point":{"forecastCoordinate":{"latitude":42.878390887,"longitude":-8.047988684},"effectivePoints":[
 {"variable":"air_temperature","coordinate":{"latitude":42.878790887,"longitude":-8.046788684}},
 {"variable":"hourly_precipitation","coordinate":{"latitude":42.878390887,"longitude":-8.047988684}},
 {"variable":"wind_speed","coordinate":{"latitude":42.879190887,"longitude":-8.049488684}},
 {"variable":"wind_direction","coordinate":{"latitude":42.879190887,"longitude":-8.049488684}},
 {"variable":"snow_level","coordinate":{"latitude":42.877290887,"longitude":-8.045888684}}]}}}`
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatal(err)
	}
	if !answer.matchesProvenance(journey, journey.point.selected, 2, schedule) {
		t.Fatal("reviewed provenance was rejected")
	}
	answer.Evaluation.Point.EffectivePoints = answer.Evaluation.Point.EffectivePoints[:1]
	if answer.matchesProvenance(journey, journey.point.selected, 2, schedule) {
		t.Error("accepted missing variables")
	}
	cases := map[string]string{
		"reassigned coordinate": strings.Replace(body, `42.878790887,"longitude":-8.046788684`, `42.878390887,"longitude":-8.047988684`, 1),
		"duplicate variable":    strings.Replace(body, `"variable":"wind_direction"`, `"variable":"wind_speed"`, 1),
		"unknown variable":      strings.Replace(body, `"variable":"snow_level"`, `"variable":"unknown"`, 1),
	}
	for name, payload := range cases {
		if err := json.Unmarshal([]byte(payload), &answer); err != nil {
			t.Fatal(err)
		}
		if answer.matchesProvenance(journey, journey.point.selected, 2, schedule) {
			t.Errorf("accepted %s", name)
		}
	}
}
