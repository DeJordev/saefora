//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestForecastPointCacheSchema(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()

	for _, table := range []string{
		"forecast_point_generations",
		"forecast_point_values",
		"forecast_point_value_absences",
		"forecast_point_solar_days",
		"forecast_point_solar_absences",
		"forecast_point_raw_responses",
	} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, "public."+table).Scan(&exists); err != nil {
			t.Fatalf("inspect cache table %s: %v", table, err)
		}
		if !exists {
			t.Errorf("expected point-cache table %s", table)
		}
	}

	rows, err := pool.Query(ctx, `
		SELECT table_name, column_name
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name LIKE 'forecast_point_%'`)
	if err != nil {
		t.Fatalf("inspect point-cache columns: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			t.Fatalf("read point-cache column: %v", err)
		}
		switch column {
		case "requested_latitude", "requested_longitude", "input_latitude", "input_longitude", "requested_point", "center_latitude", "center_longitude", "requester":
			t.Errorf("private point data column %s.%s must not exist", table, column)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate point-cache columns: %v", err)
	}
}

func TestForecastPointCachePersistsCompleteGenerationAcrossRestart(t *testing.T) {
	ctx := context.Background()
	databaseURL := os.Getenv("DATABASE_URL")
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()
	model := "point-cache-restart-" + t.Name()
	modelRun := time.Date(2026, 9, 23, 6, 0, 0, 0, time.UTC)
	runID, advanced, err := observeRun(ctx, pool, model, "1km", modelRun)
	if err != nil || !advanced {
		t.Fatalf("observe cache run: advanced=%v, err=%v", advanced, err)
	}
	cell := forecast.PointGridCell{
		EastingIndex: 123, NorthingIndex: 456,
		Center: forecast.Point{Longitude: -8.5, Latitude: 42.5},
	}
	validAt := modelRun.Add(time.Hour)
	originalInput := forecast.Point{Longitude: -8.499, Latitude: 42.501}
	generation := forecast.PointGeneration{
		RunID: runID,
		Cell:  cell,
		Values: []forecast.NumericValue{{
			Model: model, Grid: "1km", ModelRun: modelRun, ValidInstant: validAt,
			Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius,
			Value: 17.25, RequestedPoint: originalInput,
			EffectivePoint: forecast.Point{Longitude: -8.49, Latitude: 42.51},
			Provenance:     forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
		}},
		Absences: []forecast.NumericAbsence{{
			Cause: forecast.CauseSourceAbsent, SourceField: "snow_level",
			RequestedPoint: originalInput, ValidInstant: validAt, Detail: "missing_hour",
		}},
		SolarDays: []forecast.SolarDay{{
			Point: originalInput, Date: forecast.CivilDate{Year: 2026, Month: time.September, Day: 23},
			Sunrise: modelRun.Add(-time.Hour), SolarNoon: modelRun.Add(6 * time.Hour),
			Sunset: modelRun.Add(13 * time.Hour), Duration: 12 * time.Hour,
			Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: "fixture-v1"},
		}},
		SolarAbsences: []forecast.SolarAbsence{{
			Cause: forecast.CauseSourceAbsent, Point: originalInput,
			Date: forecast.CivilDate{Year: 2026, Month: time.September, Day: 24}, Detail: "not_published",
		}},
		RawResponses: []forecast.PointRawResponse{{
			RetrievedAt: modelRun.Add(time.Minute), Response: []byte(`{"fixture":"numeric"}`),
		}, {
			RetrievedAt: modelRun.Add(2 * time.Minute), Response: []byte(`{"fixture":"solar"}`),
		}},
	}

	stored, err := forecastpostgres.NewPointCacheStore(pool).Fill(ctx, generation)
	if err != nil {
		t.Fatalf("fill point cache: %v", err)
	}
	want := generation
	want.Values = append([]forecast.NumericValue(nil), generation.Values...)
	want.Values[0].RequestedPoint = cell.Center
	want.Absences = append([]forecast.NumericAbsence(nil), generation.Absences...)
	want.Absences[0].RequestedPoint = cell.Center
	want.SolarDays = append([]forecast.SolarDay(nil), generation.SolarDays...)
	want.SolarDays[0].Point = cell.Center
	want.SolarAbsences = append([]forecast.SolarAbsence(nil), generation.SolarAbsences...)
	want.SolarAbsences[0].Point = cell.Center
	if !reflect.DeepEqual(stored, want) {
		t.Fatalf("filled generation differs from normalized input:\n got %#v\nwant %#v", stored, want)
	}
	pool.Close()

	reopened, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("reopen database pool: %v", err)
	}
	defer reopened.Close()
	defer cleanupPointCacheRun(t, reopened, model)
	got, hit, err := forecastpostgres.NewPointCacheStore(reopened).Get(ctx, runID, cell)
	if err != nil || !hit {
		t.Fatalf("read persisted point cache: hit=%v, err=%v", hit, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reopened generation differs:\n got %#v\nwant %#v", got, want)
	}
}

