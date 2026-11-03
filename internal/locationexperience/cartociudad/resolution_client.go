package cartociudad

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/DeJordev/saefora/internal/locationexperience"
)

const (
	findPath = "/geocoder/api/geocoder/find"
	// OfficialFindEndpoint is the production find operation.
	OfficialFindEndpoint = "https://www.cartociudad.es" + findPath

	// maximumFindBytes bounds one find reply, whose area geometry can be large.
	maximumFindBytes = 1 << 20
)

var (
	// ErrInvalidFindEndpoint means the configured endpoint is not a bare HTTPS
	// find URL, or an HTTP one on a loopback test server.
	ErrInvalidFindEndpoint = errors.New("invalid cartociudad find endpoint")
	// ErrFindUnavailable means one find request failed: transport, redirect,
	// a status other than absence, size, decoding or the request's own time
	// limit. The caller's cancellation and deadline are returned as the
	// context's errors instead.
	ErrFindUnavailable = errors.New("cartociudad find unavailable")
)

// FindClient issues bounded CartoCiudad find requests for one selected
// identifier. It shares only the candidates client's fixed identity, scheme
// rule and redirect refusal, not its endpoint or response cap.
type FindClient struct {
	endpoint   *url.URL
	httpClient *http.Client
	// requestTimeout bounds one request; tests shorten it.
	requestTimeout time.Duration
}

// NewFindClient validates endpoint and returns a client that sends every
// request through transport, or http.DefaultTransport when nil. Redirects are
// refused, so the identifier never reaches another destination.
func NewFindClient(endpoint string, transport http.RoundTripper) (*FindClient, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Path != findPath || !isBareEndpoint(withPath(parsed, candidatesPath)) || !allowedScheme(parsed) {
		return nil, ErrInvalidFindEndpoint
	}
	return &FindClient{
		endpoint: parsed,
		httpClient: &http.Client{
			Transport:     transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
		},
		requestTimeout: requestTimeout,
	}, nil
}

// withPath returns a copy of parsed at path, so the candidates endpoint rule
// checks every other URL part of a find endpoint.
func withPath(parsed *url.URL, path string) *url.URL {
	copied := *parsed
	copied.Path = path
	return &copied
}

// get performs one bounded GET with query and returns the accepted body; 204
// and 404 are the source's absence. The body is closed on every path before
// get returns.
func (c *FindClient) get(ctx context.Context, query url.Values) ([]byte, error) {
	requestContext, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()

	requestURL := *c.endpoint
	requestURL.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: request", ErrFindUnavailable)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		// The transport error embeds the URL, and so the identifier.
		return nil, findFailure(ctx, "transport")
	}
	defer response.Body.Close()

	switch {
	case response.StatusCode == http.StatusNoContent || response.StatusCode == http.StatusNotFound:
		return nil, locationexperience.ErrSourceItemNotFound
	case response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices:
		return nil, fmt.Errorf("%w: status %d", ErrFindUnavailable, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumFindBytes+1))
	if err != nil {
		return nil, findFailure(ctx, "read")
	}
	if len(body) > maximumFindBytes {
		return nil, fmt.Errorf("%w: response too large", ErrFindUnavailable)
	}
	return body, nil
}

// findFailure prefers the caller's own context error, so cancellation and an
// earlier caller deadline stay distinguishable from this request's limit.
func findFailure(ctx context.Context, stage string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%w: %s", ErrFindUnavailable, stage)
}
