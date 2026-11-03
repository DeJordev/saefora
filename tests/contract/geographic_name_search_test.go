package contract_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
	"github.com/DeJordev/saefora/internal/platform/app"
	"github.com/DeJordev/saefora/internal/platform/httpserver"
)

const geographicNameSearchPath = "/api/v1/geographic-name-searches"

func geographicNameSearchRequest(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, geographicNameSearchPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

const populationResultExample = `{"source":"cartociudad_population","id":"150780001","name":"San Martiño",
"kind":{"code":"population"},"municipality":"Ourense","province":"Ourense"}`

const ngbeResultExample = `{"source":"ngbe","id":"1849158","name":"San Martiño",
"kind":{"code":"ngbe","ngbeCode":"2.1.8"},"municipality":"Ourense","province":"Ourense",
"coordinate":{"latitude":42.33,"longitude":-7.86}}`

// A population result reports only its identity and kind when the source
// supplied no municipality or province.
const barePopulationResultExample = `{"source":"cartociudad_population","id":"270280002","name":"Lugo","kind":{"code":"population"}}`

const bareNGBEResultExample = `{"source":"ngbe","id":"12","name":"Monte Pindo","kind":{"code":"ngbe","ngbeCode":"5"},
"coordinate":{"latitude":42.89,"longitude":-9.13}}`

func searchResponseExample(mayBeIncomplete bool, results ...string) string {
	flag := "false"
	if mayBeIncomplete {
		flag = "true"
	}
	return `{"results":[` + strings.Join(results, ",") + `],"mayBeIncomplete":` + flag + `}`
}

func repeatedResults(count int) []string {
	results := make([]string, count)
	for i := range results {
		results[i] = populationResultExample
	}
	return results
}

// Every agreed search outcome and refusal has a wire example the embedded
// contract accepts.
func TestGeographicNameSearchExamplesSatisfyTheContract(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "mixed results", status: http.StatusOK, body: searchResponseExample(true, populationResultExample, ngbeResultExample)},
		{name: "results without optional metadata", status: http.StatusOK,
			body: searchResponseExample(false, barePopulationResultExample, bareNGBEResultExample)},
		{name: "ten results", status: http.StatusOK, body: searchResponseExample(true, repeatedResults(10)...)},
		{name: "no matches", status: http.StatusOK, body: searchResponseExample(false)},
		{name: "empty but possibly incomplete", status: http.StatusOK, body: searchResponseExample(true)},
		{name: "invalid request", status: http.StatusBadRequest, body: `{"code":"invalid_request"}`},
		{name: "source unavailable", status: http.StatusServiceUnavailable, body: `{"code":"source_unavailable"}`},
		{name: "busy", status: http.StatusServiceUnavailable, body: `{"code":"busy"}`},
		{name: "generic error", status: http.StatusInternalServerError, body: `{"status":"error"}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if err := validateResponse(t, geographicNameSearchRequest(""), testCase.status, contractualHeaders(), []byte(testCase.body)); err != nil {
				t.Fatalf("example does not satisfy the contract: %v\n%s", err, testCase.body)
			}
		})
	}
}

// Each mutation breaks one contractual rule of the search response, so a
// contract that accepted it would let that defect reach clients.
func TestMutatedGeographicNameSearchResponsesFailValidation(t *testing.T) {
	withoutCacheControl := contractualHeaders()
	withoutCacheControl.Del("Cache-Control")
	cases := []struct {
		name   string
		status int
		header http.Header
		body   string
	}{
		{name: "unknown source", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(populationResultExample, "cartociudad_population", "cartociudad_address", 1))},
		{name: "unknown response field", status: http.StatusOK, body: `{"results":[],"mayBeIncomplete":false,"text":"San Martiño"}`},
		{name: "unknown result field", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(ngbeResultExample, `"name"`, `"rank":1,"name"`, 1))},
		{name: "unknown kind field", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(populationResultExample, `"code":"population"`, `"code":"population","ngbeCode":"2.1.8"`, 1))},
		{name: "population with a coordinate", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(populationResultExample, `"name"`, `"coordinate":{"latitude":0,"longitude":0},"name"`, 1))},
		{name: "population with the NGBE kind", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(populationResultExample, `{"code":"population"}`, `{"code":"ngbe","ngbeCode":"2.1.8"}`, 1))},
		{name: "NGBE result without a coordinate", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(ngbeResultExample, `,
"coordinate":{"latitude":42.33,"longitude":-7.86}`, "", 1))},
		{name: "NGBE result without its class code", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(ngbeResultExample, `,"ngbeCode":"2.1.8"`, "", 1))},
		{name: "NGBE result with the population kind", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(ngbeResultExample, `{"code":"ngbe","ngbeCode":"2.1.8"}`, `{"code":"population"}`, 1))},
		{name: "NGBE class code of another shape", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(ngbeResultExample, `"2.1.8"`, `"2.01.8"`, 1))},
		{name: "NGBE coordinate out of range", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(ngbeResultExample, `"latitude":42.33`, `"latitude":90.5`, 1))},
		{name: "empty name", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(populationResultExample, `"San Martiño"`, `""`, 1))},
		{name: "empty municipality", status: http.StatusOK,
			body: searchResponseExample(false, strings.Replace(populationResultExample, `"municipality":"Ourense"`, `"municipality":""`, 1))},
		{name: "eleven results", status: http.StatusOK, body: searchResponseExample(true, repeatedResults(11)...)},
		{name: "missing incompleteness", status: http.StatusOK, body: `{"results":[]}`},
		{name: "missing results", status: http.StatusOK, body: `{"mayBeIncomplete":false}`},
		{name: "null results", status: http.StatusOK, body: `{"results":null,"mayBeIncomplete":false}`},
		{name: "missing Cache-Control", status: http.StatusOK, header: withoutCacheControl, body: searchResponseExample(false)},
		{name: "undocumented 404", status: http.StatusNotFound, body: `{"code":"not_found"}`},
		{name: "undocumented 422", status: http.StatusUnprocessableEntity, body: `{"code":"invalid_request"}`},
		{name: "error code of another operation", status: http.StatusServiceUnavailable, body: `{"code":"eligibility_unavailable"}`},
		{name: "error echoing the text", status: http.StatusBadRequest, body: `{"code":"invalid_request","text":"San Martiño"}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			header := testCase.header
			if header == nil {
				header = contractualHeaders()
			}
			if validateResponse(t, geographicNameSearchRequest(""), testCase.status, header, []byte(testCase.body)) == nil {
				t.Fatalf("expected the mutated response to fail validation:\n%s", testCase.body)
			}
		})
	}
}

