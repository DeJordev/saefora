package meteosix

import (
	"context"
	"net/http"
	"net/url"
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

	pointCount := len(request.Points)
	batches := make([]SolarBatch, 0, (pointCount+maximumBatchSize-1)/maximumBatchSize)
	for firstPointIndex := 0; firstPointIndex < pointCount; firstPointIndex += maximumBatchSize {
		batchSize := min(maximumBatchSize, pointCount-firstPointIndex)
		batchNumber := len(batches) + 1
		batchPoints := request.Points[firstPointIndex : firstPointIndex+batchSize]
		response, err := c.fetchBatchWithRetry(ctx, batchNumber, func(ctx context.Context) ([]byte, error) {
			return c.fetchOneSolarBatch(ctx, SolarRequest{Points: batchPoints, StartDate: request.StartDate, EndDate: request.EndDate}, batchNumber)
		})
		if err != nil {
			return nil, err
		}

		batches = append(batches, SolarBatch{
			FirstPointIndex: firstPointIndex,
			PointCount:      batchSize,
			RawResponse:     response,
		})
	}

	return batches, nil
}

// civilDateQueryValue formats d as the date-only instant MeteoSIX expects for
// startTime/endTime (manual §8.3: only the date is significant for
// /getSolarInfo).
func civilDateQueryValue(d CivilDate) string {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Format("2006-01-02T15:04:05")
}

func (c *Client) fetchOneSolarBatch(ctx context.Context, request SolarRequest, batchNumber int) ([]byte, error) {
	requestURL := *c.solarEndpoint
	query := url.Values{}
	query.Set("coords", formattedCoordinates(request.Points))
	query.Set("startTime", civilDateQueryValue(request.StartDate))
	query.Set("endTime", civilDateQueryValue(request.EndDate))
	query.Set("tz", "UTC")
	query.Set("CRS", "EPSG:4326")
	query.Set("format", "application/json")
	query.Set("exceptionsFormat", "application/json")
	query.Set("API_KEY", c.apiKey.Reveal())
	requestURL.RawQuery = query.Encode()

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, newSolarError(ErrorTransport, batchNumber, 0)
	}
	httpRequest.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		if contextError := providerContextError("solar", ctx, batchNumber); contextError != nil {
			return nil, contextError
		}
		return nil, newSolarError(ErrorTransport, batchNumber, 0)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		retryAfter, hasRetryAfter := parseRetryAfter(response.Header)
		return nil, newHTTPStatusError("solar", batchNumber, response.StatusCode, retryAfter, hasRetryAfter)
	}

	rawResponse, err := readBoundedBody(response.Body, "solar", batchNumber)
	if err != nil {
		if contextError := providerContextError("solar", ctx, batchNumber); contextError != nil {
			return nil, contextError
		}
		return nil, err
	}
	if err := validateEnvelope(rawResponse, "solar", batchNumber); err != nil {
		return nil, err
	}

	return rawResponse, nil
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
