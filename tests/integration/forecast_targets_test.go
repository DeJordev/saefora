//go:build integration

package integration_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	forecastpostgres "github.com/DeJordev/saefora/internal/forecast/postgres"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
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

func TestForecastTargetLifecycleMoveClosesPriorAndOpensNewRevision(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)

	first, _ := registerAtUniquePoint(ctx, t, registry, pool, "register original", sourceCapability, sourceReference)
	after, moved := registerAtUniquePoint(ctx, t, registry, pool, "move to new coordinate", sourceCapability, sourceReference)
	if after.Revision == first.Revision {
		t.Fatalf("expected the move to open a different revision, got the same one %d", after.Revision)
	}
	if after.Point != moved || !after.Active() {
		t.Fatalf("expected the moved reference to be active at the new point, got %+v", after)
	}
	assertMoveKeptClosedPrior(ctx, t, pool, sourceCapability, sourceReference, first)
}

// registerAtUniquePoint registers the reference at a fresh coordinate,
// removed when the test ends, and returns the reference and that point.
func registerAtUniquePoint(ctx context.Context, t *testing.T, registry *forecastpostgres.TargetRegistry, pool *pgxpool.Pool, step, sourceCapability, sourceReference string) (forecast.TargetReference, forecast.Point) {
	t.Helper()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	point := forecast.Point{Latitude: lat, Longitude: lon}
	reference, err := registry.Register(ctx, sourceCapability, sourceReference, point)
	if err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	return reference, point
}

// assertMoveKeptClosedPrior requires the moved reference to have exactly
// two history rows, the closed one keeping prior's revision and valid_from.
func assertMoveKeptClosedPrior(ctx context.Context, t *testing.T, pool *pgxpool.Pool, sourceCapability, sourceReference string, prior forecast.TargetReference) {
	t.Helper()
	var historyCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, sourceCapability, sourceReference).Scan(&historyCount); err != nil {
		t.Fatalf("count history rows: %v", err)
	}
	if historyCount != 2 {
		t.Fatalf("expected exactly two history rows for the moved reference, got %d", historyCount)
	}

	var priorRevisionID int64
	var priorValidFrom, priorValidUntil time.Time
	if err := pool.QueryRow(ctx, `
		SELECT target_revision_id, valid_from, valid_until
		FROM forecast_target_references
		WHERE source_capability = $1 AND source_reference = $2 AND valid_until IS NOT NULL`,
		sourceCapability, sourceReference,
	).Scan(&priorRevisionID, &priorValidFrom, &priorValidUntil); err != nil {
		t.Fatalf("read the closed prior association: %v", err)
	}
	if priorRevisionID != int64(prior.Revision) || !priorValidFrom.Equal(prior.ValidFrom) {
		t.Fatalf("expected the prior association to be closed at revision %d/valid_from %v unchanged, got revision %d/valid_from %v",
			prior.Revision, prior.ValidFrom, priorRevisionID, priorValidFrom)
	}
}

// failOnceDBTX wraps a real generated.DBTX and fails the first QueryRow call
// whose SQL text contains match, returning an error from Scan without the
// statement ever reaching the database. Every other call, including a later
// QueryRow with the same text, passes through unchanged. This simulates a
// statement that never reached the database (a dropped connection, a
// cancelled context) rather than one that committed but whose acknowledgment
// was lost — the failure class Register's move-restore path exists to
// recover from.
type failOnceDBTX struct {
	generated.DBTX
	match string

	mu     sync.Mutex
	failed bool
}

func (f *failOnceDBTX) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	f.mu.Lock()
	shouldFail := !f.failed && strings.Contains(sql, f.match)
	if shouldFail {
		f.failed = true
	}
	f.mu.Unlock()

	if shouldFail {
		return failingRow{err: errInjectedQueryRowFailure}
	}
	return f.DBTX.QueryRow(ctx, sql, args...)
}

type failingRow struct{ err error }

func (r failingRow) Scan(...any) error { return r.err }

var errInjectedQueryRowFailure = errors.New("injected: statement never reached the database")

