// Package mdt25 requests the IGN MDT25 elevation window around a route track
// from the INSPIRE WCS and decodes it with derive.DecodeGrid.
//
// A request covers the track's bounding box plus a margin that keeps the four
// cells of every bilinear interpolation inside the window. A rate limit, a
// server error or a network failure is retried a bounded number of times; any
// other outcome is final. Nothing here logs or follows redirects.
package mdt25

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routesourcing/derive"
)

const (
	servicePath = "/wcs-inspire/mdt"
	// OfficialEndpoint is the production IGN INSPIRE elevation WCS.
	OfficialEndpoint = "https://servicios.idee.es" + servicePath
	// CoverageID is the MDT25 coverage in geographic ETRS89 (EPSG:4258).
	CoverageID = "Elevacion4258_25"

	userAgent      = "saefora"
	requestTimeout = 60 * time.Second
	// marginDegrees exceeds four MDT25 cells (about 0.000225° each), so every
	// track vertex keeps its four interpolation neighbors inside the window.
	marginDegrees        = 0.001
	maximumCoverageBytes = 64 << 20
)

var (
	// ErrInvalidEndpoint means the endpoint is not the bare HTTPS WCS path,
	// or an HTTP one on a loopback test server.
	ErrInvalidEndpoint = errors.New("invalid mdt25 endpoint")
	// ErrInvalidTrack means the track is empty or has an invalid coordinate.
	ErrInvalidTrack = errors.New("invalid track for mdt25 coverage")
	// ErrUnavailable means the coverage could not be read: a rejected status,
	// redirect, oversized body, or retryable failures beyond the retry bound.
	// The caller's cancellation and deadline are returned as context errors.
	// A received but unreadable coverage is derive.ErrElevationUnavailable.
	ErrUnavailable = errors.New("mdt25 coverage unavailable")

	errRedirect = errors.New("redirect refused")
)

// Coverage is a decoded elevation window and the SHA-256 of the exact bytes
// received, which identify the elevation input of a derivation.
type Coverage struct {
	Grid   *derive.Grid
	SHA256 string
}

// Client issues bounded GetCoverage requests.
type Client struct {
	endpoint   *url.URL
	httpClient *http.Client
	// requestTimeout bounds one attempt and retryDelays the waits between
	// attempts; tests shorten them.
	requestTimeout time.Duration
	retryDelays    []time.Duration
}

// NewClient validates endpoint and returns a client that sends every request
// through transport, or http.DefaultTransport when nil.
func NewClient(endpoint string, transport http.RoundTripper) (*Client, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || !isBareEndpoint(parsed) || !allowedScheme(parsed) {
		return nil, ErrInvalidEndpoint
	}
	return &Client{
		endpoint: parsed,
		httpClient: &http.Client{
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
		},
		requestTimeout: requestTimeout,
		retryDelays:    []time.Duration{time.Second, 4 * time.Second},
	}, nil
}

func isBareEndpoint(parsed *url.URL) bool {
	return parsed.IsAbs() && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" &&
		!parsed.ForceQuery && parsed.Fragment == "" && parsed.Path == servicePath
}

// allowedScheme accepts HTTPS, and HTTP only for a loopback host.
func allowedScheme(parsed *url.URL) bool {
	if strings.EqualFold(parsed.Scheme, "https") {
		return true
	}
	host := parsed.Hostname()
	ip := net.ParseIP(host)
	return strings.EqualFold(parsed.Scheme, "http") && (strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback()))
}

// Coverage fetches and decodes the elevation window around track.
func (c *Client) Coverage(ctx context.Context, track []routecatalog.Coordinate) (Coverage, error) {
	requestURL, err := c.coverageURL(track)
	if err != nil {
		return Coverage{}, err
	}
	for attempt := 0; ; attempt++ {
		coverage, err := c.get(ctx, requestURL)
		var retry retryableError
		if !errors.As(err, &retry) {
			return coverage, err
		}
		if attempt == len(c.retryDelays) {
			return Coverage{}, fmt.Errorf("%w: %s after %d attempts", ErrUnavailable, retry.stage, attempt+1)
		}
		if err := wait(ctx, c.retryDelays[attempt]); err != nil {
			return Coverage{}, err
		}
	}
}

func (c *Client) coverageURL(track []routecatalog.Coordinate) (string, error) {
	if len(track) == 0 {
		return "", ErrInvalidTrack
	}
	south, north := math.Inf(1), math.Inf(-1)
	west, east := math.Inf(1), math.Inf(-1)
	for _, p := range track {
		if !(math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180) {
			return "", ErrInvalidTrack
		}
		south, north = min(south, p.Latitude), max(north, p.Latitude)
		west, east = min(west, p.Longitude), max(east, p.Longitude)
	}
	query := url.Values{
		"SERVICE":    {"WCS"},
		"VERSION":    {"2.0.1"},
		"REQUEST":    {"GetCoverage"},
		"COVERAGEID": {CoverageID},
		"FORMAT":     {"application/asc"},
		"SUBSET":     {subset("Lat", south, north), subset("Long", west, east)},
	}
	requestURL := *c.endpoint
	requestURL.RawQuery = query.Encode()
	return requestURL.String(), nil
}

func subset(axis string, low, high float64) string {
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	return axis + "(" + format(low-marginDegrees) + "," + format(high+marginDegrees) + ")"
}

// retryableError is an attempt failure worth repeating.
type retryableError struct{ stage string }

func (e retryableError) Error() string { return "retryable mdt25 failure: " + e.stage }

// get performs one bounded attempt. The body is closed before it returns.
func (c *Client) get(ctx context.Context, requestURL string) (Coverage, error) {
	attemptContext, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(attemptContext, http.MethodGet, requestURL, nil)
	if err != nil {
		return Coverage{}, fmt.Errorf("%w: request", ErrUnavailable)
	}
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return Coverage{}, transportFailure(ctx, err, "transport")
	}
	defer response.Body.Close()
	if err := classify(response.StatusCode); err != nil {
		return Coverage{}, err
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumCoverageBytes+1))
	if err != nil {
		return Coverage{}, transportFailure(ctx, err, "read")
	}
	if len(body) > maximumCoverageBytes {
		return Coverage{}, fmt.Errorf("%w: response too large", ErrUnavailable)
	}
	grid, err := derive.DecodeGrid(bytes.NewReader(body), response.Header.Get("Content-Type"))
	if err != nil {
		return Coverage{}, err
	}
	digest := sha256.Sum256(body)
	return Coverage{Grid: grid, SHA256: hex.EncodeToString(digest[:])}, nil
}

func classify(status int) error {
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		return retryableError{stage: "status " + strconv.Itoa(status)}
	default:
		return fmt.Errorf("%w: status %d", ErrUnavailable, status)
	}
}

// transportFailure returns the caller's own context error, so cancellation
// stays distinguishable from a failed attempt, and refuses a redirect.
func transportFailure(ctx context.Context, err error, stage string) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, errRedirect) {
		return fmt.Errorf("%w: redirect", ErrUnavailable)
	}
	return retryableError{stage: stage}
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