// Without search composition a valid search reaches the operation and answers
// the generic error, which the contract documents for it.
func TestUnwiredGeographicNameSearchAnswersTheGenericError(t *testing.T) {
	request := geographicNameSearchRequest(`{"text":"San Martiño"}`)
	response := serve(t, readyChecker{}, request)

	if response.Code != http.StatusInternalServerError || response.Header().Get("Cache-Control") != "no-store" ||
		strings.TrimSpace(response.Body.String()) != `{"status":"error"}` {
		t.Fatalf("expected the generic 500, got %d %v %s", response.Code, response.Header(), response.Body)
	}
	if err := validateResponse(t, geographicNameSearchRequest(""), response.Code, response.Header(), response.Body.Bytes()); err != nil {
		t.Fatalf("served response does not satisfy the contract: %v", err)
	}
}

// searchAnswer is a controlled search source answering every search alike.
type searchAnswer func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error)

func (a searchAnswer) Search(ctx context.Context, text locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
	return a(ctx, text)
}

func searchResult(mayBeIncomplete bool, candidates ...locationexperience.GeographicNameCandidate) searchAnswer {
	return func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
		return locationexperience.GeographicNameSearchResult{Candidates: candidates, MayBeIncomplete: mayBeIncomplete}, nil
	}
}

func searchFailure(err error) searchAnswer {
	return func(context.Context, locationexperience.SearchText) (locationexperience.GeographicNameSearchResult, error) {
		return locationexperience.GeographicNameSearchResult{}, err
	}
}

func populationCandidate() locationexperience.GeographicNameCandidate {
	return locationexperience.GeographicNameCandidate{Source: locationexperience.SourceCartoCiudadPopulation,
		ID: "150780001", Name: "San Martiño", Municipality: "Ourense", Province: "Ourense"}
}