func TestForecastTargetLifecycleMoveRestoresPriorAssociationWhenOpenFails(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatalf("configure database pool: %v", err)
	}
	t.Cleanup(pool.Close)

	originalLat, originalLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, originalLat, originalLon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	original := forecast.Point{Latitude: originalLat, Longitude: originalLon}

	registry := forecastpostgres.NewTargetRegistry(pool)
	first, err := registry.Register(ctx, sourceCapability, sourceReference, original)
	if err != nil {
		t.Fatalf("register original: %v", err)
	}

	newLat, newLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, newLat, newLon) })
	moved := forecast.Point{Latitude: newLat, Longitude: newLon}

	// The wrapped pool fails the move's own open (an INSERT ... RETURNING id
	// against forecast_target_references) exactly once; the registry's own
	// restore attempt is a second, identical-shaped call that this wrapper
	// lets through, so it exercises the real compensating reopen against
	// real PostgreSQL rather than a mock.
	failing := &failOnceDBTX{DBTX: pool, match: "INSERT INTO forecast_target_references"}
	movingRegistry := forecastpostgres.NewTargetRegistry(failing)
	if _, err := movingRegistry.Register(ctx, sourceCapability, sourceReference, moved); err == nil {
		t.Fatal("expected the injected open failure to surface as an error")
	} else if !strings.Contains(err.Error(), "restored") {
		t.Fatalf("expected the error to report that the prior association was restored, got %v", err)
	}

	active, err := registry.List(ctx, false)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	restored := findReference(t, active, sourceCapability, sourceReference)
	if restored.Revision != first.Revision || restored.Point != original {
		t.Fatalf("expected the reference to be restored active at the original revision/point, got %+v", restored)
	}

	var historyCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, sourceCapability, sourceReference).Scan(&historyCount); err != nil {
		t.Fatalf("count history rows: %v", err)
	}
	if historyCount != 2 {
		t.Fatalf("expected two history rows (original closed, restored reopened), got %d", historyCount)
	}
}

func TestForecastTargetSharingSurvivesOneReferenceMovingAway(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	sharedLat, sharedLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, sharedLat, sharedLon) })
	sharedPoint := forecast.Point{Latitude: sharedLat, Longitude: sharedLon}

	stayingCapability, stayingReference := "route-catalog", uniqueSourceReference(t)
	movingCapability, movingReference := "location-experience", uniqueSourceReference(t)

	staying, err := registry.Register(ctx, stayingCapability, stayingReference, sharedPoint)
	if err != nil {
		t.Fatalf("register staying reference: %v", err)
	}
	moving, err := registry.Register(ctx, movingCapability, movingReference, sharedPoint)
	if err != nil {
		t.Fatalf("register moving reference: %v", err)
	}
	if staying.Revision != moving.Revision {
		t.Fatalf("expected both references to share a revision, got %d and %d", staying.Revision, moving.Revision)
	}

	newLat, newLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, newLat, newLon) })
	newPoint := forecast.Point{Latitude: newLat, Longitude: newLon}
	moved, err := registry.Register(ctx, movingCapability, movingReference, newPoint)
	if err != nil {
		t.Fatalf("move one reference away: %v", err)
	}
	if moved.Revision == staying.Revision {
		t.Fatalf("expected the mover to leave the shared revision, got the same one %d", moved.Revision)
	}

	active, err := registry.List(ctx, false)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	stayingNow := findReference(t, active, stayingCapability, stayingReference)
	if !stayingNow.Active() || stayingNow.Revision != staying.Revision || stayingNow.Point != sharedPoint {
		t.Fatalf("expected the staying reference to remain active on the shared revision, got %+v", stayingNow)
	}
}

