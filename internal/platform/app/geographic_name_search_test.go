package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/DeJordev/saefora/internal/hiking"
	"github.com/DeJordev/saefora/internal/locationexperience"
	locationapi "github.com/DeJordev/saefora/internal/locationexperience/publicapi"
	"github.com/DeJordev/saefora/internal/locationexperience/search"
	"github.com/DeJordev/saefora/internal/locationexperience/searchlimit"
)

// provinceSource stands in for CartoCiudad: it answers each province from a
// fixed table and fails the provinces it lists, whatever the text.
type provinceSource struct {
	batches map[locationexperience.SearchProvince]locationexperience.CandidateBatch
	failing map[locationexperience.SearchProvince]error
}

func (s provinceSource) Candidates(_ context.Context, _ locationexperience.SearchText,
	province locationexperience.SearchProvince,
) (locationexperience.CandidateBatch, error) {
	if err := s.failing[province]; err != nil {
		return locationexperience.CandidateBatch{}, err
	}
	return s.batches[province], nil
}

// itemSource stands in for the NGBE: an identifier missing from it fails its
// lookup.
type itemSource map[string]locationexperience.NGBEItem

func (s itemSource) Item(_ context.Context, id string) (locationexperience.NGBEItem, error) {
	item, ok := s[id]
	if !ok {
		return locationexperience.NGBEItem{}, errors.New("ngbe item unavailable")
	}
	return item, nil
}

var (
	pindoPoint = hiking.Coordinate{Latitude: 42.8897094420001, Longitude: -9.11730965099991}
	// parajePoint carries the excluded-class candidate.
	parajePoint = hiking.Coordinate{Latitude: 42.4498907980001, Longitude: -8.22082496699994}
	// pindoNorthPoint lies about 11 m north of pindoPoint, beyond the join
	// tolerance.
	pindoNorthPoint = hiking.Coordinate{Latitude: 42.8898094420001, Longitude: -9.11730965099991}
)

func population(id string) locationexperience.SourceCandidate {
	return locationexperience.SourceCandidate{Source: locationexperience.SourceCartoCiudadPopulation, ID: id, Name: "Poboación " + id}
}

func ngbeName(id string, point hiking.Coordinate) locationexperience.SourceCandidate {
	return locationexperience.SourceCandidate{Source: locationexperience.SourceNGBE, ID: id, Name: "Candidato " + id, Point: &point}
}

func officialItem(id, code string, point hiking.Coordinate) locationexperience.NGBEItem {
	return locationexperience.NGBEItem{ID: id, Code: code, Name: "Oficial " + id, Point: point}
}

func batch(candidates ...locationexperience.SourceCandidate) locationexperience.CandidateBatch {
	return locationexperience.CandidateBatch{Candidates: candidates}
}

// composedSearchServer composes the transport, the optional app dispatch,
// the search adapter, the real Searcher and one shared limit around the
// given ports; the adapter and the transport log into logs.
func composedSearchServer(t *testing.T, logs *bytes.Buffer, candidates locationexperience.CandidateSource,
	items locationexperience.NGBEItemSource,
) http.Handler {
	t.Helper()
	searches := locationapi.NewSearchHandler(search.New(candidates, items), searchlimit.New(),
		slog.New(slog.NewTextHandler(logs, nil)))
	return searchServer(t, logs, WithGeographicNameSearch(searches))
}

// searchBody is the public 200 or 503 body reduced to what the outcomes
// distinguish.
type searchBody struct {
	Code            string `json:"code"`
	MayBeIncomplete bool   `json:"mayBeIncomplete"`
	Results         []struct {
		Source string `json:"source"`
		ID     string `json:"id"`
		Name   string `json:"name"`
	} `json:"results"`
}

func (b searchBody) ids() []string {
	ids := []string{}
	for _, result := range b.Results {
		ids = append(ids, result.ID)
	}
	return ids
}

// twelvePopulations gives every province three admissible populations and
// returns them with the identifiers of the first ten in province order.
func twelvePopulations() (map[locationexperience.SearchProvince]locationexperience.CandidateBatch, []string) {
	batches := map[locationexperience.SearchProvince]locationexperience.CandidateBatch{}
	var ids []string
	for i, province := range locationexperience.SearchProvinces() {
		for j := range 3 {
			id := fmt.Sprintf("1500%d000%d", i, j)
			batches[province] = locationexperience.CandidateBatch{Candidates: append(batches[province].Candidates, population(id))}
			ids = append(ids, id)
		}
	}
	return batches, ids[:locationexperience.MaxGeographicNameResults]
}

// searchAnswer is the expected public answer of one composed search.
type searchAnswer struct {
	status     int
	code       string
	ids        []string
	incomplete bool
	record     string
}

func assertSearchAnswer(t *testing.T, recorder *httptest.ResponseRecorder, logs string, want searchAnswer) {
	t.Helper()
	if recorder.Code != want.status || recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("got %d %v %q, want a no-store %d", recorder.Code, recorder.Header(), recorder.Body.String(), want.status)
	}
	var body searchBody
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	if want.code != "" && (body.Code != want.code || body.Results != nil) {
		t.Fatalf("body %q, want only code %q", recorder.Body.String(), want.code)
	}
	if want.code == "" && (!slices.Equal(body.ids(), want.ids) || body.MayBeIncomplete != want.incomplete) {
		t.Fatalf("results %v incomplete %t, want %v %t", body.ids(), body.MayBeIncomplete, want.ids, want.incomplete)
	}
	assertOneSearchRecord(t, logs, want.record)
}

