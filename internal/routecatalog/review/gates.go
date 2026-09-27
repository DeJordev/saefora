package review

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

// assessment is the complete current check of one revision.
type assessment struct {
	report   readiness.Report
	digest   string
	blockers []readiness.Blocker
}

// assess reruns RC-07 readiness and the RC-08 duplicate relationship inside
// the decision transaction and digests the exact content that was checked.
func assess(ctx context.Context, rev Revision, tx Transaction, at time.Time, finding *geography.ManualFinding) (assessment, error) {
	reader := &capturingReader{Transaction: tx}
	report, err := readiness.NewUseCase(reader, tx).ValidateReadiness(ctx, readiness.Input{
		RouteID: rev.RouteID, RevisionNumber: rev.Number, EvaluatedAt: at, ManualFinding: finding,
	})
	if err != nil {
		return assessment{}, readinessFailure(err)
	}
	digest, err := contentDigest(reader.snapshot)
	if err != nil {
		return assessment{}, err
	}
	duplicateBlocks, err := duplicateBlockers(ctx, rev, tx)
	if err != nil {
		return assessment{}, err
	}
	return assessment{report: report, digest: digest, blockers: append(report.Blockers, duplicateBlocks...)}, nil
}

// capturingReader keeps the snapshot that readiness assessed so its digest
// describes exactly the checked content without a second read.
type capturingReader struct {
	Transaction
	snapshot readiness.RevisionSnapshot
}

func (r *capturingReader) GetRevisionSnapshot(ctx context.Context, routeID uuid.UUID, revisionNumber int) (readiness.RevisionSnapshot, error) {
	snap, err := r.Transaction.GetRevisionSnapshot(ctx, routeID, revisionNumber)
	r.snapshot = snap
	return snap, err
}

func readinessFailure(err error) error {
	switch {
	case errors.Is(err, readiness.ErrNotFound):
		return Failure(ErrNotFound, err)
	case errors.Is(err, readiness.ErrCorruptData):
		return Failure(ErrCorruptData, err)
	default:
		return Failure(ErrStorageFailure, err)
	}
}

func geographicOutcome(report readiness.Report) *geography.Result {
	return &geography.Result{
		Status:          report.GeographicStatus,
		Reason:          report.GeographicReason,
		BoundaryEdition: report.BoundaryEdition,
		TrackIdentity:   report.TrackIdentity,
		Affected:        report.Affected,
	}
}

// unneededFindingBlockers refuses a supplied finding for a track that lies
// clearly inside Galicia, so a validation never stores inapplicable evidence.
func unneededFindingBlockers(report readiness.Report, finding *geography.ManualFinding) []readiness.Blocker {
	if finding == nil || report.GeographicReason != geography.ReasonInsideGalicia {
		return nil
	}
	return []readiness.Blocker{{
		Field:   "geography",
		Code:    "manual_finding_not_applicable",
		Message: "route lies clearly inside Galicia; omit the manual boundary finding",
	}}
}

// duplicateBlockers requires a recorded resolution whose candidate sets still
// equal the current complete search whenever any candidate exists.
func duplicateBlockers(ctx context.Context, rev Revision, tx Transaction) ([]readiness.Blocker, error) {
	candidates, err := tx.FindCandidates(ctx, rev.RouteID, rev.Number)
	switch {
	case errors.Is(err, duplicates.ErrSearchIncomplete):
		return []readiness.Blocker{duplicateBlocker("search_incomplete",
			"duplicate search found too many nearby revisions to complete; review manually")}, nil
	case errors.Is(err, duplicates.ErrNotFound):
		return nil, Failure(ErrNotFound, err)
	case errors.Is(err, duplicates.ErrCorruptData):
		return nil, Failure(ErrCorruptData, err)
	case err != nil:
		return nil, Failure(ErrStorageFailure, err)
	case len(candidates) == 0:
		return nil, nil
	case rev.DuplicateResolution == nil:
		return []readiness.Blocker{duplicateBlocker("unresolved",
			"matching routes exist; record a duplicate resolution")}, nil
	}
	if !resolutionCovers(*rev.DuplicateResolution, rev.RouteID, candidates) {
		return []readiness.Blocker{duplicateBlocker("stale_resolution",
			"matching routes changed since the recorded duplicate resolution; resolve again")}, nil
	}
	return nil, nil
}

func duplicateBlocker(code, message string) readiness.Blocker {
	return readiness.Blocker{Field: "duplicates", Code: code, Message: message}
}
