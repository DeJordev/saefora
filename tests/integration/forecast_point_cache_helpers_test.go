//go:build integration

package integration_test

import (
	"context"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
	"github.com/jackc/pgx/v5/pgxpool"
)

func completePointGeneration(model string, runID forecast.RunID, modelRun time.Time, cell forecast.PointGridCell) forecast.PointGeneration {
	validAt := modelRun.Add(time.Hour)
	return forecast.PointGeneration{
		RunID: runID,
		Cell:  cell,
		Values: []forecast.NumericValue{{
			Model: model, Grid: "1km", ModelRun: modelRun, ValidInstant: validAt,
			Variable: forecast.VariableAirTemperature, Unit: forecast.UnitDegreesCelsius, Value: 17,
			RequestedPoint: cell.Center, EffectivePoint: cell.Center,
			Provenance: forecast.Provenance{SourceField: "temperature", SourceVersion: "fixture-v1"},
		}},
		Absences: []forecast.NumericAbsence{{
			Cause: forecast.CauseSourceAbsent, SourceField: "snow_level", RequestedPoint: cell.Center,
			ValidInstant: validAt, Detail: "missing_hour",
		}},
		SolarDays: []forecast.SolarDay{{
			Point: cell.Center, Date: forecast.CivilDate{Year: modelRun.Year(), Month: modelRun.Month(), Day: modelRun.Day()},
			Sunrise: modelRun.Add(-time.Hour), SolarNoon: modelRun.Add(6 * time.Hour), Sunset: modelRun.Add(13 * time.Hour),
			Duration: 12 * time.Hour, Provenance: forecast.Provenance{SourceField: "solar", SourceVersion: "fixture-v1"},
		}},
		SolarAbsences: []forecast.SolarAbsence{{
			Cause: forecast.CauseSourceAbsent, Point: cell.Center,
			Date: forecast.CivilDate{Year: modelRun.Year(), Month: modelRun.Month(), Day: modelRun.Day() + 1}, Detail: "not_published",
		}},
		RawResponses: []forecast.PointRawResponse{{RetrievedAt: modelRun.Add(time.Minute), Response: []byte(`{"cache":"numeric"}`)}, {
			RetrievedAt: modelRun.Add(2 * time.Minute), Response: []byte(`{"cache":"solar"}`),
		}},
	}
}

func assertPointGenerationCounts(t *testing.T, pool *pgxpool.Pool, runID forecast.RunID, cell forecast.PointGridCell, wantHeaders, wantValues, wantAbsences, wantSolar, wantSolarAbsences, wantRaw int) {
	t.Helper()
	var headers, values, absences, solar, solarAbsences, raw int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM forecast_point_generations WHERE run_id = $1 AND easting_index = $2 AND northing_index = $3`, runID, cell.EastingIndex, cell.NorthingIndex).Scan(&headers); err != nil {
		t.Fatalf("count point generation headers: %v", err)
	}
	for table, target := range map[string]*int{
		"forecast_point_values": &values, "forecast_point_value_absences": &absences,
		"forecast_point_solar_days": &solar, "forecast_point_solar_absences": &solarAbsences,
		"forecast_point_raw_responses": &raw,
	} {
		query := `SELECT count(*) FROM ` + table + ` WHERE generation_id IN (SELECT id FROM forecast_point_generations WHERE run_id = $1 AND easting_index = $2 AND northing_index = $3)`
		if err := pool.QueryRow(context.Background(), query, runID, cell.EastingIndex, cell.NorthingIndex).Scan(target); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
	}
	if headers != wantHeaders || values != wantValues || absences != wantAbsences || solar != wantSolar || solarAbsences != wantSolarAbsences || raw != wantRaw {
		t.Fatalf("point generation counts = (%d,%d,%d,%d,%d,%d), want (%d,%d,%d,%d,%d,%d)", headers, values, absences, solar, solarAbsences, raw, wantHeaders, wantValues, wantAbsences, wantSolar, wantSolarAbsences, wantRaw)
	}
}

func cleanupPointCacheRun(t *testing.T, pool *pgxpool.Pool, model string) {
	t.Helper()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_promoted_runs WHERE model = $1`, model); err != nil {
		t.Errorf("delete promoted point-cache run: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_archive_gaps WHERE model = $1`, model); err != nil {
		t.Errorf("delete point-cache run gaps: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_observed_runs WHERE model = $1`, model); err != nil {
		t.Errorf("delete observed point-cache run: %v", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_runs WHERE model = $1`, model); err != nil {
		t.Errorf("delete point-cache run: %v", err)
	}
}

// observeNewRun observes modelRun and requires it to advance the observed
// pointer; it returns the run.
func observeNewRun(ctx context.Context, t *testing.T, db generated.DBTX, step, model, grid string, modelRun time.Time) forecast.RunID {
	t.Helper()
	runID, advanced, err := observeRun(ctx, db, model, grid, modelRun)
	if err != nil || !advanced {
		t.Fatalf("%s: advanced=%v err=%v", step, advanced, err)
	}
	return runID
}

// assertObservationDoesNotAdvance observes modelRun and requires the
// observed pointer to stay where it is.
func assertObservationDoesNotAdvance(ctx context.Context, t *testing.T, db generated.DBTX, step, model, grid string, modelRun time.Time) {
	t.Helper()
	if _, advanced, err := observeRun(ctx, db, model, grid, modelRun); err != nil || advanced {
		t.Fatalf("%s: advanced=%v err=%v", step, advanced, err)
	}
}

func fillPointGeneration(ctx context.Context, t *testing.T, store *forecastpostgres.PointCacheStore, step string, generation forecast.PointGeneration) {
	t.Helper()
	if _, err := store.Fill(ctx, generation); err != nil {
		t.Fatalf("%s: %v", step, err)
	}
}

// assertPromotedRun requires model's promoted pointer on grid to name want.
func assertPromotedRun(ctx context.Context, t *testing.T, pool *pgxpool.Pool, model, grid string, want forecast.RunID) {
	t.Helper()
	var promotedID int64
	if err := pool.QueryRow(ctx, `SELECT current_run_id FROM forecast_promoted_runs WHERE model = $1 AND grid = $2`, model, grid).Scan(&promotedID); err != nil {
		t.Fatalf("read promoted pointer: %v", err)
	}
	if promotedID != int64(want) {
		t.Fatalf("promoted run changed from %d to %d", want, promotedID)
	}
}
