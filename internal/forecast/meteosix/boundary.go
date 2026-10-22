package meteosix

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

const (
	// maximumResponseBytes bounds one accepted provider body at 32 MiB.
	maximumResponseBytes = 32 << 20
	// featureCollectionType is the only envelope this boundary accepts as data.
	featureCollectionType = "FeatureCollection"
	// userAgent is the fixed identity of every MeteoSIX request; no caller's
	// or visitor's headers are ever forwarded.
	userAgent = "saefora"
)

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
	httpRequest.Header.Set("User-Agent", userAgent)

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