func ngbeCandidate() locationexperience.GeographicNameCandidate {
	return locationexperience.GeographicNameCandidate{Source: locationexperience.SourceNGBE, ID: "12", Name: "Monte Pindo",
		NGBECode: "2.1.8", Coordinate: &hiking.Coordinate{Latitude: 42.89, Longitude: -9.13}}
}

func populationCandidates(count int) []locationexperience.GeographicNameCandidate {
	candidates := make([]locationexperience.GeographicNameCandidate, count)
	for i := range candidates {
		candidates[i] = populationCandidate()
	}
	return candidates
}

// serveSearch posts body through the real server composed by the public app
// constructor around the search adapter, searching through searcher within
// limit.
func serveSearch(t *testing.T, searcher locationapi.Searcher, limit searchlimit.Limit, body string) *httptest.ResponseRecorder {
	t.Helper()
	handler := app.NewHandler(readyChecker{}, nil, nil,
		app.WithGeographicNameSearch(locationapi.NewSearchHandler(searcher, limit, slog.New(slog.DiscardHandler))))
	server, err := httpserver.New("", handler, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("create server: %v", err)
	}
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, geographicNameSearchRequest(body))
	return response
}

// Every outcome the composed search adapter answers reaches the caller
// through the real router in a shape the contract accepts.
func TestServedGeographicNameSearchResponsesSatisfyTheContract(t *testing.T) {
	cases := []struct {
		name     string
		searcher searchAnswer
		busy     bool
		body     string
		status   int
		code     string
	}{
		{name: "no matches", searcher: searchResult(false), status: http.StatusOK},
		{name: "empty but possibly incomplete", searcher: searchResult(true), status: http.StatusOK},
		{name: "partial", searcher: searchResult(true, ngbeCandidate()), status: http.StatusOK},
		{name: "capped at ten", searcher: searchResult(true, populationCandidates(10)...), status: http.StatusOK},
		{name: "mixed", searcher: searchResult(false, populationCandidate(), ngbeCandidate()), status: http.StatusOK},
		{name: "invalid text", searcher: searchResult(false), body: `{"text":" a "}`,
			status: http.StatusBadRequest, code: "invalid_request"},
		{name: "source unavailable", searcher: searchFailure(locationexperience.ErrSearchUnavailable),
			status: http.StatusServiceUnavailable, code: "source_unavailable"},
		{name: "busy", searcher: searchResult(false), busy: true,
			status: http.StatusServiceUnavailable, code: "busy"},
		{name: "unexpected failure", searcher: searchFailure(errors.New("private cause")), status: http.StatusInternalServerError},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			limit := searchlimit.New()
			if testCase.busy {
				limit = searchlimit.Limit{} // admits nothing
			}
			body := testCase.body
			if body == "" {
				body = `{"text":"San Martiño"}`
			}
			response := serveSearch(t, testCase.searcher, limit, body)
			served := response.Body.Bytes()

			if response.Code != testCase.status || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("got %d %v %s, want %d with no-store", response.Code, response.Header(), served, testCase.status)
			}
			if testCase.code != "" && !strings.Contains(string(served), `"code":"`+testCase.code+`"`) {
				t.Fatalf("body = %s, want code %q", served, testCase.code)
			}
			if err := validateResponse(t, geographicNameSearchRequest(""), response.Code, response.Header(), served); err != nil {
				t.Fatalf("served response does not satisfy the contract: %v\n%s", err, served)
			}
			assertServedMutationsFailValidation(t, response)
		})
	}
}

// assertServedMutationsFailValidation proves the validation of a served
// response is sensitive to it: the same response stripped of no-store, or
// echoing the text in an undocumented field, fails the contract.
func assertServedMutationsFailValidation(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	served := response.Body.String()
	withoutCacheControl := response.Header().Clone()
	withoutCacheControl.Del("Cache-Control")
	if validateResponse(t, geographicNameSearchRequest(""), response.Code, withoutCacheControl, []byte(served)) == nil {
		t.Fatal("expected the served response without no-store to fail validation")
	}
	echoed := strings.Replace(served, "{", `{"text":"San Martiño",`, 1)
	if validateResponse(t, geographicNameSearchRequest(""), response.Code, response.Header(), []byte(echoed)) == nil {
		t.Fatalf("expected the served response with an echoed field to fail validation:\n%s", echoed)
	}
}
