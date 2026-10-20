//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

// The detail browser smoke owns list band 16 and the WRF 1 km run of
// detailSmokeRun, which no other test publishes in or promotes. It fails
// before writing when either already holds rows, never deleting them.
// The promoted-run pointer is shared with every forecast-mutating test, so
// none of them run concurrently with this owner.
const detailBrowserSmokeBand = 16

var (
	detailSmokeRun = time.Date(2097, 6, 1, 0, 0, 0, 0, time.UTC)
	// detailSmokeConsultedAt is the fixed consultation instant; candidates
	// start at the next whole hour, run+6h.
	detailSmokeConsultedAt = detailSmokeRun.Add(5*time.Hour + 30*time.Minute)
)

// The owned archive holds hourly values from run+1h to run+49h, so four-hour
// candidates start hourly from run+6h to run+45h: two Europe/Madrid days.
const (
	detailSmokeFirstValue  = time.Hour
	detailSmokeValueHours  = 48
	detailSmokeMinutes     = 220
	detailSmokeHours       = 4
	detailSmokeAscent      = 40
	detailSmokeNameGL      = "Ruta da proba de navegador da ficha"
	detailSmokeNameES      = "Ruta de la prueba de navegador de la ficha"
	detailSmokeDescription = "Ruta publicada só para a proba de navegador da ficha."
)

// detailSmokeCandidateStarts returns the expected hourly candidate starts.
func detailSmokeCandidateStarts() []time.Time {
	first := detailSmokeConsultedAt.Truncate(time.Hour).Add(time.Hour)
	last := detailSmokeRun.Add(detailSmokeFirstValue + detailSmokeValueHours*time.Hour - detailSmokeHours*time.Hour)
	var starts []time.Time
	for start := first; !start.After(last); start = start.Add(time.Hour) {
		starts = append(starts, start)
	}
	return starts
}

// requireDetailSmokeReservations fails, without deleting anything, when the
// band holds a route revision or forecast target or the owned run already
// has rows, which an interrupted earlier run would leave behind.
func requireDetailSmokeReservations(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if routes := bandRevisionRoutes(t, pool, detailBrowserSmokeBand); len(routes) > 0 {
		t.Fatalf("detail smoke band %d already holds route revisions of %v; review and remove them by id before rerunning", detailBrowserSmokeBand, routes)
	}
	if targets, runs, values := detailSmokeArchiveRows(t, pool); targets+runs+values > 0 {
		t.Fatalf("detail smoke reservations are taken: %d forecast targets in band %d, %d runs and %d values of run %s; review them before rerunning",
			targets, detailBrowserSmokeBand, runs, values, detailSmokeRun.Format(time.RFC3339))
	}
}

// bandRevisionRoutes returns the routes whose revision tracks touch band's
// area, published or not.
func bandRevisionRoutes(t *testing.T, pool *pgxpool.Pool, band int) []uuid.UUID {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	area := bandArea(band)
	rows, err := pool.Query(ctx, `
		SELECT DISTINCT route_id FROM route_revisions
		WHERE track && ST_MakeEnvelope($1, $2, $3, $4, 4326)
		ORDER BY route_id`, area.West, area.South, area.East, area.North)
	if err != nil {
		t.Fatalf("read band %d routes: %v", band, err)
	}
	routes, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		t.Fatalf("read band %d routes: %v", band, err)
	}
	return routes
}

