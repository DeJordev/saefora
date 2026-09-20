package meteosix

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	testEndpoint          = "https://provider.example" + numericPath
	testSolarEndpoint     = "https://provider.example" + solarPath
	validNumericEnvelope  = `{"type":"FeatureCollection","features":[]}`
	responseContentMarker = "unexposed-body-content"
)

// numericRequestForTest is the smallest valid request, used where a case
// exercises response handling rather than request construction.
func numericRequestForTest() NumericRequest {
	return NumericRequest{
		Points:    []Point{{Longitude: -8, Latitude: 42}},
		Variables: []Variable{"temperature"},
	}
}

// assertErrorChainExcludes fails when any element of the chain renders content
// the contract forbids. It never prints the forbidden value itself.
func assertErrorChainExcludes(t *testing.T, err error, forbidden ...string) {
	t.Helper()

	for current := err; current != nil; current = errors.Unwrap(current) {
		rendered := current.Error()
		for _, value := range forbidden {
			if strings.Contains(rendered, value) {
				t.Error("error chain disclosed forbidden provider or request content")
			}
		}
	}
}

// newEnvelopeClient serves one fixed body for the duration of the test. An
// empty contentType suppresses the header instead of letting the server sniff
// one.
func newEnvelopeClient(t *testing.T, body, contentType string) *Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if contentType == "" {
			writer.Header()["Content-Type"] = nil
		} else {
			writer.Header().Set("Content-Type", contentType)
		}
		if _, err := io.WriteString(writer, body); err != nil {
			t.Errorf("write body: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	client, err := NewClient(server.URL+numericPath, server.URL+solarPath, newTestHTTPClient(server.Client().Transport), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}

	return client
}

// stubbedBody reports whether the client closed it and can fail a read on
// demand, which no httptest server can reproduce.
type stubbedBody struct {
	reader  io.Reader
	readErr error
	closed  atomic.Bool
}

func (b *stubbedBody) Read(buffer []byte) (int, error) {
	if b.readErr != nil {
		return 0, b.readErr
	}

	return b.reader.Read(buffer)
}

func (b *stubbedBody) Close() error {
	b.closed.Store(true)

	return nil
}

func newStubbedBody(body []byte) *stubbedBody {
	return &stubbedBody{reader: bytes.NewReader(body)}
}

// newStubbedClient answers every request with one fixed response so a case can
// describe a body or status the standard server cannot produce. Its wait is
// stubbed so a case exercising a retryable status never sleeps the real
// clock; every attempt still receives the same fixed response.
func newStubbedClient(t *testing.T, status int, body *stubbedBody) *Client {
	t.Helper()

	client, err := NewClient(testEndpoint, testSolarEndpoint, newTestHTTPClient(roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: body}, nil
	})), apiKeyForTest())
	if err != nil {
		t.Fatalf("construct client: %v", err)
	}
	client.sleep = noWaitSleep

	return client
}

// envelopeOfExactSize builds a structurally valid numeric envelope of exactly
// size bytes, padded with a marker that no diagnostic may echo.
func envelopeOfExactSize(t *testing.T, size int) []byte {
	t.Helper()

	const prefix = `{"type":"FeatureCollection","features":[],"padding":"`
	const suffix = `"}`
	paddingSize := size - len(prefix) - len(suffix)
	if paddingSize < 0 {
		t.Fatalf("size %d cannot hold a valid envelope", size)
	}

	padding := bytes.Repeat([]byte(responseContentMarker), 1+paddingSize/len(responseContentMarker))
	body := make([]byte, 0, size)
	body = append(body, prefix...)
	body = append(body, padding[:paddingSize]...)

	return append(body, suffix...)
}

func TestNumericClientValidatesResponseEnvelope(t *testing.T) {
	testCases := []struct {
		name        string
		body        string
		contentType string
		wantKind    ErrorKind
	}{
		{name: "valid data envelope", body: validNumericEnvelope, contentType: "application/json"},
		{name: "surrounding whitespace is preserved", body: "  \n" + validNumericEnvelope + "\n  ", contentType: "application/json"},
		{name: "unknown top-level fields are allowed", body: `{"type":"FeatureCollection","features":[],"units":{"temperature":"degC"}}`, contentType: "application/json"},
		{name: "misleading content type does not override valid bytes", body: validNumericEnvelope, contentType: "text/html"},
		{name: "missing content type does not override valid bytes", body: validNumericEnvelope},
		{name: "empty body", contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "whitespace-only body", body: "   \n", contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "malformed json", body: `{"type":"FeatureCollection","features":`, contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "trailing content after the envelope", body: validNumericEnvelope + " oops", contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "json array instead of an envelope", body: `[]`, contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "json null instead of an envelope", body: `null`, contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "missing type", body: `{"features":[]}`, contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "wrong type", body: `{"type":"Feature","features":[]}`, contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "missing features", body: `{"type":"FeatureCollection"}`, contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "features is not an array", body: `{"type":"FeatureCollection","features":{}}`, contentType: "application/json", wantKind: ErrorInvalidResponse},
		{name: "features is null", body: `{"type":"FeatureCollection","features":null}`, contentType: "application/json", wantKind: ErrorInvalidResponse},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			batches, err := newEnvelopeClient(t, testCase.body, testCase.contentType).
				FetchNumeric(context.Background(), numericRequestForTest())
			if testCase.wantKind != "" {
				assertNumericErrorKind(t, err, testCase.wantKind)
				if batches != nil {
					t.Error("expected no batch alongside a rejected envelope")
				}

				return
			}

			if err != nil {
				t.Fatalf("fetch numeric forecast: %v", err)
			}
			if len(batches) != 1 {
				t.Fatalf("expected one batch, got %d", len(batches))
			}
			if string(batches[0].RawResponse) != testCase.body {
				t.Error("accepted body was not returned byte for byte")
			}
		})
	}
}

