//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// nextCoordinateOffset gives each test its own exact WGS84 coordinate, so
// concurrent runs of this file never collide on the (latitude, longitude)
// unique constraint under test. Cleanup removes every row a test creates, so
// reusing the same offsets across separate `go test` invocations is safe.
var nextCoordinateOffset int64

func uniqueCoordinate(t *testing.T) (float64, float64) {
	t.Helper()

	offset := atomic.AddInt64(&nextCoordinateOffset, 1)
	return 42.0 + float64(offset)*0.001, -8.0 + float64(offset)*0.001
}

func uniqueSourceReference(t *testing.T) string {
	t.Helper()

	offset := atomic.AddInt64(&nextCoordinateOffset, 1)
	return t.Name() + "-" + time.Now().UTC().Format("150405.000000000") + "-" + string(rune('a'+offset%26))
}

func forecastTargetQueries(t *testing.T) (*generated.Queries, *pgxpool.Pool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return generated.New(pool), pool
}

func deleteForecastTargetRevision(t *testing.T, pool *pgxpool.Pool, id int64) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `DELETE FROM forecast_target_references WHERE target_revision_id = $1`, id); err != nil {
		t.Fatalf("remove forecast target references for revision %d: %v", id, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_target_revisions WHERE id = $1`, id); err != nil {
		t.Fatalf("remove forecast target revision %d: %v", id, err)
	}
}

func pgErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func pgConstraintName(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

func TestForecastTargetRevisionsShareExactCoordinate(t *testing.T) {
	queries, pool := forecastTargetQueries(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)

	first, err := queries.UpsertForecastTargetRevision(ctx, generated.UpsertForecastTargetRevisionParams{Latitude: lat, Longitude: lon})
	if err != nil {
		t.Fatalf("insert first revision: %v", err)
	}
	t.Cleanup(func() { deleteForecastTargetRevision(t, pool, first) })

	second, err := queries.UpsertForecastTargetRevision(ctx, generated.UpsertForecastTargetRevisionParams{Latitude: lat, Longitude: lon})
	if err != nil {
		t.Fatalf("insert exact-coordinate repeat: %v", err)
	}
	if second != first {
		t.Fatalf("expected the exact same coordinate to share revision %d, got %d", first, second)
	}

	otherLat, otherLon := uniqueCoordinate(t)
	third, err := queries.UpsertForecastTargetRevision(ctx, generated.UpsertForecastTargetRevisionParams{Latitude: otherLat, Longitude: otherLon})
	if err != nil {
		t.Fatalf("insert different coordinate: %v", err)
	}
	t.Cleanup(func() { deleteForecastTargetRevision(t, pool, third) })
	if third == first {
		t.Fatalf("expected a different coordinate to get its own revision, got the same id %d", third)
	}
}

func TestForecastTargetRevisionsRejectOutOfRangeCoordinates(t *testing.T) {
	queries, _ := forecastTargetQueries(t)
	ctx := context.Background()

	tests := map[string]struct {
		latitude  float64
		longitude float64
	}{
		"latitude above 90":    {latitude: 90.0001, longitude: -8.0},
		"latitude below -90":   {latitude: -90.0001, longitude: -8.0},
		"longitude above 180":  {latitude: 42.0, longitude: 180.0001},
		"longitude below -180": {latitude: 42.0, longitude: -180.0001},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := queries.UpsertForecastTargetRevision(ctx, generated.UpsertForecastTargetRevisionParams{
				Latitude:  test.latitude,
				Longitude: test.longitude,
			})
			if err == nil {
				t.Fatalf("expected an out-of-range coordinate (%v, %v) to be rejected", test.latitude, test.longitude)
			}
			if code := pgErrorCode(err); code != "23514" {
				t.Fatalf("expected a check_violation (23514), got code %q from %v", code, err)
			}
		})
	}
}

func TestForecastTargetReferencesRejectDuplicateActiveAssociation(t *testing.T) {
	queries, pool := forecastTargetQueries(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)

	revisionID, err := queries.UpsertForecastTargetRevision(ctx, generated.UpsertForecastTargetRevisionParams{Latitude: lat, Longitude: lon})
	if err != nil {
		t.Fatalf("insert revision: %v", err)
	}
	t.Cleanup(func() { deleteForecastTargetRevision(t, pool, revisionID) })

	if _, err := queries.OpenForecastTargetReference(ctx, generated.OpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
		TargetRevisionID: revisionID,
	}); err != nil {
		t.Fatalf("open first active association: %v", err)
	}

	_, err = queries.OpenForecastTargetReference(ctx, generated.OpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
		TargetRevisionID: revisionID,
	})
	if err == nil {
		t.Fatal("expected a second open association for the same reference to be rejected")
	}
	if code := pgErrorCode(err); code != "23505" {
		t.Fatalf("expected a unique_violation (23505), got code %q from %v", code, err)
	}
	if constraint := pgConstraintName(err); constraint != "forecast_target_references_active_idx" {
		t.Fatalf("expected the violation on forecast_target_references_active_idx, got %q", constraint)
	}
}

func TestForecastTargetReferencesAllowSequentialHistory(t *testing.T) {
	queries, pool := forecastTargetQueries(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)

	revisionID, err := queries.UpsertForecastTargetRevision(ctx, generated.UpsertForecastTargetRevisionParams{Latitude: lat, Longitude: lon})
	if err != nil {
		t.Fatalf("insert revision: %v", err)
	}
	t.Cleanup(func() { deleteForecastTargetRevision(t, pool, revisionID) })

	first, err := queries.OpenForecastTargetReference(ctx, generated.OpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
		TargetRevisionID: revisionID,
	})
	if err != nil {
		t.Fatalf("open first association: %v", err)
	}

	if err := queries.CloseForecastTargetReference(ctx, generated.CloseForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
	}); err != nil {
		t.Fatalf("close first association: %v", err)
	}

	if _, err := queries.GetOpenForecastTargetReference(ctx, generated.GetOpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
	}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected no open association after closing, got %v", err)
	}

	second, err := queries.OpenForecastTargetReference(ctx, generated.OpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
		TargetRevisionID: revisionID,
	})
	if err != nil {
		t.Fatalf("reopen association at the same revision: %v", err)
	}
	if second == first {
		t.Fatalf("expected a new row for the reopened association, got the same id %d", first)
	}

	current, err := queries.GetOpenForecastTargetReference(ctx, generated.GetOpenForecastTargetReferenceParams{
		SourceCapability: sourceCapability,
		SourceReference:  sourceReference,
	})
	if err != nil {
		t.Fatalf("read reopened association: %v", err)
	}
	if current.ID != second || current.TargetRevisionID != revisionID {
		t.Fatalf("expected the open association to be id %d at revision %d, got id %d at revision %d", second, revisionID, current.ID, current.TargetRevisionID)
	}
}