// detailSmokeArchiveRows counts forecast targets inside the band and the
// owned run's runs and values.
func detailSmokeArchiveRows(t *testing.T, pool *pgxpool.Pool) (targets, runs, values int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	area := bandArea(detailBrowserSmokeBand)
	err := pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM forecast_target_revisions
			 WHERE longitude BETWEEN $1 AND $3 AND latitude BETWEEN $2 AND $4),
			(SELECT count(*) FROM forecast_runs WHERE model = 'WRF' AND grid = '1km' AND model_run = $5),
			(SELECT count(*) FROM forecast_values WHERE model_run = $5)`,
		area.West, area.South, area.East, area.North, detailSmokeRun).Scan(&targets, &runs, &values)
	if err != nil {
		t.Fatalf("read detail smoke reservations: %v", err)
	}
	return targets, runs, values
}

// publishDetailSmokeRoute publishes the owned reviewed bilingual route in
// the band and returns its id and staged targets in editorial order.
func publishDetailSmokeRoute(t *testing.T, f stagingFixture) (uuid.UUID, []forecast.TargetRevisionID) {
	t.Helper()
	routeID := f.importListDraft(t, bandTrack(0), detailBrowserSmokeBand)
	f.editDraft(t, routeID, 1, drafts.EditInput{NameGL: drafts.Set(detailSmokeNameGL), NameES: drafts.Set(detailSmokeNameES),
		ShortDescriptionES: drafts.Set(detailSmokeDescription)})
	// Changed Spanish text is pending until a later edit reviews it.
	reviewed := true
	f.editDraft(t, routeID, 1, drafts.EditInput{IntendedDurationMinutes: drafts.Set(detailSmokeMinutes), SpanishReviewed: &reviewed})
	f.approve(t, routeID, 1)
	staged := f.stage(t, routeID, 1)
	if _, err := f.publisher(time.Now()).Promote(context.Background(), promotion(routeID, 1, "editora")); err != nil {
		t.Fatalf("publish detail smoke route: %v", err)
	}
	return routeID, stagedTargetIDs(staged)
}

// promoteDetailSmokeRun stores the owned run's values and solar days at
// every target's own point, promotes it and returns its id. Its cleanup runs after the API and
// Caddy stop and before the route's own cleanups; it restores the exact previous
// pointer only while it still names the owned run; a pointer another run
// moved is reported as a conflict and left untouched.
func promoteDetailSmokeRun(t *testing.T, pool *pgxpool.Pool, targets []forecast.TargetRevisionID) forecast.RunID {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	previous := promotedRunID(t, ctx, pool)
	var runID forecast.RunID
	t.Cleanup(func() { cleanupDetailSmokeRun(t, pool, previous, runID, targets) })
	for _, target := range targets {
		seedDetailSmokeValues(t, ctx, pool, target)
	}
	runs := forecastpostgres.NewRunStore(pool)
	passID, stored, err := runs.BeginPass(ctx, "WRF", "1km", detailSmokeRun, targets)
	if err != nil {
		t.Fatalf("begin detail smoke pass: %v", err)
	}
	runID = stored
	for _, target := range targets {
		if err := runs.RecordAttempt(ctx, passID, target, true); err != nil {
			t.Fatalf("record detail smoke attempt: %v", err)
		}
	}
	if promoted, err := runs.PromotePass(ctx, passID); err != nil || !promoted {
		t.Fatalf("promote detail smoke run: promoted=%v error=%v", promoted, err)
	}
	if current := promotedRunID(t, ctx, pool); current == nil || *current != int64(runID) {
		t.Fatalf("promoted run is %v after promoting %d", current, runID)
	}
	return runID
}

func seedDetailSmokeValues(t *testing.T, ctx context.Context, pool *pgxpool.Pool, target forecast.TargetRevisionID) {
	t.Helper()
	var point forecast.Point
	if err := pool.QueryRow(ctx, `SELECT latitude, longitude FROM forecast_target_revisions WHERE id = $1`, int64(target)).
		Scan(&point.Latitude, &point.Longitude); err != nil {
		t.Fatalf("read detail smoke target point: %v", err)
	}
	values := forecastpostgres.NewValueStore(pool)
	// Ingestion stores MeteoSIX solar information per civil date beside the
	// run; these are the early-June times on the north Lugo coast.
	for date := detailSmokeRun; !date.After(detailSmokeRun.Add(2 * 24 * time.Hour)); date = date.Add(24 * time.Hour) {
		sunrise, sunset := date.Add(4*time.Hour+59*time.Minute), date.Add(20*time.Hour+8*time.Minute)
		day := forecast.SolarDay{Point: point, Date: forecast.CivilDate{Year: date.Year(), Month: date.Month(), Day: date.Day()},
			Sunrise: sunrise, SolarNoon: date.Add(12*time.Hour + 33*time.Minute), Sunset: sunset, Duration: sunset.Sub(sunrise),
			Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: "v5"}}
		if err := values.StoreSolarDay(ctx, target, day); err != nil {
			t.Fatalf("store detail smoke solar day: %v", err)
		}
	}
	for hour := range detailSmokeValueHours + 1 {
		instant := detailSmokeRun.Add(detailSmokeFirstValue + time.Duration(hour)*time.Hour)
		for _, item := range []struct {
			variable forecast.CanonicalVariable
			unit     forecast.Unit
			value    float64
		}{
			{forecast.VariableAirTemperature, forecast.UnitDegreesCelsius, 14},
			{forecast.VariableWindSpeed, forecast.UnitMetresPerSecond, 3},
			{forecast.VariableHourlyPrecipitation, forecast.UnitMillimetres, 0},
		} {
			_, err := values.StoreValue(ctx, target, forecast.NumericValue{Model: "WRF", Grid: "1km", ModelRun: detailSmokeRun,
				ValidInstant: instant, Variable: item.variable, Unit: item.unit, Value: item.value,
				RequestedPoint: point, EffectivePoint: point, Provenance: forecast.Provenance{SourceField: string(item.variable), SourceVersion: "v5"}})
			if err != nil {
				t.Fatalf("store detail smoke value: %v", err)
			}
		}
	}
}

// cleanupDetailSmokeRun removes the owned values and solar days, restores the promoted-run
// pointer and removes the owned pass and run, in foreign-key order. Each
// step is attempted even when an earlier one failed.
func cleanupDetailSmokeRun(t *testing.T, pool *pgxpool.Pool, previous *int64, runID forecast.RunID, targets []forecast.TargetRevisionID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	exec := func(what, sql string, args ...any) int64 {
		tag, err := pool.Exec(ctx, sql, args...)
		if err != nil {
			t.Errorf("detail smoke cleanup: %s: %v; its removal is unconfirmed", what, err)
			return -1
		}
		return tag.RowsAffected()
	}
	ids := make([]int64, len(targets))
	for i, target := range targets {
		ids[i] = int64(target)
	}
	exec("delete owned values", `DELETE FROM forecast_values WHERE model_run = $1 AND target_revision_id = ANY($2)`, detailSmokeRun, ids)
	exec("delete owned solar days", `DELETE FROM forecast_solar_days WHERE target_revision_id = ANY($1)`, ids)
	if runID == 0 {
		return
	}
	restore := `UPDATE forecast_promoted_runs SET current_run_id = $1 WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $2`
	args := []any{previous, int64(runID)}
	if previous == nil {
		restore = `DELETE FROM forecast_promoted_runs WHERE model = 'WRF' AND grid = '1km' AND current_run_id = $1`
		args = args[1:]
	}
	if restored := exec("restore the promoted run", restore, args...); restored == 0 {
		t.Errorf("the promoted WRF 1 km run moved away from owned run %d during the smoke; left as found, not restored to %v", runID, previous)
	}
	exec("delete owned pass targets", `DELETE FROM forecast_sync_pass_targets WHERE pass_id IN (SELECT id FROM forecast_sync_passes WHERE run_id = $1)`, int64(runID))
	exec("delete owned passes", `DELETE FROM forecast_sync_passes WHERE run_id = $1`, int64(runID))
	exec("delete owned run", `DELETE FROM forecast_runs WHERE id = $1`, int64(runID))
	if current := promotedRunID(t, ctx, pool); !sameRunPointer(current, previous) {
		t.Errorf("promoted run is %v after cleanup, want the previous %v", current, previous)
	}
}

func sameRunPointer(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// verifyDetailSmokeCleanup fails unless the owned route, its references,
// every band revision and target and every row of the owned run are gone.
func verifyDetailSmokeCleanup(t *testing.T, pool *pgxpool.Pool, routeID *uuid.UUID) {
	t.Helper()
	if *routeID != uuid.Nil {
		var rows, references int
		err := pool.QueryRow(context.Background(), `
			SELECT
				(SELECT count(*) FROM routes WHERE id = $1),
				(SELECT count(*) FROM forecast_target_references
				 WHERE source_capability = 'route-catalog' AND source_reference LIKE $2)`,
			*routeID, "route/"+routeID.String()+"/%").Scan(&rows, &references)
		switch {
		case err != nil:
			t.Errorf("verify cleanup of detail smoke route %s: %v; its removal is unconfirmed", *routeID, err)
		case rows != 0 || references != 0:
			t.Errorf("cleanup left detail smoke route %s (%d route rows, %d forecast references)", *routeID, rows, references)
		}
	}
	if routes := bandRevisionRoutes(t, pool, detailBrowserSmokeBand); len(routes) > 0 {
		t.Errorf("detail smoke band %d still holds routes %v after cleanup", detailBrowserSmokeBand, routes)
	}
	if targets, runs, values := detailSmokeArchiveRows(t, pool); targets+runs+values > 0 {
		t.Errorf("cleanup left %d band targets, %d runs and %d values of the owned run", targets, runs, values)
	}
}

// writeDetailSmokeManifest writes manifest to a test-owned temporary file and
// returns its path.
func writeDetailSmokeManifest(t *testing.T, manifest detailSmokeManifest) string {
	t.Helper()
	body, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("encode detail smoke manifest: %v", err)
	}
	path := filepath.Join(t.TempDir(), "detail-smoke-manifest.json")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatalf("write detail smoke manifest: %v", err)
	}
	return path
}
