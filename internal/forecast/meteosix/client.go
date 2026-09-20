// Package meteosix provides the internal HTTP boundary for MeteoSIX forecast
// responses while preventing provider DTOs and credentials from escaping it.
package meteosix

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	forecastconfig "github.com/DeJordev/saefora/internal/forecast/config"
)

const (
	numericPath      = "/apiv5/getNumericForecastInfo"
	solarPath        = "/apiv5/getSolarInfo"
	maximumBatchSize = 20
	// maximumResponseBytes bounds one accepted provider body at 32 MiB.
	maximumResponseBytes = 32 << 20
	// featureCollectionType is the only envelope this boundary accepts as data.
	featureCollectionType = "FeatureCollection"
)

// Client fetches raw MeteoSIX response batches for every operation this
// package exposes (numeric and solar), sharing one transport, retry and
// redaction boundary.
type Client struct {
	numericEndpoint *url.URL
	solarEndpoint   *url.URL
	httpClient      *http.Client
	apiKey          forecastconfig.APIKey
	// sleep waits before a retried attempt. It defaults to a real timer and
	// is overridden by tests so retries never depend on the wall clock.
	sleep func(context.Context, time.Duration) error
}

// NewClient validates the injected numeric and solar endpoints and HTTP
// dependency before constructing a MeteoSIX client. HTTP endpoints are
// permitted only for syntactically loopback test servers.
func NewClient(numericEndpoint, solarEndpoint string, httpClient *http.Client, apiKey forecastconfig.APIKey) (*Client, error) {
	parsedNumericEndpoint, numericValid := validatedEndpoint(numericEndpoint, numericPath)
	parsedSolarEndpoint, solarValid := validatedEndpoint(solarEndpoint, solarPath)
	if !numericValid || !solarValid || httpClient == nil || httpClient.Timeout <= 0 || strings.TrimSpace(apiKey.Reveal()) == "" {
		// No specific operation is in progress yet: the failing input could
		// be either endpoint, the HTTP client or the API key, so the error
		// must not claim "numeric" or "solar".
		return nil, newProviderError("client", ErrorInvalidInput, 0, 0)
	}

	return &Client{
		numericEndpoint: parsedNumericEndpoint,
		solarEndpoint:   parsedSolarEndpoint,
		httpClient:      httpClient,
		apiKey:          apiKey,
		sleep:           defaultSleep,
	}, nil
}

// FetchNumeric returns the raw responses for the caller's WGS 84 points,
// partitioned into requests of at most twenty points issued one at a time in
// ascending input order. Batches keep the caller's order and duplicates, and
// each result carries the exact caller range it represents.
//
// A batch failing with a transient category — a transport error or an HTTP
// 429/5xx response — is retried up to three total attempts, waiting between
// attempts (increasing by default, or the response's Retry-After when
// present, always capped at 30s) before FetchNumeric reports a failure for
// that batch. Every other failure, including context cancellation or a
// deadline reached during a retry wait, stops after one attempt.
func (c *Client) FetchNumeric(ctx context.Context, request NumericRequest) ([]NumericBatch, error) {
	if !validNumericRequest(ctx, request) {
		return nil, newNumericError(ErrorInvalidInput, 0, 0)
	}

	pointCount := len(request.Points)
	batches := make([]NumericBatch, 0, (pointCount+maximumBatchSize-1)/maximumBatchSize)
	for firstPointIndex := 0; firstPointIndex < pointCount; firstPointIndex += maximumBatchSize {
		batchSize := min(maximumBatchSize, pointCount-firstPointIndex)
		batchNumber := len(batches) + 1
		batchPoints := request.Points[firstPointIndex : firstPointIndex+batchSize]
		response, err := c.fetchBatchWithRetry(ctx, batchNumber, func(ctx context.Context) ([]byte, error) {
			return c.fetchOneNumericBatch(ctx, NumericRequest{Points: batchPoints, Variables: request.Variables}, batchNumber)
		})
		if err != nil {
			return nil, err
		}

		batches = append(batches, NumericBatch{
			FirstPointIndex: firstPointIndex,
			PointCount:      batchSize,
			RawResponse:     response,
		})
	}

	return batches, nil
}

