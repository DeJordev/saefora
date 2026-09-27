package readiness

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

// UseCase coordinates reading a revision snapshot and assessing its readiness.
type UseCase struct {
	reader    SnapshotReader
	evaluator GeographicEvaluator
}

// NewUseCase constructs a readiness UseCase with the required read and geographic boundaries.
func NewUseCase(reader SnapshotReader, evaluator GeographicEvaluator) *UseCase {
	return &UseCase{
		reader:    reader,
		evaluator: evaluator,
	}
}

// ValidateReadiness assesses all editorial, timing and geographic criteria for one revision.
// It returns an actionable Report without mutating any state or leaking private evidence.
func (uc *UseCase) ValidateReadiness(ctx context.Context, input Input) (Report, error) {
	if err := validateInput(input); err != nil {
		return Report{}, err
	}

	snap, err := uc.reader.GetRevisionSnapshot(ctx, input.RouteID, input.RevisionNumber)
	if err != nil {
		return Report{}, err
	}

	track, err := gpx.Parse(snap.RawGPX)
	if err != nil {
		return Report{}, fmt.Errorf("%w: parse track gpx: %v", ErrCorruptData, err)
	}

	pointIndices := extractPointIndices(snap.Points)
	geoResult, err := uc.evaluator.Evaluate(ctx, track, pointIndices, input.ManualFinding)
	if err != nil {
		return Report{}, fmt.Errorf("evaluate geographic boundary: %w", err)
	}

	blockers := ValidateEditorial(snap, input.EvaluatedAt)
	if geoBlocker := geographicBlocker(geoResult); geoBlocker != nil {
		blockers = append(blockers, *geoBlocker)
	}

	return buildReport(input, geoResult, blockers), nil
}

func buildReport(input Input, geoResult geography.Result, blockers []Blocker) Report {
	if blockers == nil {
		blockers = []Blocker{}
	}
	return Report{
		RouteID:          input.RouteID,
		RevisionNumber:   input.RevisionNumber,
		Ready:            len(blockers) == 0,
		EvaluatedAt:      input.EvaluatedAt,
		BoundaryEdition:  geoResult.BoundaryEdition,
		TrackIdentity:    geoResult.TrackIdentity,
		GeographicStatus: geoResult.Status,
		GeographicReason: geoResult.Reason,
		Affected:         geoResult.Affected,
		Blockers:         blockers,
	}
}

func validateInput(input Input) error {
	if input.RouteID == uuid.Nil || input.RevisionNumber <= 0 || input.EvaluatedAt.IsZero() {
		return ErrInvalidInput
	}
	return nil
}

func extractPointIndices(points []StoredPoint) []int {
	indices := make([]int, len(points))
	for i, pt := range points {
		indices[i] = pt.GPXIndex
	}
	return indices
}

func geographicBlocker(geoResult geography.Result) *Blocker {
	switch geoResult.Status {
	case geography.Ineligible:
		msg := "route track or selected points are outside the Galicia boundary"
		if geoResult.Reason == geography.ReasonManualFindingNo {
			msg = "manual review concluded that the route does not lie wholly in Galicia"
		}
		return &Blocker{
			Field:   "geography",
			Code:    string(geoResult.Reason),
			Message: msg,
		}
	case geography.NeedsReview:
		return &Blocker{
			Field:   "geography",
			Code:    string(geoResult.Reason),
			Message: "route track enters the 40 m boundary review band; requires a recorded affirmative manual finding",
		}
	default:
		return nil
	}
}
