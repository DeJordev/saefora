// Package cartociudad reads the CartoCiudad geocoder. Client reads
// geographic-name candidates, sending only the trimmed search text and a fixed
// province query; FindClient reads one selected population, sending only its
// identifier and the fixed population type. Each uses its own fixed endpoint
// and response cap, keeps the provider's wire types private and returns
// errors that never contain the text, identifier, a URL or a provider body.
// Nothing here logs, retries or follows redirects.
package cartociudad

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	candidatesPath = "/geocoder/api/geocoder/candidates"
	// OfficialCandidatesEndpoint is the production candidates operation.
	OfficialCandidatesEndpoint = "https://www.cartociudad.es" + candidatesPath

	// userAgent is the fixed identity of every request; no visitor header
	// is ever forwarded.
	userAgent            = "saefora"
	requestTimeout       = 3 * time.Second
	maximumResponseBytes = 256 << 10
)

var (
	// ErrInvalidEndpoint means the configured endpoint is not a bare HTTPS
	// candidates URL, or an HTTP one on a loopback test server.
	ErrInvalidEndpoint = errors.New("invalid cartociudad endpoint")
	// ErrUnavailable means one candidates request failed: transport,
	// redirect, status, size, decoding or the request's own time limit. The
	// caller's cancellation and deadline are returned as the context's
	// errors instead.
	ErrUnavailable = errors.New("cartociudad candidates unavailable")

	errRedirect = errors.New("redirect refused")
)

// Client issues bounded CartoCiudad candidates requests.
type Client struct {
	endpoint   *url.URL
	httpClient *http.Client
	// requestTimeout bounds one request; tests shorten it.
	requestTimeout time.Duration
}

// NewClient validates endpoint and returns a client that sends every request
// through transport, or http.DefaultTransport when nil. Redirects are refused,
// so the text never reaches another destination and no request is added.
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
	}, nil
}

func isBareEndpoint(parsed *url.URL) bool {
	return parsed.IsAbs() && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" &&
		!parsed.ForceQuery && parsed.Fragment == "" && parsed.Path == candidatesPath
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

// get performs one bounded GET with query and returns the accepted body. The
// body is closed on every path before get returns.
func (c *Client) get(ctx context.Context, query url.Values) ([]byte, error) {
	requestContext, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()

	requestURL := *c.endpoint
	requestURL.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: request", ErrUnavailable)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		// The transport error embeds the URL, and so the text: it is dropped.
		return nil, failure(ctx, "transport")
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumResponseBytes+1))
	if err != nil {
		return nil, failure(ctx, "read")
	}
	if len(body) > maximumResponseBytes {
		return nil, fmt.Errorf("%w: response too large", ErrUnavailable)
	}
	return body, nil
}

// failure prefers the caller's own context error, so cancellation and an
// earlier caller deadline stay distinguishable from this request's limit.
func failure(ctx context.Context, stage string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%w: %s", ErrUnavailable, stage)
}
