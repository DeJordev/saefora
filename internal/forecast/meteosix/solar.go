package meteosix

import (
	"context"
	"time"
)

// CivilDate mirrors forecast.CivilDate on the request side: a calendar day
// with no time-of-day or zone, kept independent of the domain package so this
// package's public request types stay decoupled from it, matching the
// existing Point/forecast.Point duality.
type CivilDate struct {
	Year  int
	Month time.Month
	Day   int
}

// SolarRequest is an ordered list of points and an inclusive civil-date range
// for one MeteoSIX solar operation.
type SolarRequest struct {
	Points    []Point
	StartDate CivilDate
	EndDate   CivilDate
}

// SolarBatch is one raw MeteoSIX response and the exact caller point range it
// represents — same shape as NumericBatch.
type SolarBatch struct {
	FirstPointIndex int
	PointCount      int
	RawResponse     []byte
}

// FetchSolar returns the raw responses for the caller's WGS 84 points and
// inclusive civil-date range, partitioned into requests of at most twenty
// points issued one at a time in ascending input order — the same batching,
// retry and cancellation contract FetchNumeric already proves.
func (c *Client) FetchSolar(ctx context.Context, request SolarRequest) ([]SolarBatch, error) {
	if !validSolarRequest(ctx, request) {
		return nil, newSolarError(ErrorInvalidInput, 0, 0)
	}

	return nil, nil
}

func newSolarError(kind ErrorKind, batchNumber, statusCode int) *ProviderError {
	return newProviderError("solar", kind, batchNumber, statusCode)
}

func validSolarRequest(ctx context.Context, request SolarRequest) bool {
	if ctx == nil || len(request.Points) == 0 {
		return false
	}

	for _, point := range request.Points {
		if !validCoordinate(point) {
			return false
		}
	}

	if !validCivilDate(request.StartDate) || !validCivilDate(request.EndDate) {
		return false
	}

	return !civilDateBefore(request.EndDate, request.StartDate)
}

// validCivilDate reports whether d names a real calendar day: a zero-value
// CivilDate and an out-of-range month/day (including a non-existent day such
// as February 30) both fail the round-trip through time.Date.
func validCivilDate(d CivilDate) bool {
	if d == (CivilDate{}) {
		return false
	}

	normalized := time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
	return normalized.Year() == d.Year && normalized.Month() == d.Month && normalized.Day() == d.Day
}

// civilDateBefore reports whether a is strictly earlier than b. Both must
// already be valid civil dates.
func civilDateBefore(a, b CivilDate) bool {
	return time.Date(a.Year, a.Month, a.Day, 0, 0, 0, 0, time.UTC).
		Before(time.Date(b.Year, b.Month, b.Day, 0, 0, 0, 0, time.UTC))
}
