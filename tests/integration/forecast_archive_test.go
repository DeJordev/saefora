//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

func archiveStores(t *testing.T) (*forecastpostgres.ValueStore, *generated.Queries, *forecastpostgres.TargetRegistry, *pgxpool.Pool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return forecastpostgres.NewValueStore(pool), generated.New(pool), forecastpostgres.NewTargetRegistry(pool), pool
}

// mustExec runs sql against pool, failing the test on error. Used from
// t.Cleanup closures, where a failed teardown query should still fail the
// test rather than pass silently.
func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()

	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// archiveTargetRevision registers a fresh reference at a coordinate unique
// to the calling test and returns its target revision id, removing both
// rows on cleanup.
func archiveTargetRevision(t *testing.T, registry *forecastpostgres.TargetRegistry, pool *pgxpool.Pool, sourceReference string, point forecast.Point) forecast.TargetRevisionID {
	t.Helper()

	ref, err := registry.Register(context.Background(), "forecast-archive-test", sourceReference, point)
	if err != nil {
		t.Fatalf("register forecast target: %v", err)
	}
	t.Cleanup(func() {
		mustExec(t, pool, `DELETE FROM forecast_values WHERE target_revision_id = $1`, int64(ref.Revision))
		mustExec(t, pool, `DELETE FROM forecast_sky_conditions WHERE target_revision_id = $1`, int64(ref.Revision))
		mustExec(t, pool, `DELETE FROM forecast_solar_days WHERE target_revision_id = $1`, int64(ref.Revision))
		mustExec(t, pool, `DELETE FROM forecast_solar_absences WHERE target_revision_id = $1`, int64(ref.Revision))
		mustExec(t, pool, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`,
			"forecast-archive-test", sourceReference)
		mustExec(t, pool, `DELETE FROM forecast_target_revisions WHERE latitude = $1 AND longitude = $2`,
			point.Latitude, point.Longitude)
	})
	return ref.Revision
}

func archiveNumericValue(effectivePoint forecast.Point, validInstant time.Time, value float64) forecast.NumericValue {
	return forecast.NumericValue{
		Model:          "WRF",
		Grid:           "1km",
		ModelRun:       time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC),
		ValidInstant:   validInstant,
		Variable:       forecast.VariableAirTemperature,
		Unit:           forecast.UnitDegreesCelsius,
		Value:          value,
		EffectivePoint: effectivePoint,
		Provenance:     forecast.Provenance{SourceField: "temperature", SourceVersion: "v1"},
	}
}

// assertEffectivePoint fails the test unless gotLatitude/gotLongitude
// match want exactly.
func assertEffectivePoint(t *testing.T, want forecast.Point, gotLatitude, gotLongitude float64) {
	t.Helper()

	if gotLatitude != want.Latitude || gotLongitude != want.Longitude {
		t.Fatalf("expected effective point %v, got (%v, %v)", want, gotLatitude, gotLongitude)
	}
}

// assertProvenance fails the test unless gotSourceField/gotSourceVersion
// match want exactly.
func assertProvenance(t *testing.T, want forecast.Provenance, gotSourceField, gotSourceVersion string) {
	t.Helper()

	if gotSourceField != want.SourceField || gotSourceVersion != want.SourceVersion {
		t.Fatalf("expected provenance %+v, got %s/%s", want, gotSourceField, gotSourceVersion)
	}
}

func archiveSkyCondition(effectivePoint forecast.Point, validInstant time.Time, code string) forecast.SkyCondition {
	return forecast.SkyCondition{
		Model:          "WRF",
		Grid:           "1km",
		ModelRun:       time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC),
		ValidInstant:   validInstant,
		Code:           code,
		EffectivePoint: effectivePoint,
		Provenance:     forecast.Provenance{SourceField: "sky_state", SourceVersion: "v1"},
	}
}

func TestForecastArchiveRoundTripsNumericValue(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 43.21, Longitude: -8.51}
	revision := archiveTargetRevision(t, registry, pool, "round-trip-numeric", point)
	validInstant := time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC)
	want := archiveNumericValue(point, validInstant, 18.4)
	ctx := context.Background()

	if _, err := store.StoreValue(ctx, revision, want); err != nil {
		t.Fatalf("store value: %v", err)
	}

	rows, err := queries.ListForecastValuesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list values: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 row, got %d", len(rows))
	}
	assertArchivedNumericValue(t, rows[0], want)
}

// assertArchivedNumericValue requires row to hold every field of want.
func assertArchivedNumericValue(t *testing.T, got generated.ForecastValue, want forecast.NumericValue) {
	t.Helper()
	if got.Model != want.Model || got.Grid != want.Grid {
		t.Fatalf("expected model/grid %s/%s, got %s/%s", want.Model, want.Grid, got.Model, got.Grid)
	}
	if !got.ModelRun.Time.Equal(want.ModelRun) {
		t.Fatalf("expected model run %v, got %v", want.ModelRun, got.ModelRun.Time)
	}
	if !got.ValidInstant.Time.Equal(want.ValidInstant) {
		t.Fatalf("expected valid instant %v, got %v", want.ValidInstant, got.ValidInstant.Time)
	}
	if got.Variable != string(want.Variable) || got.Unit != string(want.Unit) {
		t.Fatalf("expected variable/unit %s/%s, got %s/%s", want.Variable, want.Unit, got.Variable, got.Unit)
	}
	if got.Value != want.Value {
		t.Fatalf("expected value %v, got %v", want.Value, got.Value)
	}
	assertEffectivePoint(t, want.EffectivePoint, got.EffectiveLatitude, got.EffectiveLongitude)
	assertProvenance(t, want.Provenance, got.SourceField, got.SourceVersion)
}

func TestForecastArchiveRoundTripsSkyCondition(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 43.22, Longitude: -8.52}
	revision := archiveTargetRevision(t, registry, pool, "round-trip-sky", point)
	validInstant := time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC)
	want := archiveSkyCondition(point, validInstant, "clear_sky")
	ctx := context.Background()

	if _, err := store.StoreSkyCondition(ctx, revision, want); err != nil {
		t.Fatalf("store sky condition: %v", err)
	}

	rows, err := queries.ListForecastSkyConditionsForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list sky conditions: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 row, got %d", len(rows))
	}
	got := rows[0]
	if got.Model != want.Model || got.Grid != want.Grid {
		t.Fatalf("expected model/grid %s/%s, got %s/%s", want.Model, want.Grid, got.Model, got.Grid)
	}
	if !got.ModelRun.Time.Equal(want.ModelRun) {
		t.Fatalf("expected model run %v, got %v", want.ModelRun, got.ModelRun.Time)
	}
	if !got.ValidInstant.Time.Equal(want.ValidInstant) {
		t.Fatalf("expected valid instant %v, got %v", want.ValidInstant, got.ValidInstant.Time)
	}
	if got.Code != want.Code {
		t.Fatalf("expected code %s, got %s", want.Code, got.Code)
	}
	assertEffectivePoint(t, want.EffectivePoint, got.EffectiveLatitude, got.EffectiveLongitude)
	assertProvenance(t, want.Provenance, got.SourceField, got.SourceVersion)
}

func TestForecastArchiveReplayingIdenticalValueChangesNoRow(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 43.23, Longitude: -8.53}
	revision := archiveTargetRevision(t, registry, pool, "replay-identical", point)
	validInstant := time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC)
	value := archiveNumericValue(point, validInstant, 18.4)
	ctx := context.Background()

	if _, err := store.StoreValue(ctx, revision, value); err != nil {
		t.Fatalf("first store: %v", err)
	}
	first, err := queries.ListForecastValuesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list after first store: %v", err)
	}
	if len(first) != 1 {
		t.Fatalf("expected exactly 1 row after first store, got %d", len(first))
	}

	if _, err := store.StoreValue(ctx, revision, value); err != nil {
		t.Fatalf("second (replay) store: %v", err)
	}
	second, err := queries.ListForecastValuesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list after replay: %v", err)
	}
	if len(second) != 1 {
		t.Fatalf("expected exactly 1 row after replaying an identical value, got %d", len(second))
	}
	if second[0].ID != first[0].ID {
		t.Fatalf("expected the same row id after an identical replay, got %d then %d", first[0].ID, second[0].ID)
	}
}

func TestForecastArchiveLatestValueWins(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 43.24, Longitude: -8.54}
	revision := archiveTargetRevision(t, registry, pool, "latest-value-wins", point)
	validInstant := time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC)
	ctx := context.Background()

	if _, err := store.StoreValue(ctx, revision, archiveNumericValue(point, validInstant, 18.4)); err != nil {
		t.Fatalf("store original value: %v", err)
	}
	if _, err := store.StoreValue(ctx, revision, archiveNumericValue(point, validInstant, 19.1)); err != nil {
		t.Fatalf("store corrected value: %v", err)
	}

	rows, err := queries.ListForecastValuesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list values: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected exactly 1 row after a correction, got %d", len(rows))
	}
	if rows[0].Value != 19.1 {
		t.Fatalf("expected the latest value 19.1 to win, got %v", rows[0].Value)
	}
}

func TestForecastArchiveKeepsDistinctSeriesIdentitiesSeparate(t *testing.T) {
	store, queries, registry, pool := archiveStores(t)
	point := forecast.Point{Latitude: 43.25, Longitude: -8.55}
	revision := archiveTargetRevision(t, registry, pool, "distinct-series", point)
	validInstant := time.Date(2026, 9, 21, 6, 0, 0, 0, time.UTC)
	ctx := context.Background()

	temperature := archiveNumericValue(point, validInstant, 18.4)
	windSpeed := temperature
	windSpeed.Variable = forecast.VariableWindSpeed
	windSpeed.Unit = forecast.UnitMetresPerSecond
	windSpeed.Value = 4.2

	later := temperature
	later.ValidInstant = validInstant.Add(time.Hour)
	later.Value = 17.9

	if _, err := store.StoreValue(ctx, revision, temperature); err != nil {
		t.Fatalf("store temperature: %v", err)
	}
	if _, err := store.StoreValue(ctx, revision, windSpeed); err != nil {
		t.Fatalf("store wind speed: %v", err)
	}
	if _, err := store.StoreValue(ctx, revision, later); err != nil {
		t.Fatalf("store later instant: %v", err)
	}

	rows, err := queries.ListForecastValuesForTargetRevision(ctx, int64(revision))
	if err != nil {
		t.Fatalf("list values: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 distinct rows, got %d", len(rows))
	}
}
