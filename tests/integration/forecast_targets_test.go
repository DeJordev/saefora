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

func deleteForecastTargetReferenceHistory(t *testing.T, pool *pgxpool.Pool, sourceCapability, sourceReference string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := pool.Exec(ctx, `DELETE FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, sourceCapability, sourceReference); err != nil {
		t.Fatalf("remove forecast target references for %s/%s: %v", sourceCapability, sourceReference, err)
	}
}

func TestForecastTargetRegisterCreatesNewReference(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	t.Cleanup(func() { deleteForecastTargetReferenceHistory(t, pool, sourceCapability, sourceReference) })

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
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	t.Cleanup(func() { deleteForecastTargetReferenceHistory(t, pool, sourceCapability, sourceReference) })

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
	point := forecast.Point{Latitude: lat, Longitude: lon}

	firstCapability, firstReference := "route-catalog", uniqueSourceReference(t)
	secondCapability, secondReference := "location-experience", uniqueSourceReference(t)
	t.Cleanup(func() { deleteForecastTargetReferenceHistory(t, pool, firstCapability, firstReference) })
	t.Cleanup(func() { deleteForecastTargetReferenceHistory(t, pool, secondCapability, secondReference) })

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
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	t.Cleanup(func() { deleteForecastTargetReferenceHistory(t, pool, sourceCapability, sourceReference) })

	original := forecast.Point{Latitude: lat, Longitude: lon}
	first, err := registry.Register(ctx, sourceCapability, sourceReference, original)
	if err != nil {
		t.Fatalf("register original: %v", err)
	}

	otherLat, otherLon := uniqueCoordinate(t)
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

func TestForecastTargetRegisterRejectsInvalidInput(t *testing.T) {
	registry, _ := forecastTargetRegistry(t)
	ctx := context.Background()

	_, err := registry.Register(ctx, "route-catalog", "", forecast.Point{Latitude: 42.0, Longitude: -8.0})
	var validationErr forecast.TargetValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("expected a TargetValidationError, got %v", err)
	}
}
