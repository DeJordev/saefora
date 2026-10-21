package geography

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/galiciaboundary"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
)

// Status is the geographic outcome of evaluating one complete route track.
type Status string

const (
	// Eligible means the whole track is clearly within Galicia or has a complete positive finding.
	Eligible Status = "eligible"
	// NeedsReview means some track portion is within 40 m of the boundary.
	NeedsReview Status = "needs_review"
	// Ineligible means a clear excursion or a complete negative finding was recorded.
	Ineligible Status = "ineligible"
)

// Reason identifies the geographic basis for a result without exposing coordinates.
type Reason string

const (
	// ReasonInsideGalicia accompanies Eligible when the whole track and its
	// selected points lie inside Galicia beyond the review band.
	ReasonInsideGalicia Reason = "inside_galicia"
	// ReasonOutsideGalicia accompanies Ineligible when a track portion or
	// selected point is more than 40 m outside Galicia; no finding overrides it.
	ReasonOutsideGalicia Reason = "outside_galicia"
	// ReasonBoundaryUncertain accompanies NeedsReview when some portion lies in
	// the review band and no complete matching finding resolves it.
	ReasonBoundaryUncertain Reason = "boundary_uncertain"
	// ReasonManualFinding accompanies Eligible when a complete matching finding
	// affirms that the whole route lies in Galicia.
	ReasonManualFinding Reason = "manual_finding_affirms_galicia"
	// ReasonManualFindingNo accompanies Ineligible when a complete matching
	// finding concludes that the route does not lie wholly in Galicia.
	ReasonManualFindingNo Reason = "manual_finding_rejects_galicia"
)

// reviewBandLimitMetres adds a 1 mm conservative margin to the 40 m review band, so
// a portion at exactly 40 m after coordinate rounding still needs review on
// either side of the boundary.
const reviewBandLimitMetres = 40.001

// BoundaryEdition identifies the official CNIG/IGN boundary used for route checks.
const BoundaryEdition = galiciaboundary.Edition

var (
	errBoundaryUnavailable = errors.New("pinned Galicia boundary is unavailable or corrupt")
	errInvalidTrack        = errors.New("invalid route track")
	errInvalidPointIndex   = errors.New("selected point index is outside the track")
	errPointIndexOrder     = errors.New("selected point indices must be strictly increasing")
)

// Result reports a geographic outcome and identifies the assessed track,
// boundary edition, and affected segment or selected point when review is needed.
type Result struct {
	Status          Status
	Reason          Reason
	BoundaryEdition string
	TrackIdentity   string
	Affected        string
}

// ManualFinding is a supplied editorial assessment for a result in the review band.
type ManualFinding struct {
	BoundaryEdition     string
	TrackIdentity       string
	Affected            string
	Reviewer            string
	ReviewedAt          time.Time
	Evidence            string
	Rationale           string
	WholeRouteInGalicia bool
}

type selectedCoordinate struct {
	Index     int     `json:"index"`
	Longitude float64 `json:"longitude"`
	Latitude  float64 `json:"latitude"`
}

// Querier runs one PostGIS query. A *pgxpool.Pool or a pgx.Tx satisfies it, so
// a caller that holds a transaction keeps the evaluation on its connection.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type spatialResult struct {
	boundaryValid bool
	boundaryEmpty bool
	trackOutside  bool
	trackFar      bool
	pointsOutside bool
	pointsFar     bool
	affected      string
}

// Evaluate validates selected indices and classifies every segment of track
// against the pinned official area using PostGIS metre-based geometry.
func Evaluate(ctx context.Context, db Querier, track gpx.Track, pointIndices []int, manual *ManualFinding) (Result, error) {
	if ctx == nil || db == nil {
		return Result{}, errors.New("geographic evaluator requires context and PostgreSQL")
	}
	if err := validateTrack(track); err != nil {
		return Result{}, err
	}
	selected, err := selectedCoordinates(track, pointIndices)
	if err != nil {
		return Result{}, err
	}
	line := lineStringWKB(track.Points)
	identity := sha256.Sum256(line)
	result := Result{
		BoundaryEdition: BoundaryEdition,
		TrackIdentity:   hex.EncodeToString(identity[:]),
	}
	boundary, err := galiciaboundary.Load()
	if err != nil {
		return result, errBoundaryUnavailable
	}
	selectedJSON, err := json.Marshal(selected)
	if err != nil {
		return result, fmt.Errorf("encode selected route points: %w", err)
	}
	spatial, err := classify(ctx, db, boundary, line, selectedJSON)
	if err != nil {
		return result, err
	}
	return resolveSpatial(result, spatial, manual)
}

func resolveSpatial(result Result, spatial spatialResult, manual *ManualFinding) (Result, error) {
	if !spatial.boundaryValid || spatial.boundaryEmpty {
		return result, errBoundaryUnavailable
	}
	result.Affected = spatial.affected
	if spatial.trackOutside || spatial.pointsOutside {
		result.Status, result.Reason = Ineligible, ReasonOutsideGalicia
		return result, nil
	}
	if spatial.trackFar && spatial.pointsFar {
		result.Status, result.Reason = Eligible, ReasonInsideGalicia
		return result, nil
	}
	result.Status, result.Reason = NeedsReview, ReasonBoundaryUncertain
	if result.Affected == "" {
		result.Affected = "track"
	}
	result.Status, result.Reason = resolveManual(result, manual)
	return result, nil
}

func validateTrack(track gpx.Track) error {
	if len(track.Points) < 2 {
		return fmt.Errorf("%w: at least two ordered points are required", errInvalidTrack)
	}
	for _, point := range track.Points {
		if !validCoordinate(point.Latitude, -90, 90) || !validCoordinate(point.Longitude, -180, 180) {
			return fmt.Errorf("%w: coordinate is outside WGS 84 bounds", errInvalidTrack)
		}
	}
	return nil
}

func validCoordinate(value, minimum, maximum float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= minimum && value <= maximum
}

func selectedCoordinates(track gpx.Track, indices []int) ([]selectedCoordinate, error) {
	selected := make([]selectedCoordinate, 0, len(indices))
	last := -1
	for _, index := range indices {
		if index < 0 || index >= len(track.Points) {
			return nil, errInvalidPointIndex
		}
		if index <= last {
			return nil, errPointIndexOrder
		}
		point := track.Points[index]
		selected = append(selected, selectedCoordinate{
			Index: index, Longitude: point.Longitude, Latitude: point.Latitude,
		})
		last = index
	}
	return selected, nil
}

func resolveManual(result Result, finding *ManualFinding) (Status, Reason) {
	if finding == nil || finding.BoundaryEdition != result.BoundaryEdition ||
		finding.TrackIdentity != result.TrackIdentity || finding.Affected != result.Affected ||
		strings.TrimSpace(finding.Reviewer) == "" || finding.ReviewedAt.IsZero() ||
		strings.TrimSpace(finding.Evidence) == "" || strings.TrimSpace(finding.Rationale) == "" {
		return NeedsReview, ReasonBoundaryUncertain
	}
	if !finding.WholeRouteInGalicia {
		return Ineligible, ReasonManualFindingNo
	}
	return Eligible, ReasonManualFinding
}
