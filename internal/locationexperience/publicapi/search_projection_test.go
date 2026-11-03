package publicapi_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	"github.com/DeJordev/saefora/internal/locationexperience/publicapi"
)

// Sentinels that a refused projection must never name.
const (
	sentinelSearchID   = "4242424242"
	sentinelSearchName = "Sentinela Privada"
)

var searchResponseSchema = func() *openapi3.Schema {
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	document, err := loader.LoadFromFile("../../../api/openapi.yaml")
	if err != nil {
		panic(err)
	}
	return document.Components.Schemas["GeographicNameSearchResponse"].Value
}()

func population(id, name, municipality, province string) locationexperience.GeographicNameCandidate {
	return locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceCartoCiudadPopulation, ID: id, Name: name,
		Municipality: municipality, Province: province,
	}
}

func ngbeName(id, name, code string, latitude, longitude float64) locationexperience.GeographicNameCandidate {
	return locationexperience.GeographicNameCandidate{
		Source: locationexperience.SourceNGBE, ID: id, Name: name, NGBECode: code,
		Coordinate: &hiking.Coordinate{Latitude: latitude, Longitude: longitude},
	}
}

// encodeSearch projects result and returns its exact JSON after checking it
// against the source contract.
func encodeSearch(t *testing.T, result locationexperience.GeographicNameSearchResult) string {
	t.Helper()
	response, err := publicapi.SearchResponse(result)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var document any
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if err := searchResponseSchema.VisitJSON(document); err != nil {
		t.Fatalf("response violates the contract: %v\n%s", err, body)
	}
	return string(body)
}

func TestSearchResponseProjectsResultsInOrderWithExactlyTheirFields(t *testing.T) {
	diagnostics := locationexperience.SearchDiagnostics{Lookups: 7, LookupFailures: 3, JoinMismatches: 2}
	tests := map[string]struct {
		result locationexperience.GeographicNameSearchResult
		want   string
	}{
		"no matches": {
			result: locationexperience.GeographicNameSearchResult{},
			want:   `{"mayBeIncomplete":false,"results":[]}`,
		},
		"empty but possibly incomplete": {
			result: locationexperience.GeographicNameSearchResult{Candidates: []locationexperience.GeographicNameCandidate{},
				MayBeIncomplete: true, Diagnostics: diagnostics},
			want: `{"mayBeIncomplete":true,"results":[]}`,
		},
		"single population with its labels": {
			result: locationexperience.GeographicNameSearchResult{Candidates: []locationexperience.GeographicNameCandidate{
				population("pob:15.078", "San Martiño", "Santiago de Compostela", "A Coruña"),
			}},
			want: `{"mayBeIncomplete":false,"results":[{"id":"pob:15.078","kind":{"code":"population"},` +
				`"municipality":"Santiago de Compostela","name":"San Martiño","province":"A Coruña","source":"cartociudad_population"}]}`,
		},
		"mixed sources in source order with absent labels omitted": {
			result: locationexperience.GeographicNameSearchResult{Candidates: []locationexperience.GeographicNameCandidate{
				ngbeName("3001", "Monte Pindo", "2.1.8", 42.8825, -9.1314),
				population("pob-2", "Pindo", "", "A Coruña"),
				withLabels(ngbeName("12", "Pena", "4.1", 0, -7.5), "Carnota", ""),
			}, MayBeIncomplete: true, Diagnostics: diagnostics},
			want: `{"mayBeIncomplete":true,"results":[` +
				`{"coordinate":{"latitude":42.8825,"longitude":-9.1314},"id":"3001","kind":{"code":"ngbe","ngbeCode":"2.1.8"},"name":"Monte Pindo","source":"ngbe"},` +
				`{"id":"pob-2","kind":{"code":"population"},"name":"Pindo","province":"A Coruña","source":"cartociudad_population"},` +
				`{"coordinate":{"latitude":0,"longitude":-7.5},"id":"12","kind":{"code":"ngbe","ngbeCode":"4.1"},"municipality":"Carnota","name":"Pena","source":"ngbe"}]}`,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := encodeSearch(t, tc.result); got != tc.want {
				t.Fatalf("response = %s, want %s", got, tc.want)
			}
		})
	}
}

