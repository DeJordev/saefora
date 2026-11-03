package contract_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const geographicNameResolutionPath = "/api/v1/geographic-name-resolutions"

func geographicNameResolutionRequest(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, geographicNameResolutionPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

const resolvedPopulationExample = `{"source":"cartociudad_population","id":"150780001","name":"San Martiño",
"kind":{"code":"population"},"municipality":"Ourense","province":"Ourense",
"coordinate":{"latitude":42.33,"longitude":-7.86}}`

const resolvedNGBEExample = `{"source":"ngbe","id":"0012","name":"Monte Pindo",
"kind":{"code":"ngbe","ngbeCode":"2.1.8"},"municipality":"Carnota","province":"A Coruña",
"coordinate":{"latitude":42.89,"longitude":-9.13}}`

// Eligibility belongs to confirmation, so a usable point outside Galicia and
// a result without optional metadata are both ordinary resolutions.
const resolvedExteriorPopulationExample = `{"source":"cartociudad_population","id":"330240001","name":"Oviedo",
"kind":{"code":"population"},"coordinate":{"latitude":43.36,"longitude":-5.85}}`

// Every agreed resolution outcome and refusal has a wire example the embedded
// contract accepts.
func TestGeographicNameResolutionExamplesSatisfyTheContract(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
	}{
		{name: "population", status: http.StatusOK, body: resolvedPopulationExample},
		{name: "NGBE feature", status: http.StatusOK, body: resolvedNGBEExample},
		{name: "exterior point without metadata", status: http.StatusOK, body: resolvedExteriorPopulationExample},
		{name: "invalid request", status: http.StatusBadRequest, body: `{"code":"invalid_request"}`},
		{name: "result unavailable", status: http.StatusNotFound, body: `{"code":"result_unavailable"}`},
		{name: "source unavailable", status: http.StatusServiceUnavailable, body: `{"code":"source_unavailable"}`},
		{name: "busy", status: http.StatusServiceUnavailable, body: `{"code":"busy"}`},
		{name: "generic error", status: http.StatusInternalServerError, body: `{"status":"error"}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if err := validateResponse(t, geographicNameResolutionRequest(""), testCase.status, contractualHeaders(), []byte(testCase.body)); err != nil {
				t.Fatalf("example does not satisfy the contract: %v\n%s", err, testCase.body)
			}
		})
	}
}

// Each mutation breaks one contractual rule of the resolution response, so a
// contract that accepted it would let that defect reach clients.
func TestMutatedGeographicNameResolutionResponsesFailValidation(t *testing.T) {
	withoutCacheControl := contractualHeaders()
	withoutCacheControl.Del("Cache-Control")
	const populationPoint = `,
"coordinate":{"latitude":42.33,"longitude":-7.86}`
	cases := []struct {
		name   string
		status int
		header http.Header
		body   string
	}{
		{name: "unknown source", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, "cartociudad_population", "cartociudad_address", 1)},
		{name: "unknown result field", status: http.StatusOK,
			body: strings.Replace(resolvedNGBEExample, `"name"`, `"rank":1,"name"`, 1)},
		{name: "unknown kind field", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, `"code":"population"`, `"code":"population","ngbeCode":"2.1.8"`, 1)},
		{name: "population without a point", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, populationPoint, "", 1)},
		{name: "population with a null point", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, `{"latitude":42.33,"longitude":-7.86}`, "null", 1)},
		{name: "NGBE feature without a point", status: http.StatusOK,
			body: strings.Replace(resolvedNGBEExample, `,
"coordinate":{"latitude":42.89,"longitude":-9.13}`, "", 1)},
		{name: "population with the NGBE kind", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, `{"code":"population"}`, `{"code":"ngbe","ngbeCode":"2.1.8"}`, 1)},
		{name: "NGBE feature with the population kind", status: http.StatusOK,
			body: strings.Replace(resolvedNGBEExample, `{"code":"ngbe","ngbeCode":"2.1.8"}`, `{"code":"population"}`, 1)},
		{name: "NGBE feature without its class code", status: http.StatusOK,
			body: strings.Replace(resolvedNGBEExample, `,"ngbeCode":"2.1.8"`, "", 1)},
		{name: "NGBE identifier of another source", status: http.StatusOK,
			body: strings.Replace(resolvedNGBEExample, `"0012"`, `"pop:12"`, 1)},
		{name: "population identifier of another shape", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, `"150780001"`, `"15 078"`, 1)},
		{name: "coordinate out of range", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, `"latitude":42.33`, `"latitude":90.5`, 1)},
		{name: "empty name", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, `"San Martiño"`, `""`, 1)},
		{name: "empty municipality", status: http.StatusOK,
			body: strings.Replace(resolvedPopulationExample, `"municipality":"Ourense"`, `"municipality":""`, 1)},
		{name: "missing Cache-Control", status: http.StatusOK, header: withoutCacheControl, body: resolvedPopulationExample},
		{name: "undocumented 422", status: http.StatusUnprocessableEntity, body: `{"code":"invalid_request"}`},
		{name: "not found with another code", status: http.StatusNotFound, body: `{"code":"not_found"}`},
		{name: "error code of another operation", status: http.StatusServiceUnavailable, body: `{"code":"eligibility_unavailable"}`},
		{name: "error echoing the identifier", status: http.StatusNotFound, body: `{"code":"result_unavailable","id":"0012"}`},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			header := testCase.header
			if header == nil {
				header = contractualHeaders()
			}
			if validateResponse(t, geographicNameResolutionRequest(""), testCase.status, header, []byte(testCase.body)) == nil {
				t.Fatalf("expected the mutated response to fail validation:\n%s", testCase.body)
			}
		})
	}
}

// Without resolution composition a valid selection reaches the operation and
// answers the generic error, which the contract documents for it.
func TestUnwiredGeographicNameResolutionAnswersTheGenericError(t *testing.T) {
	selections := map[string]string{
		"population":        `{"source":"cartociudad_population","id":"pop:15.078_0-1"}`,
		"NGBE leading zero": `{"source":"ngbe","id":"0012"}`,
	}
	for name, body := range selections {
		t.Run(name, func(t *testing.T) {
			response := serve(t, readyChecker{}, geographicNameResolutionRequest(body))

			if response.Code != http.StatusInternalServerError || response.Header().Get("Cache-Control") != "no-store" ||
				strings.TrimSpace(response.Body.String()) != `{"status":"error"}` {
				t.Fatalf("expected the generic 500, got %d %v %s", response.Code, response.Header(), response.Body)
			}
			if err := validateResponse(t, geographicNameResolutionRequest(""), response.Code, response.Header(), response.Body.Bytes()); err != nil {
				t.Fatalf("served response does not satisfy the contract: %v", err)
			}
		})
	}
}

// A selection the schema refuses never reaches the operation, and the served
// refusal is itself contractual and discloses nothing from the request.
func TestInvalidGeographicNameSelectionsAreRefusedByTheContract(t *testing.T) {
	cases := map[string]string{
		"null body":                 `null`,
		"array body":                `[]`,
		"missing source":            `{"id":"0012"}`,
		"missing id":                `{"source":"ngbe"}`,
		"null id":                   `{"source":"ngbe","id":null}`,
		"numeric id":                `{"source":"ngbe","id":12}`,
		"unknown source":            `{"source":"cartociudad_address","id":"0012"}`,
		"unknown field":             `{"source":"ngbe","id":"0012","name":"Sentinela"}`,
		"caller coordinate":         `{"source":"ngbe","id":"0012","coordinate":{"latitude":42.89,"longitude":-9.13}}`,
		"NGBE id with letters":      `{"source":"ngbe","id":"pop:12"}`,
		"NGBE id too long":          `{"source":"ngbe","id":"` + strings.Repeat("1", 21) + `"}`,
		"empty NGBE id":             `{"source":"ngbe","id":""}`,
		"population id with spaces": `{"source":"cartociudad_population","id":"Sentinela 12"}`,
		"population id too long":    `{"source":"cartociudad_population","id":"` + strings.Repeat("a", 65) + `"}`,
		"empty population id":       `{"source":"cartociudad_population","id":""}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			response := serve(t, readyChecker{}, geographicNameResolutionRequest(body))

			if response.Code != http.StatusBadRequest || strings.TrimSpace(response.Body.String()) != `{"code":"invalid_request"}` {
				t.Fatalf("expected the invalid_request refusal, got %d %s", response.Code, response.Body)
			}
			if err := validateResponse(t, geographicNameResolutionRequest(""), response.Code, response.Header(), response.Body.Bytes()); err != nil {
				t.Fatalf("served refusal does not satisfy the contract: %v", err)
			}
		})
	}
}
