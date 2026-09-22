//go:build integration

package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/postgres"
)

func rawResponseStore(t *testing.T) (*postgres.RawResponseStore, *pgxpool.Pool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return postgres.NewRawResponseStore(pool), pool
}

func deleteForecastRawResponse(t *testing.T, pool *pgxpool.Pool, id ingestion.RawResponseID) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `DELETE FROM forecast_raw_responses WHERE id = $1`, int64(id)); err != nil {
		t.Fatalf("remove forecast raw response %d: %v", id, err)
	}
}

func mustStoreRawResponse(t *testing.T, store *postgres.RawResponseStore, pool *pgxpool.Pool, artifact ingestion.RawResponseArtifact) ingestion.RawResponseID {
	t.Helper()

	id, err := store.Store(context.Background(), artifact)
	if err != nil {
		t.Fatalf("store raw response: %v", err)
	}
	t.Cleanup(func() { deleteForecastRawResponse(t, pool, id) })
	return id
}

// rawResponseArtifact builds a valid WRF/1km artifact for modelRun/retrievedAt,
// so each test only has to state the timing/content its case is about.
func rawResponseArtifact(modelRun, retrievedAt time.Time, response string) ingestion.RawResponseArtifact {
	return ingestion.RawResponseArtifact{
		Model:       "WRF",
		Grid:        "1km",
		ModelRun:    modelRun,
		RetrievedAt: retrievedAt,
		Response:    []byte(response),
	}
}

func TestForecastRawResponseRoundTripsExactBytes(t *testing.T) {
	store, pool := rawResponseStore(t)

	want := rawResponseArtifact(
		time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 9, 21, 7, 30, 0, 0, time.UTC),
		`{"type":"FeatureCollection","features":[{"id":1}]}`,
	)

	id := mustStoreRawResponse(t, store, pool, want)

	got, err := store.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("get raw response: %v", err)
	}

	if got.Model != want.Model || got.Grid != want.Grid {
		t.Fatalf("expected model/grid %s/%s, got %s/%s", want.Model, want.Grid, got.Model, got.Grid)
	}
	if !got.ModelRun.Equal(want.ModelRun) {
		t.Fatalf("expected model run %v, got %v", want.ModelRun, got.ModelRun)
	}
	if !got.RetrievedAt.Equal(want.RetrievedAt) {
		t.Fatalf("expected retrieved at %v, got %v", want.RetrievedAt, got.RetrievedAt)
	}
	if string(got.Response) != string(want.Response) {
		t.Fatalf("expected response %s, got %s", want.Response, got.Response)
	}
}

func TestForecastRawResponseDeleteOlderThanRemovesOnlyExpired(t *testing.T) {
	store, pool := rawResponseStore(t)
	ctx := context.Background()

	base := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	cutoff := base.Add(-90 * 24 * time.Hour)

	older := mustStoreRawResponse(t, store, pool,
		rawResponseArtifact(base, base.Add(-100*24*time.Hour), "older"))
	alsoOlder := mustStoreRawResponse(t, store, pool,
		rawResponseArtifact(base, base.Add(-91*24*time.Hour), "also-older"))
	// atCutoff proves the comparison is strictly-before, not on-or-before: a
	// row retrieved at the exact cutoff instant must survive.
	atCutoff := mustStoreRawResponse(t, store, pool,
		rawResponseArtifact(base, cutoff, "at-cutoff"))
	newer := mustStoreRawResponse(t, store, pool,
		rawResponseArtifact(base, base.Add(-1*time.Hour), "newer"))

	removed, err := store.DeleteOlderThan(ctx, cutoff)
	if err != nil {
		t.Fatalf("delete older than cutoff: %v", err)
	}
	if removed != 2 {
		t.Fatalf("expected exactly 2 rows removed, got %d", removed)
	}

	for _, id := range []ingestion.RawResponseID{older, alsoOlder} {
		if _, err := store.Get(ctx, id); err == nil {
			t.Fatalf("expected artifact %d to be deleted", id)
		}
	}
	for _, id := range []ingestion.RawResponseID{atCutoff, newer} {
		if _, err := store.Get(ctx, id); err != nil {
			t.Fatalf("expected artifact %d to survive, got %v", id, err)
		}
	}
}

func TestForecastRawResponseDeleteOlderThanIsIdempotent(t *testing.T) {
	store, pool := rawResponseStore(t)
	ctx := context.Background()

	base := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	mustStoreRawResponse(t, store, pool,
		rawResponseArtifact(base, base.Add(-200*24*time.Hour), "expired"))

	cutoff := base.Add(-90 * 24 * time.Hour)
	first, err := store.DeleteOlderThan(ctx, cutoff)
	if err != nil {
		t.Fatalf("first delete: %v", err)
	}
	if first != 1 {
		t.Fatalf("expected the first call to remove 1 row, got %d", first)
	}

	second, err := store.DeleteOlderThan(ctx, cutoff)
	if err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if second != 0 {
		t.Fatalf("expected the repeated call to remove 0 rows, got %d", second)
	}
}
