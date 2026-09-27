package readiness

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/routecatalog"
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
		return Report{}, snapshotFailure(err)
	}

	track, err := gpx.Parse(snap.RawGPX)
	if err != nil {
		return Report{}, failure{category: ErrCorruptData, cause: fmt.Errorf("parse track gpx: %w", err)}
	}
	if !originalTrackMatches(track, snap.Track) {
		return Report{}, ErrCorruptData
	}

	pointIndices := extractPointIndices(snap.Points)
	pointsAssessable := orderedIndicesWithinTrack(pointIndices, len(track.Points))
	if !pointsAssessable {
		pointIndices = nil
	}
	geoResult, err := uc.evaluator.Evaluate(ctx, track, pointIndices, input.ManualFinding)
	if err != nil {
		return Report{}, failure{category: ErrGeographyUnavailable, cause: err}
	}
	if !pointsAssessable && geoResult.Status == geography.Eligible {
		geoResult.Status, geoResult.Reason = "", ""
	}

	blockers := ValidateEditorial(snap, input.EvaluatedAt)
	blockers = append(blockers, geographicBlockers(geoResult)...)

	return buildReport(input, geoResult, blockers), nil
}

func snapshotFailure(err error) error {
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if errors.Is(err, ErrCorruptData) {
		return failure{category: ErrCorruptData, cause: err}
	}
	return failure{category: ErrSnapshotUnavailable, cause: err}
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
	if input.RouteID == uuid.Nil || input.RevisionNumber <= 0 || input.RevisionNumber > math.MaxInt32 || input.EvaluatedAt.IsZero() {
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

func originalTrackMatches(track gpx.Track, stored []routecatalog.Coordinate) bool {
	if len(track.Points) != len(stored) {
		return false
	}
	for i, point := range track.Points {
		if point.Longitude != stored[i].Longitude || point.Latitude != stored[i].Latitude {
			return false
		}
	}
	return true
}

func orderedIndicesWithinTrack(indices []int, trackLength int) bool {
	last := -1
	for _, index := range indices {
		if index < 0 || index >= trackLength || index <= last {
			return false
		}
		last = index
	}
	return true
}

func geographicBlockers(geoResult geography.Result) []Blocker {
	switch geoResult.Status {
	case geography.Ineligible:
		msg := "route track or selected points are outside the Galicia boundary"
		if geoResult.Reason == geography.ReasonManualFindingNo {
			msg = "manual review concluded that the route does not lie wholly in Galicia"
		}
		return []Blocker{{
			Field:   "geography",
			Code:    string(geoResult.Reason),
			Message: msg,
		}}
	case geography.NeedsReview:
		return []Blocker{{
			Field:   "geography",
			Code:    string(geoResult.Reason),
			Message: "route track enters the 40 m boundary review band; requires a recorded affirmative manual finding",
		}}
	default:
		return nil
	}
}
