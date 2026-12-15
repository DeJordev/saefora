package osm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	overpassPath = "/api/interpreter"
	// OfficialOverpassEndpoint is the main public Overpass API instance.
	OfficialOverpassEndpoint = "https://overpass-api.de" + overpassPath

	// GaliciaInventoryQuery lists the hiking and foot route relations of the
	// Galicia area with their tags, preceded by the area and followed by the
	// final count that ParseInventory verifies.
	GaliciaInventoryQuery = `[out:json][timeout:180];
area["boundary"="administrative"]["admin_level"="4"]["name"="Galicia"]->.g;
.g out ids;
relation["type"="route"]["route"~"^(hiking|foot)$"](area.g)->.r;
.r out tags;
.r out count;`

	// inventoryTimeout leaves a margin over the query's 180 s server limit.
	inventoryTimeout      = 200 * time.Second
	maximumInventoryBytes = 8 << 20
)

// ErrInventoryUnavailable means the Overpass inventory could not be read: a
// rejected status, redirect, oversized body, or retryable failures beyond
// the retry bound. The caller's cancellation is returned as a context error.
var ErrInventoryUnavailable = errors.New("osm inventory unavailable")

// OverpassClient runs the pinned Galicia inventory query. A rate limit, a
// server error or a network failure is retried a bounded number of times.
type OverpassClient struct {
	endpoint       string
	httpClient     *http.Client
	requestTimeout time.Duration
	retryDelays    []time.Duration
}

// NewOverpassClient validates an HTTPS interpreter endpoint, or an HTTP one
// on a loopback test server, and sends requests through transport, or
// http.DefaultTransport when nil.
func NewOverpassClient(endpoint string, transport http.RoundTripper) (*OverpassClient, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || !isBareEndpoint(parsed, overpassPath) || !allowedScheme(parsed) {
		return nil, ErrInvalidEndpoint
	}
	return &OverpassClient{
		endpoint:       parsed.String(),
		httpClient:     newHTTPClient(transport),
		requestTimeout: inventoryTimeout,
		retryDelays:    []time.Duration{15 * time.Second, time.Minute},
	}, nil
}

// Inventory returns the raw response of GaliciaInventoryQuery for ParseInventory.
func (c *OverpassClient) Inventory(ctx context.Context) ([]byte, error) {
	form := url.Values{"data": {GaliciaInventoryQuery}}.Encode()
	policy := exchange{timeout: c.requestTimeout, limit: maximumInventoryBytes, classify: classifyOverpass,
		unavailable: ErrInventoryUnavailable}
	return retry(ctx, c.retryDelays, ErrInventoryUnavailable, func() ([]byte, error) {
		return policy.do(ctx, c.httpClient, func(ctx context.Context) (*http.Request, error) {
			request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form))
			if err == nil {
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				request.Header.Set("Accept", "application/json")
			}
			return request, err
		})
	})
}

func classifyOverpass(status int) error {
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		return retryableError{stage: "status " + strconv.Itoa(status)}
	default:
		return fmt.Errorf("%w: status %d", ErrInventoryUnavailable, status)
	}
}