// validatedEndpoint parses raw and accepts it only when it is an absolute
// numeric or solar MeteoSIX endpoint ending in expectedPathSuffix, with no
// user info, query or fragment. HTTP endpoints are permitted only for
// syntactically loopback test servers.
func validatedEndpoint(raw, expectedPathSuffix string) (*url.URL, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || !strings.HasSuffix(parsed.Path, expectedPathSuffix) {
		return nil, false
	}

	if !strings.EqualFold(parsed.Scheme, "https") && !strings.EqualFold(parsed.Scheme, "http") {
		return nil, false
	}
	if strings.EqualFold(parsed.Scheme, "http") && !isLoopbackHost(parsed.Hostname()) {
		return nil, false
	}

	return parsed, true
}

func isLoopbackHost(hostname string) bool {
	return strings.EqualFold(hostname, "localhost") || (net.ParseIP(hostname) != nil && net.ParseIP(hostname).IsLoopback())
}

// validCoordinate reports whether point is a finite WGS 84 coordinate.
func validCoordinate(point Point) bool {
	return !math.IsNaN(point.Longitude) && !math.IsInf(point.Longitude, 0) && point.Longitude >= -180 && point.Longitude <= 180 &&
		!math.IsNaN(point.Latitude) && !math.IsInf(point.Latitude, 0) && point.Latitude >= -90 && point.Latitude <= 90
}

func validNumericRequest(ctx context.Context, request NumericRequest) bool {
	if ctx == nil || len(request.Points) == 0 || len(request.Variables) == 0 {
		return false
	}

	for _, point := range request.Points {
		if !validCoordinate(point) {
			return false
		}
	}

	seen := make(map[Variable]struct{}, len(request.Variables))
	for _, variable := range request.Variables {
		if _, approved := approvedVariables[variable]; !approved {
			return false
		}
		if _, duplicate := seen[variable]; duplicate {
			return false
		}
		seen[variable] = struct{}{}
	}

	return true
}

// fetchBatchWithRetry attempts one batch up to maximumAttempts times by
// calling attempt, retrying only a transport failure or an HTTP 429/5xx
// response. Every other failure, including cancellation, stops after its
// first attempt. A wait between attempts honours a valid Retry-After from the
// previous response and stops promptly if the caller's context is done
// first. attempt performs exactly one try for any MeteoSIX operation; the
// retry policy itself is operation-agnostic.
func (c *Client) fetchBatchWithRetry(ctx context.Context, batchNumber int, attempt func(context.Context) ([]byte, error)) ([]byte, error) {
	for attemptNumber := 1; ; attemptNumber++ {
		response, err := attempt(ctx)
		if err == nil {
			return response, nil
		}

		providerErr, isProviderErr := err.(*ProviderError)
		if attemptNumber == maximumAttempts || !isProviderErr || !retryableProviderError(providerErr) {
			return nil, err
		}

		wait := retryWait(attemptNumber, providerErr.retryAfter, providerErr.hasRetryAfter)
		if sleepErr := c.sleep(ctx, wait); sleepErr != nil {
			if contextErr := providerContextError(providerErr.operation, ctx, batchNumber); contextErr != nil {
				return nil, contextErr
			}
			return nil, err
		}
	}
}

func (c *Client) fetchOneNumericBatch(ctx context.Context, request NumericRequest, batchNumber int) ([]byte, error) {
	requestURL := *c.numericEndpoint
	query := url.Values{}
	query.Set("coords", formattedCoordinates(request.Points))
	query.Set("variables", joinVariables(request.Variables))
	query.Set("models", strings.TrimRight(strings.Repeat("WRF,", len(request.Variables)), ","))
	query.Set("grids", strings.TrimRight(strings.Repeat("1km,", len(request.Variables)), ","))
	query.Set("tz", "UTC")
	query.Set("CRS", "EPSG:4326")
	query.Set("format", "application/json")
	query.Set("exceptionsFormat", "application/json")
	query.Set("autoAdjustPosition", "true")
	query.Set("API_KEY", c.apiKey.Reveal())
	requestURL.RawQuery = query.Encode()

	return c.doProviderRequest(ctx, "numeric", &requestURL, batchNumber)
}

