//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres"
)

const (
	gpxUsecaseValidWithEle = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Sendeiro das Greas</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"><ele>260.0</ele></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"><ele>275.0</ele></trkpt>
      <trkpt lat="42.8815" lon="-8.5465"><ele>270.0</ele></trkpt>
    </trkseg>
  </trk>
</gpx>`

	gpxUsecaseLoopNoEle = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <trk>
    <name>Ruta Circular</name>
    <trkseg>
      <trkpt lat="42.8805" lon="-8.5456"></trkpt>
      <trkpt lat="42.8810" lon="-8.5460"></trkpt>
      <trkpt lat="42.8815" lon="-8.5465"></trkpt>
      <trkpt lat="42.8805" lon="-8.5456"></trkpt>
    </trkseg>
  </trk>
</gpx>`
)

func TestRouteCatalogDraftUseCase_ImportAndReadRoundTrip(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	rawGPX := []byte(gpxUsecaseValidWithEle)
	res, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: rawGPX,
		Source: "Federación Galega de Montañismo",
	})
	if err != nil {
		t.Fatalf("import draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, res.RouteID) })

	if res.RouteID == uuid.Nil {
		t.Fatalf("empty route id in import result")
	}

	for i := range 2 {
		draft, err := uc.Get(ctx, res.RouteID, 1)
		if err != nil {
			t.Fatalf("get draft run %d: %v", i, err)
		}
		assertDraftMatches(t, draft, res.RouteID, res.RevisionID)
	}

	assertStoredRawGPXMatches(t, ctx, store, res.RevisionID, rawGPX)
	assertRouteHasNoPublicRevision(t, ctx, pool, res.RouteID)
}

func assertDraftMatches(t *testing.T, draft drafts.Draft, routeID uuid.UUID, revID int64) {
	t.Helper()
	if draft.RouteID != routeID {
		t.Errorf("got route id %v, want %v", draft.RouteID, routeID)
	}
	if draft.RevisionID != revID || draft.RevisionNumber != 1 {
		t.Errorf("got revision %d #%d, want %d #1", draft.RevisionID, draft.RevisionNumber, revID)
	}
	if draft.Source != "Federación Galega de Montañismo" {
		t.Errorf("got source %q", draft.Source)
	}
	if len(draft.Track) != 3 {
		t.Fatalf("got %d track points, want 3", len(draft.Track))
	}
	if draft.Track[0].Latitude != 42.8805 {
		t.Errorf("first track point mismatch: %+v", draft.Track[0])
	}
	if draft.DistanceMeters <= 0 {
		t.Errorf("got distance %f, want > 0", draft.DistanceMeters)
	}
	if draft.CalculatedAscentMeters == nil || *draft.CalculatedAscentMeters != 15.0 {
		t.Errorf("ascent mismatch: got %v, want 15.0", draft.CalculatedAscentMeters)
	}
}

func assertStoredRawGPXMatches(t *testing.T, ctx context.Context, store *postgres.Store, revID int64, rawGPX []byte) {
	t.Helper()
	storedRaw, err := store.GetRawGPX(ctx, revID)
	if err != nil {
		t.Fatalf("get raw gpx: %v", err)
	}
	if !bytes.Equal(storedRaw, rawGPX) {
		t.Errorf("stored raw GPX bytes do not match input exactly")
	}
}

func assertRouteHasNoPublicRevision(t *testing.T, ctx context.Context, pool *pgxpool.Pool, routeID uuid.UUID) {
	t.Helper()
	var publicRev *int64
	err := pool.QueryRow(ctx, `SELECT current_public_revision_id FROM routes WHERE id = $1`, routeID).Scan(&publicRev)
	if err != nil {
		t.Fatalf("query public revision: %v", err)
	}
	if publicRev != nil {
		t.Errorf("expected null current_public_revision_id, got %v", *publicRev)
	}
}

func TestRouteCatalogDraftUseCase_LoopAndAbsentAscent(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	res, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxUsecaseLoopNoEle),
		Source: "Concello de Santiago",
	})
	if err != nil {
		t.Fatalf("import loop draft: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, res.RouteID) })

	draft, err := uc.Get(ctx, res.RouteID, 1)
	if err != nil {
		t.Fatalf("get loop draft: %v", err)
	}

	if len(draft.Track) != 4 {
		t.Fatalf("got %d track points, want 4", len(draft.Track))
	}
	if draft.Track[0] != draft.Track[3] {
		t.Errorf("closing point not preserved: start=%+v, end=%+v", draft.Track[0], draft.Track[3])
	}
	if draft.CalculatedAscentMeters != nil {
		t.Errorf("expected nil calculated ascent for track without elevation, got %v", *draft.CalculatedAscentMeters)
	}
}

func TestRouteCatalogDraftUseCase_ValidationFailuresNoRowsCreated(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	var countBefore int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM routes`).Scan(&countBefore); err != nil {
		t.Fatalf("count routes before: %v", err)
	}

	// Blank source
	_, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxUsecaseValidWithEle),
		Source: "   ",
	})
	if !errors.Is(err, drafts.ErrBlankSource) {
		t.Errorf("expected ErrBlankSource, got %v", err)
	}

	// Malformed XML
	_, err = uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte("<not-gpx>invalid</not-gpx>"),
		Source: "Test Source",
	})
	var valErr *gpx.ValidationError
	if !errors.As(err, &valErr) {
		t.Errorf("expected ValidationError for malformed xml, got %v", err)
	}

	// Oversized GPX
	_, err = uc.Import(ctx, drafts.ImportInput{
		RawGPX: make([]byte, gpx.MaxInputBytes+1),
		Source: "Test Source",
	})
	if !errors.As(err, &valErr) || valErr.Reason != gpx.InputTooLarge {
		t.Errorf("expected InputTooLarge validation error, got %v", err)
	}

	var countAfter int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM routes`).Scan(&countAfter); err != nil {
		t.Fatalf("count routes after: %v", err)
	}
	if countAfter != countBefore {
		t.Errorf("routes were created on validation failure: before=%d, after=%d", countBefore, countAfter)
	}
}

