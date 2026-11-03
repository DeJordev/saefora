// Package ngbe reads official items of the Nomenclátor Geográfico Básico de
// España through the IGN OGC API Features collection. It sends only a
// validated numeric identifier to a fixed endpoint, keeps the provider's wire
// types private and returns errors that never contain the identifier, a URL
// or a provider body. Nothing here logs, retries or follows redirects.
package ngbe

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

	"github.com/DeJordev/saefora/internal/locationexperience"
)

const (
	itemsPath = "/collections/namedplace/items"
	// OfficialItemsEndpoint is the production NGBE items collection.
	OfficialItemsEndpoint = "https://api-features.ign.es" + itemsPath

	// userAgent is the fixed identity of every request; no visitor header
	// is ever forwarded.
	userAgent            = "saefora"
	requestTimeout       = 3 * time.Second
	maximumResponseBytes = 64 << 10
)

var (
	// ErrInvalidEndpoint means the configured endpoint is not a bare HTTPS
	// items URL, or an HTTP one on a loopback test server.
	ErrInvalidEndpoint = errors.New("invalid ngbe endpoint")
	// ErrUnavailable means one item request failed: transport, redirect,
	// status, size, decoding or the request's own time limit. The caller's
	// cancellation and deadline are returned as the context's errors instead.
	ErrUnavailable = errors.New("ngbe item unavailable")
	// ErrItemNotFound means the source has no item for the identifier. It
	// matches locationexperience.ErrSourceItemNotFound.
	ErrItemNotFound error = &sourceItemError{"ngbe item not found", locationexperience.ErrSourceItemNotFound}

	errRedirect = errors.New("redirect refused")
)

// Client issues bounded NGBE item requests.
type Client struct {
	endpoint   *url.URL
	httpClient *http.Client
	// requestTimeout bounds one request; tests shorten it.
	requestTimeout time.Duration
}

// NewClient validates endpoint and returns a client that sends every request
// through transport, or http.DefaultTransport when nil. Redirects are refused,
// so no request is added and no other destination is reached.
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
		!parsed.ForceQuery && parsed.Fragment == "" && parsed.Path == itemsPath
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

// get performs one bounded GET of the item id, already validated as numeric,
// and returns the accepted body. The body is closed on every path before get
// returns.
func (c *Client) get(ctx context.Context, id string) ([]byte, error) {
	requestContext, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()

	requestURL := c.endpoint.JoinPath(id)
	requestURL.RawQuery = "f=json"
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, requestURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: request", ErrUnavailable)
	}
	request.Header.Set("Accept", "application/geo+json")
	request.Header.Set("User-Agent", userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		// The transport error embeds the URL, and so the identifier: it is dropped.
		return nil, failure(ctx, "transport")
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNotFound {
		return nil, ErrItemNotFound
	}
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
