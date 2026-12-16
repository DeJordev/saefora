package xunta

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

const (
	maxPortalBytes = 1 << 20
	attemptTimeout = 15 * time.Second
	retryDelay     = time.Second
	maxRedirects   = 3
)

var (
	errRedirect = errors.New("Xunta redirect refused")
	// ErrUnknownDataset identifies a code outside the admitted datasets.
	ErrUnknownDataset = errors.New("unknown Xunta dataset")
)

// Dataset contains verified provenance and stages for one Xunta dataset. An
// identified stage can have a geometry error and still count as present.
// LastModified is zero when the distribution omits the header.
// PortalUpdatedOn represents the portal's calendar date in UTC.
// InventoryVerified is true only when the portal explicitly enumerates the
// same unique stage identities as the complete KMZ distribution; Absent then
// lists the known identities that this verified inventory omits.
type Dataset struct {
	URL               string
	Author            string
	License           string
	Character         string
	PortalUpdatedOn   time.Time
	LastModified      time.Time
	Stages            []Stage
	InventoryVerified bool
	Absent            []syncedroute.Identity
}

// Client fetches the Xunta portal page of a dataset and its KMZ distribution.
type Client struct {
	httpClient *http.Client
}

// NewClient uses transport for requests, or http.DefaultTransport when nil.
func NewClient(transport http.RoundTripper) *Client {
	return &Client{httpClient: &http.Client{Transport: transport, CheckRedirect: checkRedirect}}
}

// Fetch reads one admitted dataset. A portal description that does not
// enumerate the stages in a recognized form leaves the inventory unverified;
// a recognized enumeration that disagrees with the KMZ fails the capture.
// A stage whose length lacks a pinned official figure or falls outside
// 85 %–115 % of it loses its track.
func (c *Client) Fetch(ctx context.Context, code string) (Dataset, error) {
	src, ok := sources[code]
	if !ok {
		return Dataset{}, ErrUnknownDataset
	}
	page, err := c.fetch(ctx, src.page, maxPortalBytes, false)
	if err != nil {
		return Dataset{}, fmt.Errorf("read Xunta portal: %w", err)
	}
	metadata, paragraphs, err := readPortal(page.body)
	if err != nil {
		return Dataset{}, fmt.Errorf("read Xunta portal: %w", err)
	}
	file, err := c.fetch(ctx, src.download, maxKMZBytes, true)
	if err != nil {
		return Dataset{}, fmt.Errorf("download Xunta KMZ: %w", err)
	}
	metadata.LastModified, err = fileLastModified(file.headers.Values("Last-Modified"))
	if err != nil {
		return Dataset{}, err
	}
	stages, err := ReadKMZ(file.body, code)
	if err != nil {
		return Dataset{}, err
	}
	metadata.URL, metadata.Stages = src.page, verifyLengths(stages)
	codes, recognized := src.inventory(paragraphs)
	if recognized && !matchesInventory(stages, code, codes) {
		return Dataset{}, errors.New("Xunta portal and KMZ stage inventories disagree")
	}
	if recognized {
		metadata.InventoryVerified = true
		metadata.Absent = absentStages(code, src.reference, codes)
	}
	return metadata, nil
}

func absentStages(dataset string, reference, present []string) []syncedroute.Identity {
	var absent []syncedroute.Identity
	for _, code := range reference {
		if !slices.Contains(present, code) {
			absent = append(absent, syncedroute.Identity{Provider: syncedroute.ProviderXunta, Key: dataset + "/" + code})
		}
	}
	return absent
}

// checkRedirect accepts only the pinned destinations of the dataset whose
// page or download started the chain. Checking the entire destination keeps
// an official host from sending the client to a different dataset, service,
// port or protocol.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects {
		return errRedirect
	}
	start, target := via[0].URL.String(), req.URL.String()
	for _, src := range sources {
		switch start {
		case src.page:
			if target == src.page || target == src.pageAlias && src.pageAlias != "" {
				return nil
			}
		case src.download:
			if target == src.download || target == src.file {
				return nil
			}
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

func (c *Client) fetch(ctx context.Context, target string, limit int64, requireLength bool) (responseData, error) {
	data, err := c.attempt(ctx, target, limit, requireLength)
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
	data, err = c.attempt(ctx, target, limit, requireLength)
	if errors.As(err, &retry) {
		return responseData{}, fmt.Errorf("failed after two attempts: %w", retry)
	}
	return data, err
}

func (c *Client) attempt(ctx context.Context, target string, limit int64, requireLength bool) (responseData, error) {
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
	return readResponse(ctx, resp, limit, requireLength)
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
