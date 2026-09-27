package review_test

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
)

const trackGPX = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test"><trk><trkseg>
<trkpt lat="42.880" lon="-8.545"><ele>100</ele></trkpt>
<trkpt lat="42.881" lon="-8.546"><ele>150</ele></trkpt>
<trkpt lat="42.882" lon="-8.547"><ele>200</ele></trkpt>
</trkseg></trk></gpx>`

const bandTrackIdentity = "band-track"

var decisionTime = time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func readySnapshot(routeID uuid.UUID) readiness.RevisionSnapshot {
	reviewed := decisionTime.Add(-24 * time.Hour)
	return readiness.RevisionSnapshot{
		RouteID: routeID, RevisionNumber: 1, Source: "Federación Galega", RawGPX: []byte(trackGPX),
		Track: []routecatalog.Coordinate{
			{Longitude: -8.545, Latitude: 42.880}, {Longitude: -8.546, Latitude: 42.881}, {Longitude: -8.547, Latitude: 42.882},
		},
		DistanceMeters: 300, CalculatedAscentMeters: ptr(100.0),
		NameGL: ptr("Ruta do Tambre"), ShortDescriptionGL: ptr("Beira do río."), Author: ptr("Comunidade"),
		RightsBasis: ptr("license"), RightsDescription: ptr("CC-BY 4.0"), PublicAttribution: ptr("Comunidade (CC-BY)"),
		PermissionEvidenceReference: ptr("secret-evidence-ref"),
		RightsReviewedAt:            &reviewed, RightsReviewStatus: ptr("permitted"),
		AccessReviewedAt: &reviewed, AccessReviewStatus: ptr("permitted"),
		IntendedDurationMinutes: ptr(120),
		Points:                  []readiness.StoredPoint{{Ordinal: 0, GPXIndex: 0}, {Ordinal: 1, GPXIndex: 1}, {Ordinal: 2, GPXIndex: 2}},
	}
}

// fakeStore models one serialized revision: a decision's writes become
// visible only when the decide callback succeeds.
type fakeStore struct {
	rev       review.Revision
	missing   bool
	tx        *fakeTx
	committed []review.NewDecision
}

func newFakeStore() *fakeStore {
	routeID := uuid.New()
	return &fakeStore{
		rev: review.Revision{ID: 41, RouteID: routeID, Number: 1, State: routecatalog.StateDraft},
		tx:  &fakeTx{snapshot: readySnapshot(routeID), nextID: 100},
	}
}

func (s *fakeStore) Decide(ctx context.Context, _ uuid.UUID, _ int, decide func(context.Context, review.Revision, review.Transaction) (review.Result, error)) (review.Result, error) {
	if s.missing {
		return review.Result{}, review.ErrNotFound
	}
	s.tx.pending = nil
	result, err := decide(ctx, s.rev, s.tx)
	if err != nil {
		return review.Result{}, err
	}
	for _, written := range s.tx.pending {
		decision := written.decision
		s.committed = append(s.committed, decision)
		s.rev.State = decision.Resulting
		s.rev.Decisions = append(s.rev.Decisions, review.StoredDecision{
			ID: written.id, Kind: decision.Kind, Actor: decision.Actor,
			DecidedAt: decision.DecidedAt.Truncate(time.Microsecond), Resulting: decision.Resulting,
			Reasons: decision.Reasons, ContentDigest: decision.ContentDigest, Finding: decision.Finding,
		})
	}
	return result, nil
}

type fakeTx struct {
	snapshot    readiness.RevisionSnapshot
	snapErr     error
	inBand      bool
	geoErr      error
	candidates  []duplicates.Candidate
	candErr     error
	recordErr   error
	pending     []recorded
	nextID      int64
	lastFinding *geography.ManualFinding
	deriveErr   error
	derivedFrom []int64
}

func (tx *fakeTx) GetRevisionSnapshot(context.Context, uuid.UUID, int) (readiness.RevisionSnapshot, error) {
	return tx.snapshot, tx.snapErr
}

// Evaluate mimics the geographic rule: a band track needs a complete,
// matching finding; its conclusion decides eligibility.
func (tx *fakeTx) Evaluate(_ context.Context, _ gpx.Track, _ []int, finding *geography.ManualFinding) (geography.Result, error) {
	tx.lastFinding = finding
	result := geography.Result{BoundaryEdition: "edition-1", TrackIdentity: bandTrackIdentity, Affected: "segment:1"}
	switch {
	case tx.geoErr != nil:
		return geography.Result{}, tx.geoErr
	case !tx.inBand:
		result.Status, result.Reason, result.Affected = geography.Eligible, geography.ReasonInsideGalicia, ""
	case finding == nil || finding.TrackIdentity != bandTrackIdentity || finding.BoundaryEdition != "edition-1":
		result.Status, result.Reason = geography.NeedsReview, geography.ReasonBoundaryUncertain
	case !finding.WholeRouteInGalicia:
		result.Status, result.Reason = geography.Ineligible, geography.ReasonManualFindingNo
	default:
		result.Status, result.Reason = geography.Eligible, geography.ReasonManualFinding
	}
	return result, nil
}

func (tx *fakeTx) FindCandidates(context.Context, uuid.UUID, int) ([]duplicates.Candidate, error) {
	return tx.candidates, tx.candErr
}

func (tx *fakeTx) RecordDecision(_ context.Context, decision review.NewDecision) (int64, error) {
	if tx.recordErr != nil {
		return 0, tx.recordErr
	}
	tx.nextID++
	tx.pending = append(tx.pending, recorded{id: tx.nextID, decision: decision})
	return tx.nextID, nil
}

type recorded struct {
	id       int64
	decision review.NewDecision
}

func affirmativeFinding() *geography.ManualFinding {
	return &geography.ManualFinding{
		BoundaryEdition: "edition-1", TrackIdentity: bandTrackIdentity, Affected: "segment:1",
		Reviewer: "Inspectora", ReviewedAt: decisionTime.Add(-time.Hour),
		Evidence: "private-cadastral-evidence", Rationale: "Deslinde oficial", WholeRouteInGalicia: true,
	}
}

func (tx *fakeTx) DeriveDraft(_ context.Context, sourceRevisionID int64) (int, error) {
	if tx.deriveErr != nil {
		return 0, tx.deriveErr
	}
	tx.derivedFrom = append(tx.derivedFrom, sourceRevisionID)
	return 2, nil
}
