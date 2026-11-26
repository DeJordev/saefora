package osm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	apiPath = "/api/0.6"
	// OfficialAPIEndpoint is the production OpenStreetMap API.
	OfficialAPIEndpoint = "https://api.openstreetmap.org" + apiPath

	// userAgent identifies the service to the OSM API, as its usage policy requires.
	userAgent            = "saefora"
	requestTimeout       = 30 * time.Second
	maximumRelationBytes = 8 << 20
)

var (
	// ErrInvalidEndpoint means the endpoint is not a bare HTTPS API 0.6 URL,
	// or an HTTP one on a loopback test server.
	ErrInvalidEndpoint = errors.New("invalid osm api endpoint")
	// ErrInvalidRelationID means the relation identifier is not positive.
	ErrInvalidRelationID = errors.New("invalid osm relation id")
	// ErrRelationGone means the API reports the relation as deleted (410).
	ErrRelationGone = errors.New("osm relation gone")
	// ErrRelationNotFound means the API has never known the relation (404).
	ErrRelationNotFound = errors.New("osm relation not found")
	// ErrUnavailable means the relation could not be read: a rejected status,
	// redirect, oversized body, or retryable failures beyond the retry bound.
	// The caller's cancellation and deadline are returned as context errors.
	ErrUnavailable = errors.New("osm relation unavailable")

	errRedirect = errors.New("redirect refused")
)

// Client fetches one relation at a time from the OSM API. A rate limit, a
// server error or a network failure is retried a bounded number of times;
// any other outcome is final. Nothing here logs or follows redirects.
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
		!parsed.ForceQuery && parsed.Fragment == "" && parsed.Path == apiPath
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

// Relation returns the raw relation/{id}/full document for Normalize.
func (c *Client) Relation(ctx context.Context, id int64) ([]byte, error) {
	if id <= 0 {
		return nil, ErrInvalidRelationID
	}
	requestURL := c.endpoint.JoinPath("relation", strconv.FormatInt(id, 10), "full")
	for attempt := 0; ; attempt++ {
		body, err := c.get(ctx, requestURL.String())
		var retry retryableError
		if !errors.As(err, &retry) {
			return body, err
		}
		if attempt == len(c.retryDelays) {
			return nil, fmt.Errorf("%w: %s after %d attempts", ErrUnavailable, retry.stage, attempt+1)
		}
		if err := wait(ctx, c.retryDelays[attempt]); err != nil {
			return nil, err
		}
	}
}

// retryableError is an attempt failure worth repeating.
type retryableError struct{ stage string }

func (e retryableError) Error() string { return "retryable osm failure: " + e.stage }

// get performs one bounded attempt. The body is closed before it returns.
func (c *Client) get(ctx context.Context, requestURL string) ([]byte, error) {
	attemptContext, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(attemptContext, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: request", ErrUnavailable)
	}
	request.Header.Set("Accept", "application/xml")
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, transportFailure(ctx, err, "transport")
	}
	defer response.Body.Close()
	if err := classify(response.StatusCode); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumRelationBytes+1))
	if err != nil {
		return nil, transportFailure(ctx, err, "read")
	}
	if len(body) > maximumRelationBytes {
		return nil, fmt.Errorf("%w: response too large", ErrUnavailable)
	}
	return body, nil
}

func classify(status int) error {
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusGone:
		return ErrRelationGone
	case status == http.StatusNotFound:
		return ErrRelationNotFound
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