// assertOneSearchRecord requires exactly one location.search record, equal
// to record but for its duration, and no transport failure.
func assertOneSearchRecord(t *testing.T, logs, record string) {
	t.Helper()
	if strings.Count(logs, "msg=location.search") != 1 || !strings.Contains(logs, record) ||
		strings.Contains(logs, "strict handler failure") {
		t.Fatalf("logs %q, want exactly the record %q", logs, record)
	}
}

// Every outcome the search distinguishes reaches the caller through the
// composed boundary, with one aggregate record of the search.
func TestComposedSearchAnswersEachOutcomeOverHTTP(t *testing.T) {
	sourceDown := errors.New("candidate source unavailable")
	allProvincesDown := map[locationexperience.SearchProvince]error{}
	for _, province := range locationexperience.SearchProvinces() {
		allProvincesDown[province] = sourceDown
	}
	manyPopulations, firstTen := twelvePopulations()

	cases := []struct {
		name       string
		candidates provinceSource
		items      itemSource
		want       searchAnswer
	}{
		{
			name: "no match", want: searchAnswer{status: http.StatusOK, ids: []string{},
				record: "level=INFO msg=location.search outcome=empty results=0 lookups=0 lookup_failures=0 join_mismatches=0"},
		},
		{
			name: "allowed and excluded classes",
			candidates: provinceSource{batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceACoruna: batch(ngbeName("55117", pindoPoint), ngbeName("131857", parajePoint))}},
			items: itemSource{
				"55117":  officialItem("55117", "4.1.1", pindoPoint),
				"131857": officialItem("131857", "3.1.1", parajePoint)},
			want: searchAnswer{status: http.StatusOK, ids: []string{"55117"},
				record: "level=INFO msg=location.search outcome=ok results=1 lookups=2 lookup_failures=0 join_mismatches=0"},
		},
		{
			name: "failed lookup",
			candidates: provinceSource{batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceACoruna: batch(ngbeName("55117", pindoPoint))}},
			want: searchAnswer{status: http.StatusServiceUnavailable, code: "source_unavailable",
				record: "level=WARN msg=location.search outcome=unavailable results=0 lookups=1 lookup_failures=1 join_mismatches=0"},
		},
		{
			name: "mismatched lookup",
			candidates: provinceSource{batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
				locationexperience.ProvinceACoruna: batch(ngbeName("55117", pindoPoint))}},
			items: itemSource{"55117": officialItem("55117", "4.1.1", pindoNorthPoint)},
			want: searchAnswer{status: http.StatusOK, ids: []string{}, incomplete: true,
				record: "level=INFO msg=location.search outcome=empty results=0 lookups=1 lookup_failures=0 join_mismatches=1"},
		},
		{
			name:       "more than ten admissible results",
			candidates: provinceSource{batches: manyPopulations},
			want: searchAnswer{status: http.StatusOK, ids: firstTen, incomplete: true,
				record: "level=INFO msg=location.search outcome=ok results=10 lookups=0 lookup_failures=0 join_mismatches=0"},
		},
		{
			name: "partial success",
			candidates: provinceSource{
				batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
					locationexperience.ProvinceACoruna: batch(population("150780001"), ngbeName("55117", pindoPoint)),
					locationexperience.ProvinceOurense: batch(population("1200004099"))},
				failing: map[locationexperience.SearchProvince]error{locationexperience.ProvinceLugo: sourceDown}},
			want: searchAnswer{status: http.StatusOK, ids: []string{"150780001", "1200004099"}, incomplete: true,
				record: "level=INFO msg=location.search outcome=ok results=2 lookups=1 lookup_failures=1 join_mismatches=0"},
		},
		{
			name:       "unavailable source",
			candidates: provinceSource{failing: allProvincesDown},
			want: searchAnswer{status: http.StatusServiceUnavailable, code: "source_unavailable",
				record: "level=WARN msg=location.search outcome=unavailable results=0 lookups=0 lookup_failures=0 join_mismatches=0"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var logs bytes.Buffer
			recorder := postSearch(composedSearchServer(t, &logs, testCase.candidates, testCase.items))
			assertSearchAnswer(t, recorder, logs.String(), testCase.want)
		})
	}
}

// An admitted NGBE result shows the official item's name, code and point,
// never the candidate's own name or point, and a population shows no point.
func TestComposedSearchProjectsOfficialNamesAndUnresolvedPopulations(t *testing.T) {
	candidate := ngbeName("55117", pindoPoint)
	candidate.Municipality, candidate.Province = "Carnota", "A Coruña"
	sources := provinceSource{batches: map[locationexperience.SearchProvince]locationexperience.CandidateBatch{
		locationexperience.ProvinceACoruna: batch(candidate, population("150780001"))}}
	var logs bytes.Buffer
	recorder := postSearch(composedSearchServer(t, &logs, sources,
		itemSource{"55117": officialItem("55117", "4.1.1", pindoPoint)}))

	want := `{"mayBeIncomplete":false,"results":[` +
		`{"coordinate":{"latitude":42.8897094420001,"longitude":-9.11730965099991},"id":"55117",` +
		`"kind":{"code":"ngbe","ngbeCode":"4.1.1"},"municipality":"Carnota","name":"Oficial 55117","province":"A Coruña","source":"ngbe"},` +
		`{"id":"150780001","kind":{"code":"population"},"name":"Poboación 150780001","source":"cartociudad_population"}]}`
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != want {
		t.Fatalf("got %d %s, want 200 %s", recorder.Code, recorder.Body.String(), want)
	}
}
