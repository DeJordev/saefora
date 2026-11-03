package contract_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