func TestRouteCatalogDraftUseCase_TransactionAtomicityOnFailure(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	ctx := context.Background()

	var routesBefore int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM routes`).Scan(&routesBefore); err != nil {
		t.Fatalf("count routes before: %v", err)
	}

	// Inject a failure by providing non-finite distance to the store (which violates the CHECK constraint on route_revisions)
	invalidParams := drafts.CreateParams{
		RouteID:        uuid.New(),
		Source:         "Valid Source",
		RawGPX:         []byte(gpxUsecaseValidWithEle),
		Coordinates:    nil,    // Empty track would fail WKB or CHECK constraint
		DistanceMeters: -100.0, // Violates distance_m > 0 CHECK constraint
	}

	_, err := store.CreateDraft(ctx, invalidParams)
	if err == nil {
		t.Fatalf("expected error from store with negative distance, got nil")
	}

	// PostgreSQL renders a failing bytea row as truncated hex in PgError.Detail;
	// the returned message must carry neither the text nor that hex prefix.
	rawGPX := []byte(gpxUsecaseValidWithEle)
	for _, private := range []string{"Sendeiro das Greas", hex.EncodeToString(rawGPX[:16])} {
		if strings.Contains(err.Error(), private) {
			t.Errorf("error leaked gpx content %q: %v", private, err)
		}
	}

	var routesAfter int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM routes`).Scan(&routesAfter); err != nil {
		t.Fatalf("count routes after: %v", err)
	}
	if routesAfter != routesBefore {
		t.Errorf("uncommitted route was not rolled back: before=%d, after=%d", routesBefore, routesAfter)
	}
}

func TestRouteCatalogDraftUseCase_ReadIsolationAndNotFound(t *testing.T) {
	pool := routeCatalogPool(t)
	store := postgres.NewStore(pool)
	uc := drafts.NewUseCase(store)
	ctx := context.Background()

	resA, err := uc.Import(ctx, drafts.ImportInput{
		RawGPX: []byte(gpxUsecaseValidWithEle),
		Source: "Ruta A",
	})
	if err != nil {
		t.Fatalf("import route A: %v", err)
	}
	t.Cleanup(func() { deleteRouteAndRevisions(t, pool, resA.RouteID) })

	// Non-existent route UUID
	randomID := uuid.New()
	_, err = uc.Get(ctx, randomID, 1)
	if !errors.Is(err, drafts.ErrNotFound) {
		t.Errorf("expected ErrNotFound for random UUID, got %v", err)
	}

	// Non-existent revision number on existing route
	_, err = uc.Get(ctx, resA.RouteID, 2)
	if !errors.Is(err, drafts.ErrNotFound) {
		t.Errorf("expected ErrNotFound for non-existent revision 2, got %v", err)
	}

	// Invalid revision numbers, including values that would narrow to revision 1
	for _, invalidRev := range []int{0, -1, math.MaxInt32 + 1, 1<<32 + 1} {
		_, err = uc.Get(ctx, resA.RouteID, invalidRev)
		if !errors.Is(err, drafts.ErrInvalidRevisionNumber) {
			t.Errorf("for revision %d expected ErrInvalidRevisionNumber, got %v", invalidRev, err)
		}
	}
}