func TestNumericClientClassifiesProviderException(t *testing.T) {
	providerDetail := strings.Join([]string{"provider", "exception", "detail"}, "-")
	globalException := fmt.Sprintf(`{"exception":{"code":"AuthError","message":%q}}`, providerDetail)
	localizedException := fmt.Sprintf(
		`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"exception":{"code":"NoData","message":%q}}}]}`,
		providerDetail,
	)

	testCases := []struct {
		name     string
		body     string
		wantKind ErrorKind
	}{
		{name: "documented global exception", body: globalException, wantKind: ErrorProviderException},
		{
			name:     "global exception takes precedence over a data envelope",
			body:     fmt.Sprintf(`{"type":"FeatureCollection","features":[],"exception":{"code":"AuthError","message":%q}}`, providerDetail),
			wantKind: ErrorProviderException,
		},
		{name: "localized feature exception remains data", body: localizedException},
		{name: "null exception is not a documented exception", body: `{"type":"FeatureCollection","features":[],"exception":null}`},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			batches, err := newEnvelopeClient(t, testCase.body, "application/json").
				FetchNumeric(context.Background(), numericRequestForTest())
			if testCase.wantKind != "" {
				assertNumericErrorKind(t, err, testCase.wantKind)
				assertErrorChainExcludes(t, err, providerDetail, "AuthError", "exception\":")
				if batches != nil {
					t.Error("expected no batch alongside a provider exception")
				}

				return
			}

			if err != nil {
				t.Fatalf("fetch numeric forecast: %v", err)
			}
			if len(batches) != 1 || string(batches[0].RawResponse) != testCase.body {
				t.Error("a successful body carrying a localized exception was not returned intact")
			}
		})
	}
}

func TestNumericClientBoundsResponseBody(t *testing.T) {
	t.Run("accepts exactly the maximum size", func(t *testing.T) {
		body := envelopeOfExactSize(t, maximumResponseBytes)

		batches, err := newStubbedClient(t, http.StatusOK, newStubbedBody(body)).
			FetchNumeric(context.Background(), numericRequestForTest())
		if err != nil {
			t.Fatalf("fetch numeric forecast: %v", err)
		}
		if len(batches) != 1 {
			t.Fatalf("expected one batch, got %d", len(batches))
		}
		if !bytes.Equal(batches[0].RawResponse, body) {
			t.Error("a body of exactly the maximum size was not returned intact")
		}
	})

	t.Run("rejects one byte beyond the maximum", func(t *testing.T) {
		body := envelopeOfExactSize(t, maximumResponseBytes+1)

		batches, err := newStubbedClient(t, http.StatusOK, newStubbedBody(body)).
			FetchNumeric(context.Background(), numericRequestForTest())
		assertNumericErrorKind(t, err, ErrorResponseTooLarge)
		assertErrorChainExcludes(t, err, responseContentMarker, "FeatureCollection")
		if batches != nil {
			t.Error("expected no batch alongside an oversized body")
		}
	})

	t.Run("reports an unreadable body safely", func(t *testing.T) {
		readFailure := fmt.Errorf("read failed for %s carrying %s", testEndpoint, responseContentMarker)

		batches, err := newStubbedClient(t, http.StatusOK, &stubbedBody{readErr: readFailure}).
			FetchNumeric(context.Background(), numericRequestForTest())
		assertNumericErrorKind(t, err, ErrorResponseRead)
		assertErrorChainExcludes(t, err, responseContentMarker, testEndpoint, apiKeyForTest().Reveal())
		if batches != nil {
			t.Error("expected no batch alongside an unreadable body")
		}
	})
}

func TestNumericClientClosesResponseBody(t *testing.T) {
	oversized := bytes.Repeat([]byte("x"), maximumResponseBytes+1)

	testCases := []struct {
		name     string
		status   int
		body     []byte
		readErr  error
		wantKind ErrorKind
	}{
		{name: "success", status: http.StatusOK, body: []byte(validNumericEnvelope)},
		{name: "non-2xx status", status: http.StatusUnauthorized, body: []byte(validNumericEnvelope), wantKind: ErrorHTTPStatus},
		{name: "oversized body", status: http.StatusOK, body: oversized, wantKind: ErrorResponseTooLarge},
		{name: "invalid json", status: http.StatusOK, body: []byte(`{"type":`), wantKind: ErrorInvalidResponse},
		{name: "empty body", status: http.StatusOK, wantKind: ErrorInvalidResponse},
		{name: "provider exception", status: http.StatusOK, body: []byte(`{"exception":{"code":"AuthError","message":"denied"}}`), wantKind: ErrorProviderException},
		{name: "read failure", status: http.StatusOK, readErr: errors.New("read failed"), wantKind: ErrorResponseRead},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			body := &stubbedBody{reader: bytes.NewReader(testCase.body), readErr: testCase.readErr}

			_, err := newStubbedClient(t, testCase.status, body).
				FetchNumeric(context.Background(), numericRequestForTest())
			if testCase.wantKind == "" {
				if err != nil {
					t.Fatalf("fetch numeric forecast: %v", err)
				}
			} else {
				assertNumericErrorKind(t, err, testCase.wantKind)
			}
			if !body.closed.Load() {
				t.Error("the client returned without closing the response body")
			}
		})
	}
}
