package drafts_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
)

func TestGet_Success(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.MustParse("b0000000-0000-0000-0000-000000000002")
	ascent := 120.0
	now := time.Now().UTC()

	expectedDraft := drafts.Draft{
		RouteID:        routeID,
		RevisionID:     10,
		RevisionNumber: 1,
		Source:         "Turismo de Galicia",
		Track: []routecatalog.Coordinate{
			{Latitude: 42.88, Longitude: -8.54},
			{Latitude: 42.89, Longitude: -8.55},
		},
		DistanceMeters:         3500.0,
		CalculatedAscentMeters: &ascent,
		CreatedAt:              now,
	}

	store := &fakeStore{getDraft: expectedDraft}
	uc := drafts.NewUseCase(store)

	got, err := uc.Get(ctx, routeID, 1)
	if err != nil {
		t.Fatalf("unexpected get error: %v", err)
	}

	if got.RouteID != expectedDraft.RouteID || got.RevisionID != expectedDraft.RevisionID {
		t.Errorf("identity mismatch: got %+v, want %+v", got, expectedDraft)
	}
	if got.Source != expectedDraft.Source {
		t.Errorf("source mismatch: got %q, want %q", got.Source, expectedDraft.Source)
	}
	if len(got.Track) != 2 || got.Track[0] != expectedDraft.Track[0] {
		t.Errorf("track mismatch: got %+v, want %+v", got.Track, expectedDraft.Track)
	}
	if got.DistanceMeters != expectedDraft.DistanceMeters {
		t.Errorf("distance mismatch: got %f, want %f", got.DistanceMeters, expectedDraft.DistanceMeters)
	}
	if got.CalculatedAscentMeters == nil || *got.CalculatedAscentMeters != ascent {
		t.Errorf("ascent mismatch: got %v, want %f", got.CalculatedAscentMeters, ascent)
	}
}

func TestGet_RejectsOutOfRangeRevisionNumber(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.MustParse("c0000000-0000-0000-0000-000000000003")

	for _, invalidRev := range []int{0, -1, -42, math.MaxInt32 + 1, 1<<32 + 1} {
		store := &fakeStore{}
		uc := drafts.NewUseCase(store)

		_, err := uc.Get(ctx, routeID, invalidRev)
		if !errors.Is(err, drafts.ErrInvalidRevisionNumber) {
			t.Errorf("for rev %d expected ErrInvalidRevisionNumber, got %v", invalidRev, err)
		}
		if store.getCalls != 0 {
			t.Errorf("store was called %d times for invalid revision %d", store.getCalls, invalidRev)
		}
	}
}

func TestGet_ReturnsNotFound(t *testing.T) {
	ctx := context.Background()
	routeID := uuid.MustParse("c0000000-0000-0000-0000-000000000003")

	store := &fakeStore{getErr: drafts.ErrNotFound}
	uc := drafts.NewUseCase(store)

	_, err := uc.Get(ctx, routeID, 1)
	if !errors.Is(err, drafts.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}
