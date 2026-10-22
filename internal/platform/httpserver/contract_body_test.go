package httpserver

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// bodyContract documents one POST whose JSON body the real request validator
// must read. It stands in for the public POST operations, which the embedded
// contract does not yet describe.
const bodyContract = `
openapi: 3.0.3
info:
  title: request body bound
  version: "1"
paths:
  /api/v1/bodies:
    post:
      operationId: PostBody
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              required: [padding]
              additionalProperties: false
              properties:
                padding:
                  type: string
      responses:
        "200":
          description: accepted
        "400":
          description: refused
`

const bodyPath = "/api/v1/bodies"

// bodySentinel marks request content that must never reach a log or response.
const bodySentinel = "private-body-sentinel"

func TestContractValidationAcceptsABodyOfExactlyTheBound(t *testing.T) {
	validator := newBodyContractValidator(t, silentLogger())

	served := false
	response := httptest.NewRecorder()
	validator.middleware(recordingHandler(&served)).ServeHTTP(
		response,
		newJSONRequest(bodyPath, strings.NewReader(paddedJSON(maxRequestBodyBytes))),
	)

	if !served {
		t.Fatalf("expected a valid body of %d bytes to reach the handler, got status %d", maxRequestBodyBytes, response.Code)
	}
}

// A body one byte past the bound is refused however its length is announced:
// exactly, not at all (streamed), or falsely as a small value.
func TestContractValidationRefusesABodyPastTheBound(t *testing.T) {
	body := paddedJSON(maxRequestBodyBytes + 1)
	cases := []struct {
		name          string
		reader        func() io.Reader
		contentLength int64
	}{
		{name: "announced length", reader: func() io.Reader { return strings.NewReader(body) }, contentLength: int64(len(body))},
		{name: "unknown length", reader: func() io.Reader { return io.MultiReader(strings.NewReader(body)) }, contentLength: -1},
		{name: "false length", reader: func() io.Reader { return strings.NewReader(body) }, contentLength: 16},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			validator := newBodyContractValidator(t, silentLogger())

			request := newJSONRequest(bodyPath, testCase.reader())
			request.ContentLength = testCase.contentLength
			served := httptest.NewRecorder()
			validator.middleware(refusedHandler(t)).ServeHTTP(served, request)

			assertInvalidRequest(t, served)
		})
	}
}

func TestContractValidationReadsAnEndlessBodyOnlyUpToTheBound(t *testing.T) {
	validator := newBodyContractValidator(t, silentLogger())

	body := &countingReader{}
	served := httptest.NewRecorder()
	validator.middleware(refusedHandler(t)).ServeHTTP(served, newJSONRequest(bodyPath, body))

	assertInvalidRequest(t, served)
	if body.read > maxRequestBodyBytes+1 {
		t.Fatalf("expected at most %d bytes read, got %d", maxRequestBodyBytes+1, body.read)
	}
}

func TestContractValidationLogsAnOversizeBodyOnceWithoutItsContent(t *testing.T) {
	var logs bytes.Buffer
	validator := newBodyContractValidator(t, slog.New(slog.NewJSONHandler(&logs, nil)))

	body := `{"padding":"` + strings.Repeat(bodySentinel, maxRequestBodyBytes/len(bodySentinel)+1) + `"}`
	served := httptest.NewRecorder()
	validator.middleware(refusedHandler(t)).ServeHTTP(served, newJSONRequest(bodyPath, strings.NewReader(body)))

	assertInvalidRequest(t, served)
	if strings.Count(logs.String(), "\n") != 1 || !strings.Contains(logs.String(), `"msg":"contract request validation failed"`) {
		t.Fatalf("expected one fixed refusal record, got %s", logs.String())
	}
	if strings.Contains(logs.String(), bodySentinel) || strings.Contains(served.Body.String(), bodySentinel) {
		t.Fatalf("refusal must not expose the body: log %s, response %s", logs.String(), served.Body.String())
	}
	if strings.Contains(logs.String(), "too large") {
		t.Fatalf("refusal must not expose the validation cause: %s", logs.String())
	}
}

// The middleware owns no undocumented request, so it must neither read nor
// bound an oversize body sent to one.
func TestContractValidationLeavesTheBodyOfAnUndocumentedRequestUnread(t *testing.T) {
	validator := newBodyContractValidator(t, silentLogger())

	body := &countingReader{}
	served := false
	response := httptest.NewRecorder()
	validator.middleware(recordingHandler(&served)).ServeHTTP(response, newJSONRequest("/api/v1/unknown", body))

	if !served {
		t.Fatal("expected an undocumented request to fall through to the next handler")
	}
	if response.Code != http.StatusOK {
		t.Fatalf("expected the middleware to write nothing, got status %d", response.Code)
	}
	if body.read != 0 {
		t.Fatalf("expected the middleware to read nothing, got %d bytes", body.read)
	}
}

// newBodyContractValidator builds a validator over bodyContract with the real
// request check, so the bound is observed by a validator that reads the body.
func newBodyContractValidator(t *testing.T, logger *slog.Logger) *contractValidator {
	t.Helper()

	document, err := openapi3.NewLoader().LoadFromData([]byte(bodyContract))
	if err != nil {
		t.Fatalf("load the body contract: %v", err)
	}
	if err := document.Validate(context.Background()); err != nil {
		t.Fatalf("validate the body contract: %v", err)
	}
	router, err := legacy.NewRouter(document)
	if err != nil {
		t.Fatalf("build the body contract router: %v", err)
	}
	return &contractValidator{router: router, logger: logger, validate: openapi3filter.ValidateRequest}
}

func newJSONRequest(path string, body io.Reader) *http.Request {
	request := httptest.NewRequest(http.MethodPost, path, body)
	request.Header.Set("Content-Type", "application/json")
	return request
}

// paddedJSON returns a body the contract accepts, padded to exactly size bytes.
func paddedJSON(size int) string {
	const prefix, suffix = `{"padding":"`, `"}`
	return prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
}

// countingReader is an endless body that records how many bytes were taken.
type countingReader struct {
	read int
}

func (c *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	c.read += len(p)
	return len(p), nil
}
