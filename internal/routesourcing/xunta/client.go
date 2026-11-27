package xunta

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	dataset0049 = "0049"
	portalBase  = "https://abertos.xunta.gal/catalogo/cultura-ocio-deporte/-/dataset/" + dataset0049 + "/"
	portalAlias = portalBase + "ruta-camino-ingles"
	downloadURL = portalAlias + "/001/descarga-directa-ficheiro.kmz"
	fileURL     = "https://www.caminodesantiago.gal/documents/17639/872309/CIN.kmz"

	maxPortalBytes = 1 << 20
	attemptTimeout = 15 * time.Second
	retryDelay     = time.Second
	maxRedirects   = 3
)

// Dataset0049URL is the canonical source page for this dataset.
const Dataset0049URL = portalBase + "ruta-del-camino-ingles"

var errRedirect = errors.New("Xunta redirect refused")

// Dataset contains verified provenance and stages for Xunta 0049. An
// identified stage can have a geometry error and still count as present.
// LastModified is zero when the distribution omits the header.
// PortalUpdatedOn represents the portal's calendar date in UTC.
type Dataset struct {
	Author          string
	License         string
	Character       string
	PortalUpdatedOn time.Time
	LastModified    time.Time
	Stages          []Stage
}

// Client fetches the Xunta 0049 portal and its KMZ distribution.
type Client struct {
	httpClient *http.Client
}

// NewClient uses transport for requests, or http.DefaultTransport when nil.
func NewClient(transport http.RoundTripper) *Client {
	return &Client{httpClient: &http.Client{Transport: transport, CheckRedirect: checkRedirect}}
}

// Fetch0049 accepts a snapshot only when the portal explicitly enumerates
// the same unique stage identities as the complete KMZ distribution.
func (c *Client) Fetch0049(ctx context.Context) (Dataset, error) {
	page, err := c.fetch(ctx, Dataset0049URL, maxPortalBytes)
	if err != nil {
		return Dataset{}, fmt.Errorf("read Xunta portal: %w", err)
	}
	metadata, inventory, err := readPortal(page.body)
	if err != nil {
		return Dataset{}, fmt.Errorf("read Xunta portal: %w", err)
	}
	file, err := c.fetch(ctx, downloadURL, maxKMZBytes)
	if err != nil {
		return Dataset{}, fmt.Errorf("download Xunta KMZ: %w", err)
	}
	metadata.LastModified, err = fileLastModified(file.headers.Values("Last-Modified"))
	if err != nil {
		return Dataset{}, err
	}
	metadata.Stages, err = ReadKMZ(file.body, dataset0049)
	if err != nil {
		return Dataset{}, err
	}
	if !matchesInventory(metadata.Stages, inventory) {
		return Dataset{}, errors.New("Xunta portal and KMZ stage inventories disagree")
	}
	return metadata, nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	// Check the entire destination so an official host cannot redirect the
	// client to a different dataset, service, port or protocol.
	if len(via) <= maxRedirects {
		target := req.URL.String()
		if via[0].URL.String() == Dataset0049URL && (target == Dataset0049URL || target == portalAlias) {
			return nil
		}
		if via[0].URL.String() == downloadURL && (target == downloadURL || target == fileURL) {
			return nil
		}
	}
	return errRedirect
}

func fileLastModified(values []string) (time.Time, error) {
	if len(values) == 0 {
		return time.Time{}, nil
	}
	if len(values) == 1 {
		if date, err := http.ParseTime(values[0]); err == nil {
			return date.UTC(), nil
		}
	}
	return time.Time{}, errors.New("invalid Xunta KMZ Last-Modified header")
}

type responseData struct {
	body    []byte
	headers http.Header
}

type transientFailure struct{ reason string }

func (e transientFailure) Error() string { return e.reason }

func (c *Client) fetch(ctx context.Context, target string, limit int64) (responseData, error) {
	data, err := c.attempt(ctx, target, limit)
	var retry transientFailure
	if !errors.As(err, &retry) {
		return data, err
	}
	timer := time.NewTimer(retryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return responseData{}, ctx.Err()
	case <-timer.C:
	}
	data, err = c.attempt(ctx, target, limit)
	if errors.As(err, &retry) {
		return responseData{}, fmt.Errorf("failed after two attempts: %w", retry)
	}
	return data, err
}

func (c *Client) attempt(ctx context.Context, target string, limit int64) (responseData, error) {
	attempt, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(attempt, http.MethodGet, target, nil)
	if err != nil {
		return responseData{}, fmt.Errorf("create Xunta request: %w", err)
	}
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("User-Agent", "saefora")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, errRedirect) {
			return responseData{}, errRedirect
		}
		return responseData{}, interrupted(ctx, "HTTP request did not complete")
	}
	defer resp.Body.Close()
	if err := checkStatus(resp.StatusCode); err != nil {
		return responseData{}, err
	}
	return readResponse(ctx, resp, limit, target == downloadURL)
}

func checkStatus(status int) error {
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusTooManyRequests || status >= http.StatusInternalServerError:
		return transientFailure{fmt.Sprintf("HTTP status %d", status)}
	default:
		return fmt.Errorf("unexpected HTTP status %d", status)
	}
}

func readResponse(ctx context.Context, resp *http.Response, limit int64, requireLength bool) (responseData, error) {
	if encoding := resp.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return responseData{}, errors.New("unexpected Xunta response encoding")
	}
	if resp.ContentLength > limit {
		return responseData{}, errors.New("Xunta response exceeds the size limit")
	}
	if requireLength && resp.ContentLength <= 0 {
		return responseData{}, errors.New("Xunta KMZ requires a positive Content-Length")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return responseData{}, interrupted(ctx, "HTTP body did not complete")
	}
	if int64(len(body)) > limit {
		return responseData{}, errors.New("Xunta response exceeds the size limit")
	}
	if resp.ContentLength >= 0 && resp.ContentLength != int64(len(body)) {
		return responseData{}, errors.New("Xunta response differs from Content-Length")
	}
	return responseData{body: body, headers: resp.Header}, nil
}

func interrupted(ctx context.Context, reason string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return transientFailure{reason}
}
