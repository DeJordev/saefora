package forecast

import (
	"errors"
	"time"
)

// ErrInvalidPoint reports point-query coordinates that cannot be normalized.
var ErrInvalidPoint = errors.New("forecast: invalid point")

// ErrStalePointGeneration reports an attempt to fill a run that is no longer
// the globally observed run for its model and grid.
var ErrStalePointGeneration = errors.New("forecast: point generation run is stale")

// PointGridCell identifies one cell in the global 500 m EPSG:25829 grid.
// Center is the cell centre transformed back to WGS 84 for provider requests.
type PointGridCell struct {
	EastingIndex  int64
	NorthingIndex int64
	Center        Point
}

// PointRawResponse contains one transient provider response retained only
// with its point-cache generation.
type PointRawResponse struct {
	RetrievedAt time.Time
	Response    []byte
}

// PointGeneration is one immutable set of point-query results for a cell and
// observed model run. Requested points on children are normalized to Cell's
// centre when stored and read; the original query coordinate is never retained.
type PointGeneration struct {
	RunID         RunID
	Cell          PointGridCell
	Values        []NumericValue
	Absences      []NumericAbsence
	SolarDays     []SolarDay
	SolarAbsences []SolarAbsence
	RawResponses  []PointRawResponse
}

// ValidatePointInput rejects non-finite or out-of-range WGS 84 coordinates
// before any database I/O. The returned error does not include the input.
func ValidatePointInput(point Point) error {
	if !(point.Latitude >= -90 && point.Latitude <= 90) {
		return ErrInvalidPoint
	}
	if !(point.Longitude >= -180 && point.Longitude <= 180) {
		return ErrInvalidPoint
	}
	return nil
}
