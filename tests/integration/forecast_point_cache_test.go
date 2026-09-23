//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"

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
		if column == "requested_latitude" || column == "requested_longitude" || column == "requester" {
			t.Errorf("private point data column %s.%s must not exist", table, column)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate point-cache columns: %v", err)
	}

}
