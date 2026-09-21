package postgres_test

import (
	"context"
	"testing"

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
