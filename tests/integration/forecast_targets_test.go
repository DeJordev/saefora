//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
)

func forecastTargetRegistry(t *testing.T) (*forecastpostgres.TargetRegistry, *pgxpool.Pool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	return forecastpostgres.NewTargetRegistry(pool), pool
}

// deleteForecastTargetRevisionAtPoint removes any reference and revision rows
// at latitude/longitude, so a test that registers a unique coordinate never
// leaves it behind in the shared dev database — including a coordinate a
// rejected coordinate-change attempt still upserted a revision for. Matches
// zero rows harmlessly when Register never reached that coordinate (e.g. a
// validation failure before any I/O).
func deleteForecastTargetRevisionAtPoint(t *testing.T, pool *pgxpool.Pool, latitude, longitude float64) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `
		DELETE FROM forecast_target_references
		WHERE target_revision_id = (
			SELECT id FROM forecast_target_revisions WHERE latitude = $1 AND longitude = $2
		)`, latitude, longitude); err != nil {
		t.Fatalf("remove forecast target references at (%v, %v): %v", latitude, longitude, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM forecast_target_revisions WHERE latitude = $1 AND longitude = $2`, latitude, longitude); err != nil {
		t.Fatalf("remove forecast target revision at (%v, %v): %v", latitude, longitude, err)
	}
}

func TestForecastTargetRegisterCreatesNewReference(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)

	point := forecast.Point{Latitude: lat, Longitude: lon}
	ref, err := registry.Register(ctx, sourceCapability, sourceReference, point)
	if err != nil {
		t.Fatalf("register new reference: %v", err)
	}
	if ref.SourceCapability != sourceCapability || ref.SourceReference != sourceReference {
		t.Fatalf("expected provenance %s/%s, got %s/%s", sourceCapability, sourceReference, ref.SourceCapability, ref.SourceReference)
	}
	if ref.Point != point {
		t.Fatalf("expected point %+v, got %+v", point, ref.Point)
	}
	if !ref.Active() {
		t.Fatal("expected a freshly registered reference to be active")
	}
}

func TestForecastTargetRegisterIsIdempotentAtSameCoordinate(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)

	point := forecast.Point{Latitude: lat, Longitude: lon}
	first, err := registry.Register(ctx, sourceCapability, sourceReference, point)
	if err != nil {
		t.Fatalf("register first: %v", err)
	}

	second, err := registry.Register(ctx, sourceCapability, sourceReference, point)
	if err != nil {
		t.Fatalf("register repeat: %v", err)
	}
	if second.Revision != first.Revision || second.ValidFrom != first.ValidFrom {
		t.Fatalf("expected the repeated registration to return the same association, got first=%+v second=%+v", first, second)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, sourceCapability, sourceReference).Scan(&count); err != nil {
		t.Fatalf("count reference rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly one reference row after repeating registration, got %d", count)
	}
}

func TestForecastTargetRegisterSharesRevisionAcrossReferences(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	point := forecast.Point{Latitude: lat, Longitude: lon}

	firstCapability, firstReference := "route-catalog", uniqueSourceReference(t)
	secondCapability, secondReference := "location-experience", uniqueSourceReference(t)

	first, err := registry.Register(ctx, firstCapability, firstReference, point)
	if err != nil {
		t.Fatalf("register first reference: %v", err)
	}
	second, err := registry.Register(ctx, secondCapability, secondReference, point)
	if err != nil {
		t.Fatalf("register second reference: %v", err)
	}

	if first.Revision != second.Revision {
		t.Fatalf("expected both references at the exact same point to share a revision, got %d and %d", first.Revision, second.Revision)
	}
}

func TestForecastTargetRegisterRejectsCoordinateChange(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)

	original := forecast.Point{Latitude: lat, Longitude: lon}
	first, err := registry.Register(ctx, sourceCapability, sourceReference, original)
	if err != nil {
		t.Fatalf("register original: %v", err)
	}

	otherLat, otherLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, otherLat, otherLon) })
	moved := forecast.Point{Latitude: otherLat, Longitude: otherLon}
	_, err = registry.Register(ctx, sourceCapability, sourceReference, moved)
	if !errors.Is(err, forecast.ErrTargetRevisionChangeNotSupported) {
		t.Fatalf("expected ErrTargetRevisionChangeNotSupported, got %v", err)
	}

	after, err := registry.Register(ctx, sourceCapability, sourceReference, original)
	if err != nil {
		t.Fatalf("re-register at the original coordinate: %v", err)
	}
	if after.Revision != first.Revision || after.ValidFrom != first.ValidFrom {
		t.Fatalf("expected the rejected coordinate change to leave the original association untouched, got %+v", after)
	}
}

func TestForecastTargetListReturnsActiveState(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()

	activeLat, activeLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, activeLat, activeLon) })
	activeCapability, activeReference := "route-catalog", uniqueSourceReference(t)
	activePoint := forecast.Point{Latitude: activeLat, Longitude: activeLon}
	active, err := registry.Register(ctx, activeCapability, activeReference, activePoint)
	if err != nil {
		t.Fatalf("register active reference: %v", err)
	}

	closedLat, closedLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, closedLat, closedLon) })
	closedCapability, closedReference := "route-catalog", uniqueSourceReference(t)
	closedPoint := forecast.Point{Latitude: closedLat, Longitude: closedLon}
	if _, err := registry.Register(ctx, closedCapability, closedReference, closedPoint); err != nil {
		t.Fatalf("register reference to close: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE forecast_target_references SET valid_until = now() WHERE source_capability = $1 AND source_reference = $2`, closedCapability, closedReference); err != nil {
		t.Fatalf("close reference: %v", err)
	}

	activeOnly, err := registry.List(ctx, false)
	if err != nil {
		t.Fatalf("list active only: %v", err)
	}
	if containsReference(activeOnly, closedCapability, closedReference) {
		t.Fatalf("expected List(false) to exclude the closed reference, got %+v", activeOnly)
	}
	found := findReference(t, activeOnly, activeCapability, activeReference)
	if !found.Active() || found.Point != activePoint || found.Revision != active.Revision {
		t.Fatalf("expected the active reference to round-trip unchanged, got %+v", found)
	}

	all, err := registry.List(ctx, true)
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	closed := findReference(t, all, closedCapability, closedReference)
	if closed.Active() || closed.Point != closedPoint {
		t.Fatalf("expected the closed reference to be listed as inactive with its own point, got %+v", closed)
	}
	if !containsReference(all, activeCapability, activeReference) {
		t.Fatalf("expected List(true) to also include the active reference, got %+v", all)
	}
}

func lookupReference(refs []forecast.TargetReference, sourceCapability, sourceReference string) (forecast.TargetReference, bool) {
	for _, ref := range refs {
		if ref.SourceCapability == sourceCapability && ref.SourceReference == sourceReference {
			return ref, true
		}
	}
	return forecast.TargetReference{}, false
}

func containsReference(refs []forecast.TargetReference, sourceCapability, sourceReference string) bool {
	_, found := lookupReference(refs, sourceCapability, sourceReference)
	return found
}

func findReference(t *testing.T, refs []forecast.TargetReference, sourceCapability, sourceReference string) forecast.TargetReference {
	t.Helper()

	ref, found := lookupReference(refs, sourceCapability, sourceReference)
	if !found {
		t.Fatalf("expected to find reference %s/%s in %+v", sourceCapability, sourceReference, refs)
	}
	return ref
}

func TestForecastTargetRegisterRejectsInvalidInput(t *testing.T) {
	registry, _ := forecastTargetRegistry(t)
	ctx := context.Background()

	_, err := registry.Register(ctx, "route-catalog", "", forecast.Point{Latitude: 42.0, Longitude: -8.0})
	var validationErr forecast.TargetValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("expected a TargetValidationError, got %v", err)
	}
}
