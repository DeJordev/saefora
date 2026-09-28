package staging

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/google/uuid"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
)

const (
	minPoints = 3
	maxPoints = 5
)

// SourceReference returns the immutable forecast source reference of one
// evaluation point of one route revision. Route ids and revision numbers are
// never reused, so a key never names another revision or point.
func SourceReference(routeID uuid.UUID, revisionNumber, ordinal int) string {
	return fmt.Sprintf("route/%s/revision/%d/point/%d", routeID, revisionNumber, ordinal)
}

func validRevision(routeID uuid.UUID, revisionNumber int) bool {
	return routeID != uuid.Nil && revisionNumber > 0 && revisionNumber <= math.MaxInt32
}

// expectedReferences derives the ordered references from the revision's
// frozen points: three to five distinct, contiguous ordinals, each selecting
// a vertex of the stored track. Altitude is not part of target identity.
func expectedReferences(rev Revision) ([]Reference, error) {
	n := len(rev.Points)
	if n < minPoints || n > maxPoints {
		return nil, Failure(ErrCorruptData, fmt.Errorf("%d evaluation points", n))
	}
	refs := make([]Reference, n)
	seen := make([]bool, n)
	for _, p := range rev.Points {
		if p.Ordinal < 0 || p.Ordinal >= n || seen[p.Ordinal] {
			return nil, Failure(ErrCorruptData, errors.New("point ordinals are not contiguous and distinct"))
		}
		if p.GPXIndex < 0 || p.GPXIndex >= len(rev.Track) {
			return nil, Failure(ErrCorruptData, fmt.Errorf("point %d is off the track", p.Ordinal))
		}
		seen[p.Ordinal] = true
		refs[p.Ordinal] = Reference{
			Ordinal:         p.Ordinal,
			SourceReference: SourceReference(rev.RouteID, rev.Number, p.Ordinal),
			Point:           forecastPoint(rev.Track[p.GPXIndex]),
		}
	}
	return refs, nil
}

func forecastPoint(c routecatalog.Coordinate) forecast.Point {
	return forecast.Point{Longitude: c.Longitude, Latitude: c.Latitude}
}

// StagedReferences returns rev's stored staging references in editorial order
// after checking them against its frozen evaluation points, as a repeated
// Stage would. Every reference of a ready staging must have a confirmed
// target revision. Any disagreement, or a missing staging, is ErrCorruptData.
func StagedReferences(rev Revision) ([]Reference, error) {
	if rev.Staging == nil {
		return nil, Failure(ErrCorruptData, errors.New("revision has no staging"))
	}
	expected, err := expectedReferences(rev)
	if err != nil {
		return nil, err
	}
	return matchIntent(rev.Staging, expected)
}

// matchIntent returns the stored references in editorial order when they
// agree with the expected keys and coordinates. A ready staging must have
// every result confirmed.
func matchIntent(stored *Staging, expected []Reference) ([]Reference, error) {
	refs := byOrdinal(stored.References)
	if len(refs) != len(expected) {
		return nil, Failure(ErrCorruptData, fmt.Errorf("staging has %d references, revision has %d points", len(refs), len(expected)))
	}
	for i, ref := range refs {
		want := expected[i]
		if ref.Ordinal != want.Ordinal || ref.SourceReference != want.SourceReference || ref.Point != want.Point {
			return nil, Failure(ErrCorruptData, fmt.Errorf("staged reference %d disagrees with the revision", want.Ordinal))
		}
		if ref.TargetRevision < 0 || (stored.Status == StatusReady && ref.TargetRevision == 0) {
			return nil, Failure(ErrCorruptData, fmt.Errorf("staged reference %d has no valid target revision", want.Ordinal))
		}
	}
	return refs, nil
}

// byOrdinal returns a copy of refs in editorial order.
func byOrdinal(refs []Reference) []Reference {
	sorted := slices.Clone(refs)
	slices.SortFunc(sorted, func(a, b Reference) int { return a.Ordinal - b.Ordinal })
	return sorted
}

// confirmRegistration accepts a registry result only when it is the active
// association of exactly the intended key at the frozen coordinate.
func confirmRegistration(ref Reference, got forecast.TargetReference) error {
	if got.SourceCapability != SourceCapability || got.SourceReference != ref.SourceReference ||
		got.Point != ref.Point || !got.Active() || got.Revision <= 0 {
		return Failure(ErrConflict, fmt.Errorf("registry result for point %d disagrees with its intent", ref.Ordinal))
	}
	return nil
}