// doProviderRequest issues one GET against requestURL and classifies the
// result, shared by every MeteoSIX operation (numeric and solar): a
// transport or non-2xx failure, an oversized or unreadable body, and the
// FeatureCollection/exception envelope check all use the same safe,
// operation-labeled error boundary.
func (c *Client) doProviderRequest(ctx context.Context, operation string, requestURL *url.URL, batchNumber int) ([]byte, error) {
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, newProviderError(operation, ErrorTransport, batchNumber, 0)
	}
	httpRequest.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		if contextError := providerContextError(operation, ctx, batchNumber); contextError != nil {
			return nil, contextError
		}
		return nil, newProviderError(operation, ErrorTransport, batchNumber, 0)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		retryAfter, hasRetryAfter := parseRetryAfter(response.Header)
		return nil, newHTTPStatusError(operation, batchNumber, response.StatusCode, retryAfter, hasRetryAfter)
	}

	rawResponse, err := readBoundedBody(response.Body, operation, batchNumber)
	if err != nil {
		if contextError := providerContextError(operation, ctx, batchNumber); contextError != nil {
			return nil, contextError
		}
		return nil, err
	}
	if err := validateEnvelope(rawResponse, operation, batchNumber); err != nil {
		return nil, err
	}

	return rawResponse, nil
}

func providerContextError(operation string, ctx context.Context, batchNumber int) *ProviderError {
	switch ctx.Err() {
	case context.Canceled:
		return &ProviderError{operation: operation, Kind: ErrorCanceled, BatchNumber: batchNumber, cause: context.Canceled}
	case context.DeadlineExceeded:
		return &ProviderError{operation: operation, Kind: ErrorDeadlineExceeded, BatchNumber: batchNumber, cause: context.DeadlineExceeded}
	default:
		return nil
	}
}

// readBoundedBody takes at most one sentinel byte beyond the accepted maximum,
// so an oversized body is rejected without buffering all of it. It returns the
// accepted bytes exactly as read.
func readBoundedBody(body io.Reader, operation string, batchNumber int) ([]byte, error) {
	rawResponse, err := io.ReadAll(io.LimitReader(body, maximumResponseBytes+1))
	if err != nil {
		return nil, newProviderError(operation, ErrorResponseRead, batchNumber, 0)
	}
	if len(rawResponse) > maximumResponseBytes {
		return nil, newProviderError(operation, ErrorResponseTooLarge, batchNumber, 0)
	}
	if len(rawResponse) == 0 {
		return nil, newProviderError(operation, ErrorInvalidResponse, batchNumber, 0)
	}

	return rawResponse, nil
}

// validateEnvelope accepts only a documented FeatureCollection data envelope,
// shared by every MeteoSIX operation (manual §4.5), reporting a global
// provider exception as its own category. Unknown top-level fields are
// allowed, and no provider content reaches the returned error.
func validateEnvelope(rawResponse []byte, operation string, batchNumber int) error {
	var envelope providerEnvelope
	if err := json.Unmarshal(rawResponse, &envelope); err != nil {
		return newProviderError(operation, ErrorInvalidResponse, batchNumber, 0)
	}
	if jsonValueStartsWith(envelope.Exception, '{') {
		return newProviderError(operation, ErrorProviderException, batchNumber, 0)
	}
	if envelope.Type != featureCollectionType || !jsonValueStartsWith(envelope.Features, '[') {
		return newProviderError(operation, ErrorInvalidResponse, batchNumber, 0)
	}

	return nil
}

// jsonValueStartsWith reports whether an undecoded member opens with the given
// structural delimiter, separating a present object or array from an absent,
// null or scalar member without reading provider content.
func jsonValueStartsWith(rawValue json.RawMessage, delimiter byte) bool {
	trimmed := bytes.TrimSpace(rawValue)

	return len(trimmed) > 0 && trimmed[0] == delimiter
}

func formattedCoordinates(points []Point) string {
	coordinates := make([]string, len(points))
	for index, point := range points {
		coordinates[index] = strconv.FormatFloat(point.Longitude, 'g', -1, 64) + "," + strconv.FormatFloat(point.Latitude, 'g', -1, 64)
	}

	return strings.Join(coordinates, ";")
}

func joinVariables(variables []Variable) string {
	values := make([]string, len(variables))
	for index, variable := range variables {
		values[index] = string(variable)
	}

	return strings.Join(values, ",")
}