func TestForecastPointCacheConcurrentSameKeyFillsOneGeneration(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()
	model := "point-cache-concurrent-" + t.Name()
	defer cleanupPointCacheRun(t, pool, model)
	modelRun := time.Date(2026, 9, 23, 8, 0, 0, 0, time.UTC)
	runID := observeNewRun(ctx, t, pool, "observe cache run", model, "1km", modelRun)
	cell := forecast.PointGridCell{
		EastingIndex: 789, NorthingIndex: 987,
		Center: forecast.Point{Longitude: -8.4, Latitude: 42.6},
	}
	generation := forecast.PointGeneration{
		RunID: runID,
		Cell:  cell,
		Values: []forecast.NumericValue{{
			Model: model, Grid: "1km", ModelRun: modelRun, ValidInstant: modelRun.Add(time.Hour),
			Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 16,
			RequestedPoint: cell.Center, EffectivePoint: cell.Center,
			Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
		}},
	}

	results, errs := fillPointGenerationConcurrently(ctx, forecastpostgres.NewPointCacheStore(pool), generation, 8)
	for i, err := range errs {
		if err != nil {
			t.Fatalf("filler %d: %v", i, err)
		}
		if !reflect.DeepEqual(results[i], generation) {
			t.Errorf("filler %d received different generation: %#v", i, results[i])
		}
	}
	assertOneCoherentGeneration(ctx, t, pool, runID, cell)
}

// fillPointGenerationConcurrently releases fillers concurrent fills of
// generation and returns each one's result and error by index.
func fillPointGenerationConcurrently(ctx context.Context, store *forecastpostgres.PointCacheStore, generation forecast.PointGeneration, fillers int) ([]forecast.PointGeneration, []error) {
	results := make([]forecast.PointGeneration, fillers)
	errs := make([]error, fillers)
	var wait sync.WaitGroup
	wait.Add(fillers)
	for i := range fillers {
		go func(index int) {
			defer wait.Done()
			results[index], errs[index] = store.Fill(ctx, generation)
		}(i)
	}
	wait.Wait()
	return results, errs
}

// assertOneCoherentGeneration requires exactly one generation header, with
// exactly one value, for runID and cell.
func assertOneCoherentGeneration(ctx context.Context, t *testing.T, pool *pgxpool.Pool, runID forecast.RunID, cell forecast.PointGridCell) {
	t.Helper()
	var headers, values int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_point_generations WHERE run_id = $1 AND easting_index = $2 AND northing_index = $3`, runID, cell.EastingIndex, cell.NorthingIndex).Scan(&headers); err != nil {
		t.Fatalf("count point generation headers: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_point_values WHERE generation_id IN (SELECT id FROM forecast_point_generations WHERE run_id = $1 AND easting_index = $2 AND northing_index = $3)`, runID, cell.EastingIndex, cell.NorthingIndex).Scan(&values); err != nil {
		t.Fatalf("count point generation values: %v", err)
	}
	if headers != 1 || values != 1 {
		t.Fatalf("expected one coherent generation and value, got headers=%d values=%d", headers, values)
	}
}

func TestForecastPointCacheFailedChildWriteLeavesNoPartialGeneration(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	defer pool.Close()
	model := "point-cache-rollback-" + t.Name()
	defer cleanupPointCacheRun(t, pool, model)
	modelRun := time.Date(2026, 9, 23, 10, 0, 0, 0, time.UTC)
	runID, advanced, err := observeRun(ctx, pool, model, "1km", modelRun)
	if err != nil || !advanced {
		t.Fatalf("observe cache run: advanced=%v err=%v", advanced, err)
	}
	cell := forecast.PointGridCell{EastingIndex: 345, NorthingIndex: 678, Center: forecast.Point{Longitude: -8.35, Latitude: 42.65}}
	generation := completePointGeneration(model, runID, modelRun, cell)
	generation.Values = append(generation.Values, generation.Values[0])
	_, err = forecastpostgres.NewPointCacheStore(pool).Fill(ctx, generation)
	if !errors.Is(err, forecastpostgres.ErrPointCacheStorage) {
		t.Fatalf("duplicate child identity should fail as a safe storage error, got %v", err)
	}
	if strings.Contains(err.Error(), "forecast_point_values") || strings.Contains(err.Error(), "345") || strings.Contains(err.Error(), "678") {
		t.Fatalf("storage error exposed SQL detail or cell identity: %v", err)
	}
	assertPointGenerationCounts(t, pool, runID, cell, 0, 0, 0, 0, 0, 0)
}