func withLabels(candidate locationexperience.GeographicNameCandidate, municipality, province string) locationexperience.GeographicNameCandidate {
	candidate.Municipality, candidate.Province = municipality, province
	return candidate
}

func TestSearchResponseKeepsTenResultsInOrder(t *testing.T) {
	candidates := make([]locationexperience.GeographicNameCandidate, 0, locationexperience.MaxGeographicNameResults)
	for i := range locationexperience.MaxGeographicNameResults {
		candidates = append(candidates, population(fmt.Sprintf("pob-%d", i), fmt.Sprintf("Lugar %d", i), "", ""))
	}
	body := encodeSearch(t, locationexperience.GeographicNameSearchResult{Candidates: candidates, MayBeIncomplete: true})

	var document struct {
		Results []struct {
			ID string `json:"id"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(body), &document); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(document.Results))
	for _, result := range document.Results {
		ids = append(ids, result.ID)
	}
	want := []string{"pob-0", "pob-1", "pob-2", "pob-3", "pob-4", "pob-5", "pob-6", "pob-7", "pob-8", "pob-9"}
	if !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
}

func TestSearchResponseOmitsPopulationPointsAndDiagnostics(t *testing.T) {
	body := encodeSearch(t, locationexperience.GeographicNameSearchResult{
		Candidates:  []locationexperience.GeographicNameCandidate{population("pob-1", "Lugar", "", "")},
		Diagnostics: locationexperience.SearchDiagnostics{Lookups: 987654, LookupFailures: 876543, JoinMismatches: 765432},
	})
	for _, forbidden := range []string{"coordinate", "latitude", "ngbeCode", "987654", "876543", "765432", "iagnostic", "ookup", "ismatch"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("response %s contains %q", body, forbidden)
		}
	}
}

func TestSearchResponseRefusesIncoherentResultsWithoutPartialPayload(t *testing.T) {
	valid := ngbeName(sentinelSearchID, sentinelSearchName, "2.1.8", 42.88, -8.54)
	ngbe := func(change func(*locationexperience.GeographicNameCandidate)) locationexperience.GeographicNameCandidate {
		candidate := valid
		point := *valid.Coordinate
		candidate.Coordinate = &point
		change(&candidate)
		return candidate
	}
	pop := func(change func(*locationexperience.GeographicNameCandidate)) locationexperience.GeographicNameCandidate {
		candidate := population("Sentinela.987654321", sentinelSearchName, "", "")
		change(&candidate)
		return candidate
	}
	at := func(latitude, longitude float64) func(*locationexperience.GeographicNameCandidate) {
		return func(c *locationexperience.GeographicNameCandidate) {
			c.Coordinate.Latitude, c.Coordinate.Longitude = latitude, longitude
		}
	}
	tests := map[string]locationexperience.GeographicNameCandidate{
		"unknown source":             pop(func(c *locationexperience.GeographicNameCandidate) { c.Source = "cartociudad_address" }),
		"empty source":               pop(func(c *locationexperience.GeographicNameCandidate) { c.Source = "" }),
		"empty population id":        pop(func(c *locationexperience.GeographicNameCandidate) { c.ID = "" }),
		"population id grammar":      pop(func(c *locationexperience.GeographicNameCandidate) { c.ID = "Sentinela 987654321" }),
		"population id too long":     pop(func(c *locationexperience.GeographicNameCandidate) { c.ID = strings.Repeat("S", 65) }),
		"non-digit ngbe id":          ngbe(func(c *locationexperience.GeographicNameCandidate) { c.ID = "pob-" + sentinelSearchID }),
		"ngbe id too long":           ngbe(func(c *locationexperience.GeographicNameCandidate) { c.ID = strings.Repeat("4", 21) }),
		"empty name":                 pop(func(c *locationexperience.GeographicNameCandidate) { c.Name = "" }),
		"invalid utf-8 name":         ngbe(func(c *locationexperience.GeographicNameCandidate) { c.Name = sentinelSearchName + "\xff" }),
		"invalid utf-8 municipality": pop(func(c *locationexperience.GeographicNameCandidate) { c.Municipality = "Sentinela\xc3" }),
		"invalid utf-8 province":     ngbe(func(c *locationexperience.GeographicNameCandidate) { c.Province = "\xedSentinela" }),
		"population with ngbe code":  pop(func(c *locationexperience.GeographicNameCandidate) { c.NGBECode = "2.1.8" }),
		"population with point": pop(func(c *locationexperience.GeographicNameCandidate) {
			c.Coordinate = &hiking.Coordinate{Latitude: 42.88, Longitude: -8.54}
		}),
		"ngbe without point":    ngbe(func(c *locationexperience.GeographicNameCandidate) { c.Coordinate = nil }),
		"ngbe without code":     ngbe(func(c *locationexperience.GeographicNameCandidate) { c.NGBECode = "" }),
		"excluded ngbe class":   ngbe(func(c *locationexperience.GeographicNameCandidate) { c.NGBECode = "3.1" }),
		"unknown ngbe class":    ngbe(func(c *locationexperience.GeographicNameCandidate) { c.NGBECode = "9.1" }),
		"malformed ngbe code":   ngbe(func(c *locationexperience.GeographicNameCandidate) { c.NGBECode = "2.1.08" }),
		"too deep ngbe code":    ngbe(func(c *locationexperience.GeographicNameCandidate) { c.NGBECode = "2.1.8.1" }),
		"NaN latitude":          ngbe(at(math.NaN(), -8.54)),
		"infinite longitude":    ngbe(at(42.88, math.Inf(-1))),
		"latitude out of range": ngbe(at(90.5, -8.54)),
		"longitude past 180":    ngbe(at(42.88, 180.1)),
		"0,0 placeholder":       ngbe(at(0, 0)),
	}
	for name, invalid := range tests {
		t.Run(name, func(t *testing.T) {
			result := locationexperience.GeographicNameSearchResult{
				Candidates: []locationexperience.GeographicNameCandidate{population("pob-1", "Lugar", "", ""), invalid},
			}
			assertSearchRefused(t, result)
		})
	}
}

func TestSearchResponseRefusesMoreThanTenResults(t *testing.T) {
	candidates := make([]locationexperience.GeographicNameCandidate, 0, locationexperience.MaxGeographicNameResults+1)
	for i := range locationexperience.MaxGeographicNameResults + 1 {
		candidates = append(candidates, population(fmt.Sprintf("pob-%d", i), "Lugar", "", ""))
	}
	assertSearchRefused(t, locationexperience.GeographicNameSearchResult{Candidates: candidates})
}

func assertSearchRefused(t *testing.T, result locationexperience.GeographicNameSearchResult) {
	t.Helper()
	response, err := publicapi.SearchResponse(result)
	if !errors.Is(err, publicapi.ErrSearchProjection) {
		t.Fatalf("error = %v, want ErrSearchProjection", err)
	}
	if response.Results != nil || response.MayBeIncomplete {
		t.Fatalf("refused projection returned a partial payload: %+v", response)
	}
	disclosed := fmt.Sprintf("%v %+v %#v", err, err, err)
	for _, sentinel := range []string{sentinelSearchID, "Sentinela", "42.88", "-8.54", "pob-1", "Lugar"} {
		if strings.Contains(disclosed, sentinel) {
			t.Fatalf("error %q discloses %q", disclosed, sentinel)
		}
	}
}

func TestSearchResponseNeitherChangesNorAliasesItsInput(t *testing.T) {
	candidates := []locationexperience.GeographicNameCandidate{
		population("pob-1", "Lugar", "Concello", "Lugo"),
		withLabels(ngbeName("3001", "Monte", "2.1.8", 42.88, -8.54), "Concello", "Ourense"),
	}
	before := slices.Clone(candidates)
	point := *candidates[1].Coordinate
	response, err := publicapi.SearchResponse(locationexperience.GeographicNameSearchResult{Candidates: candidates})
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !reflect.DeepEqual(candidates, before) || *candidates[1].Coordinate != point {
		t.Fatalf("projection changed its input: %+v", candidates)
	}

	candidates[0].Municipality, candidates[1].Province = "Changed", "Changed"
	candidates[1].Coordinate.Latitude = 1
	body, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if strings.Contains(string(body), "Changed") || !strings.Contains(string(body), `"latitude":42.88`) {
		t.Fatalf("response aliases its input: %s", body)
	}
}
