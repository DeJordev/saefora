package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

type archiveDB struct {
	execCalls int
}

func (db *archiveDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	db.execCalls++
	return pgconn.CommandTag{}, nil
}

func (*archiveDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	panic("unexpected archive query")
}

func (*archiveDB) QueryRow(context.Context, string, ...interface{}) pgx.Row {
	panic("unexpected archive query row")
}

func TestValueStoreRejectsInvalidRevisionBeforeDatabaseIO(t *testing.T) {
	db := &archiveDB{}
	store := forecastpostgres.NewValueStore(db)

	if _, err := store.StoreValue(context.Background(), 0, forecast.NumericValue{}); err == nil {
		t.Fatal("expected invalid target revision error")
	}
	if _, err := store.StoreSkyCondition(context.Background(), -1, forecast.SkyCondition{}); err == nil {
		t.Fatal("expected invalid target revision error")
	}
	if db.execCalls != 0 {
		t.Fatalf("expected no database writes, got %d", db.execCalls)
	}
}

func validArchiveAbsence() forecast.NumericAbsence {
	return forecast.NumericAbsence{
		Cause:          forecast.CauseSourceAbsent,
		SourceField:    "temperature",
		RequestedPoint: forecast.Point{Latitude: 43.2, Longitude: -8.5},
	}
}

// TestValueStoreRejectsInvalidAbsenceBeforeDatabaseIO proves StoreAbsence's
// own early-return checks (invalid revision, blank model, blank grid, an
// invalid absence) reject before any database I/O, mirroring
// TestValueStoreRejectsInvalidRevisionBeforeDatabaseIO's coverage of
// StoreValue/StoreSkyCondition.
func TestValueStoreRejectsInvalidAbsenceBeforeDatabaseIO(t *testing.T) {
	db := &archiveDB{}
	store := forecastpostgres.NewValueStore(db)
	ctx := context.Background()

	if err := store.StoreAbsence(ctx, 0, "WRF", "1km", time.Time{}, validArchiveAbsence()); err == nil {
		t.Fatal("expected invalid target revision error")
	}
	if err := store.StoreAbsence(ctx, 7, "", "1km", time.Time{}, validArchiveAbsence()); err == nil {
		t.Fatal("expected blank model error")
	}
	if err := store.StoreAbsence(ctx, 7, "WRF", "", time.Time{}, validArchiveAbsence()); err == nil {
		t.Fatal("expected blank grid error")
	}
	invalidAbsence := validArchiveAbsence()
	invalidAbsence.Cause = "not_a_real_cause"
	if err := store.StoreAbsence(ctx, 7, "WRF", "1km", time.Time{}, invalidAbsence); err == nil {
		t.Fatal("expected invalid absence error")
	}
	if db.execCalls != 0 {
		t.Fatalf("expected no database writes, got %d", db.execCalls)
	}
}