func TestForecastTargetListReturnsActiveState(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()

	activeCapability, activeReference := "route-catalog", uniqueSourceReference(t)
	active, activePoint := registerAtUniquePoint(ctx, t, registry, pool, "register active reference", activeCapability, activeReference)
	closedCapability, closedReference := "route-catalog", uniqueSourceReference(t)
	_, closedPoint := registerAtUniquePoint(ctx, t, registry, pool, "register reference to close", closedCapability, closedReference)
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
	assertListedUnchanged(t, activeOnly, activeCapability, activeReference, activePoint, active.Revision)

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

// assertListedUnchanged requires listing to hold the reference active, at
// point and revision.
func assertListedUnchanged(t *testing.T, listing []forecast.TargetReference, sourceCapability, sourceReference string, point forecast.Point, revision forecast.TargetRevisionID) {
	t.Helper()
	found := findReference(t, listing, sourceCapability, sourceReference)
	if !found.Active() || found.Point != point || found.Revision != revision {
		t.Fatalf("expected the active reference to round-trip unchanged, got %+v", found)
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

// runConcurrently calls op attempts times in parallel (each invocation
// getting its own index, for a caller that records a per-attempt result) and
// fails the test if any call errors. Used by lifecycle concurrency tests to
// prove a repeated lifecycle command is race-safe.
func runConcurrently(t *testing.T, attempts int, label string, op func(i int) error) {
	t.Helper()

	var wg sync.WaitGroup
	errs := make([]error, attempts)
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = op(i)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent %s %d failed: %v", label, i, err)
		}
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

func TestForecastTargetLifecycleDeactivateClosesActiveAssociation(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	point := forecast.Point{Latitude: lat, Longitude: lon}

	registered, err := registry.Register(ctx, sourceCapability, sourceReference, point)
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	deactivated, err := registry.Deactivate(ctx, sourceCapability, sourceReference)
	if err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if deactivated.Active() {
		t.Fatalf("expected the deactivated reference to be inactive, got %+v", deactivated)
	}
	if deactivated.Revision != registered.Revision || deactivated.ValidFrom != registered.ValidFrom || deactivated.Point != point {
		t.Fatalf("expected deactivate to leave the association's identity unchanged, got %+v", deactivated)
	}

	active, err := registry.List(ctx, false)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if containsReference(active, sourceCapability, sourceReference) {
		t.Fatalf("expected the deactivated reference to be excluded from List(false), got %+v", active)
	}
}

func TestForecastTargetLifecycleDeactivateIsIdempotent(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	point := forecast.Point{Latitude: lat, Longitude: lon}

	if _, err := registry.Register(ctx, sourceCapability, sourceReference, point); err != nil {
		t.Fatalf("register: %v", err)
	}
	first, err := registry.Deactivate(ctx, sourceCapability, sourceReference)
	if err != nil {
		t.Fatalf("deactivate first: %v", err)
	}
	second, err := registry.Deactivate(ctx, sourceCapability, sourceReference)
	if err != nil {
		t.Fatalf("deactivate repeat: %v", err)
	}
	if second.Active() || second.Revision != first.Revision || second.ValidFrom != first.ValidFrom || !second.ValidUntil.Equal(*first.ValidUntil) {
		t.Fatalf("expected the repeated deactivate to return the same closed state, got first=%+v second=%+v", first, second)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, sourceCapability, sourceReference).Scan(&count); err != nil {
		t.Fatalf("count reference rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly one reference row after repeating deactivate, got %d", count)
	}
}

func TestForecastTargetLifecycleDeactivateUnknownReferenceFails(t *testing.T) {
	registry, _ := forecastTargetRegistry(t)
	ctx := context.Background()

	_, err := registry.Deactivate(ctx, "route-catalog", uniqueSourceReference(t))
	if !errors.Is(err, forecast.ErrTargetReferenceNotFound) {
		t.Fatalf("expected ErrTargetReferenceNotFound, got %v", err)
	}
}

func TestForecastTargetLifecycleReactivateResumesLastCoordinate(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	point := forecast.Point{Latitude: lat, Longitude: lon}

	original, err := registry.Register(ctx, sourceCapability, sourceReference, point)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := registry.Deactivate(ctx, sourceCapability, sourceReference); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	reactivated, err := registry.Reactivate(ctx, sourceCapability, sourceReference)
	if err != nil {
		t.Fatalf("reactivate: %v", err)
	}
	if !reactivated.Active() {
		t.Fatalf("expected the reactivated reference to be active, got %+v", reactivated)
	}
	if reactivated.Revision != original.Revision || reactivated.Point != point {
		t.Fatalf("expected reactivate to resume the original revision/point, got %+v", reactivated)
	}
	if !reactivated.ValidFrom.After(original.ValidFrom) {
		t.Fatalf("expected reactivate to open a new row starting after the original, got %+v", reactivated)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, sourceCapability, sourceReference).Scan(&count); err != nil {
		t.Fatalf("count reference rows: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected two history rows (original closed, reactivated open), got %d", count)
	}
}

func TestForecastTargetLifecycleReactivateIsIdempotent(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	point := forecast.Point{Latitude: lat, Longitude: lon}

	first, err := registry.Register(ctx, sourceCapability, sourceReference, point)
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	second, err := registry.Reactivate(ctx, sourceCapability, sourceReference)
	if err != nil {
		t.Fatalf("reactivate an already-active reference: %v", err)
	}
	if second.Revision != first.Revision || second.ValidFrom != first.ValidFrom || !second.Active() {
		t.Fatalf("expected reactivating an active reference to be a no-op, got first=%+v second=%+v", first, second)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2`, sourceCapability, sourceReference).Scan(&count); err != nil {
		t.Fatalf("count reference rows: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly one reference row after a no-op reactivate, got %d", count)
	}
}

func TestForecastTargetLifecycleReactivateUnknownReferenceFails(t *testing.T) {
	registry, _ := forecastTargetRegistry(t)
	ctx := context.Background()

	_, err := registry.Reactivate(ctx, "route-catalog", uniqueSourceReference(t))
	if !errors.Is(err, forecast.ErrTargetReferenceNotFound) {
		t.Fatalf("expected ErrTargetReferenceNotFound, got %v", err)
	}
}

func TestForecastTargetConcurrencyRepeatedDeactivateDoesNotCorruptState(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	point := forecast.Point{Latitude: lat, Longitude: lon}

	if _, err := registry.Register(ctx, sourceCapability, sourceReference, point); err != nil {
		t.Fatalf("register: %v", err)
	}

	runConcurrently(t, 8, "deactivate", func(int) error {
		_, err := registry.Deactivate(ctx, sourceCapability, sourceReference)
		return err
	})

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2 AND valid_until IS NULL`, sourceCapability, sourceReference).Scan(&count); err != nil {
		t.Fatalf("count open rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected no open association after concurrent deactivate, got %d", count)
	}
}

func TestForecastTargetConcurrencyRepeatedReactivateOpensExactlyOneAssociation(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	lat, lon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, lat, lon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	point := forecast.Point{Latitude: lat, Longitude: lon}

	if _, err := registry.Register(ctx, sourceCapability, sourceReference, point); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := registry.Deactivate(ctx, sourceCapability, sourceReference); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	runConcurrently(t, 8, "reactivate", func(int) error {
		_, err := registry.Reactivate(ctx, sourceCapability, sourceReference)
		return err
	})

	var openCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2 AND valid_until IS NULL`, sourceCapability, sourceReference).Scan(&openCount); err != nil {
		t.Fatalf("count open rows: %v", err)
	}
	if openCount != 1 {
		t.Fatalf("expected exactly one open association after concurrent reactivate, got %d", openCount)
	}
}

func TestForecastTargetConcurrencyRepeatedMoveOpensExactlyOneAssociationAtNewRevision(t *testing.T) {
	registry, pool := forecastTargetRegistry(t)
	ctx := context.Background()
	originalLat, originalLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, originalLat, originalLon) })
	sourceCapability := "route-catalog"
	sourceReference := uniqueSourceReference(t)
	original := forecast.Point{Latitude: originalLat, Longitude: originalLon}

	if _, err := registry.Register(ctx, sourceCapability, sourceReference, original); err != nil {
		t.Fatalf("register: %v", err)
	}

	newLat, newLon := uniqueCoordinate(t)
	t.Cleanup(func() { deleteForecastTargetRevisionAtPoint(t, pool, newLat, newLon) })
	moved := forecast.Point{Latitude: newLat, Longitude: newLon}

	const attempts = 8
	results := make([]forecast.TargetReference, attempts)
	runConcurrently(t, attempts, "move", func(i int) error {
		var err error
		results[i], err = registry.Register(ctx, sourceCapability, sourceReference, moved)
		return err
	})
	for i, result := range results {
		if result.Point != moved || !result.Active() {
			t.Fatalf("concurrent move %d returned an unexpected result: %+v", i, result)
		}
	}

	var openCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM forecast_target_references WHERE source_capability = $1 AND source_reference = $2 AND valid_until IS NULL`, sourceCapability, sourceReference).Scan(&openCount); err != nil {
		t.Fatalf("count open rows: %v", err)
	}
	if openCount != 1 {
		t.Fatalf("expected exactly one open association after concurrent repeated move, got %d", openCount)
	}
}
