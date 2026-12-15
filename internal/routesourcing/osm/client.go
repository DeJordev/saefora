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

	// userAgent identifies the service and a contact to the OSM API and
	// Overpass, as their usage policies require; overpass-api.de answers a
	// bare "saefora" with 406 Not Acceptable.
	userAgent            = "saefora/1.0 (+https://github.com/DeJordev/saefora)"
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
	if err != nil || !isBareEndpoint(parsed, apiPath) || !allowedScheme(parsed) {
		return nil, ErrInvalidEndpoint
	}
	return &Client{
		endpoint:       parsed,
		httpClient:     newHTTPClient(transport),
		requestTimeout: requestTimeout,
		retryDelays:    []time.Duration{time.Second, 4 * time.Second},
	}, nil
}

func newHTTPClient(transport http.RoundTripper) *http.Client {
	return &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
	}
}

func isBareEndpoint(parsed *url.URL, path string) bool {
	return parsed.IsAbs() && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" &&
		!parsed.ForceQuery && parsed.Fragment == "" && parsed.Path == path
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
	return c.read(ctx, id, "full")
}

// Current returns the raw relation/{id} document, without members' data, for
// Eligible. A deleted relation is ErrRelationGone and one never known is
// ErrRelationNotFound.
func (c *Client) Current(ctx context.Context, id int64) ([]byte, error) {
	return c.read(ctx, id)
}

func (c *Client) read(ctx context.Context, id int64, suffix ...string) ([]byte, error) {
	if id <= 0 {
		return nil, ErrInvalidRelationID
	}
	requestURL := c.endpoint.JoinPath(append([]string{"relation", strconv.FormatInt(id, 10)}, suffix...)...).String()
	return retry(ctx, c.retryDelays, ErrUnavailable, func() ([]byte, error) { return c.get(ctx, requestURL) })
}

// retry repeats attempt after each delay while it fails with a
// retryableError, and reports the last one as unavailable.
func retry(ctx context.Context, delays []time.Duration, unavailable error, attempt func() ([]byte, error)) ([]byte, error) {
	for n := 0; ; n++ {
		body, err := attempt()
		var failure retryableError
		if !errors.As(err, &failure) {
			return body, err
		}
		if n == len(delays) {
			return nil, fmt.Errorf("%w: %s after %d attempts", unavailable, failure.stage, n+1)
		}
		if err := wait(ctx, delays[n]); err != nil {
			return nil, err
		}
	}
}

// retryableError is an attempt failure worth repeating.
type retryableError struct{ stage string }

func (e retryableError) Error() string { return "retryable osm failure: " + e.stage }

// get performs one bounded attempt. The body is closed before it returns.
func (c *Client) get(ctx context.Context, requestURL string) ([]byte, error) {
	policy := exchange{timeout: c.requestTimeout, limit: maximumRelationBytes, classify: classify, unavailable: ErrUnavailable}
	return policy.do(ctx, c.httpClient, func(ctx context.Context) (*http.Request, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
		if err == nil {
			request.Header.Set("Accept", "application/xml")
		}
		return request, err
	})
}

// exchange bounds one attempt: its duration, the body read and the error
// that reports a final failure. classify maps a status to nil for success.
type exchange struct {
	timeout     time.Duration
	limit       int
	classify    func(status int) error
	unavailable error
}

// do sends the request newRequest builds with the project User-Agent and
// reads at most limit bytes of a successful response.
func (e exchange) do(ctx context.Context, client *http.Client, newRequest func(context.Context) (*http.Request, error)) ([]byte, error) {
	attemptContext, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	request, err := newRequest(attemptContext)
	if err != nil {
		return nil, fmt.Errorf("%w: request", e.unavailable)
	}
	request.Header.Set("User-Agent", userAgent)
	response, err := client.Do(request)
	if err != nil {
		return nil, e.transportFailure(ctx, err, "transport")
	}
	defer response.Body.Close()
	if err := e.classify(response.StatusCode); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, int64(e.limit)+1))
	if err != nil {
		return nil, e.transportFailure(ctx, err, "read")
	}
	if len(body) > e.limit {
		return nil, fmt.Errorf("%w: response too large", e.unavailable)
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
func (e exchange) transportFailure(ctx context.Context, err error, stage string) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, errRedirect) {
		return fmt.Errorf("%w: redirect", e.unavailable)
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
