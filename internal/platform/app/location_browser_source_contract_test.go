//go:build integration

package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/locationexperience"
)

// smokeContractBaseline is a fixed owner baseline: Sunday 2026-11-15 11:20
// in Madrid, so the selected day is Tuesday 2026-11-17.
var smokeContractBaseline = time.Date(2026, time.November, 15, 10, 20, 0, 0, time.UTC)

func getSmokeSource(t *testing.T, endpoint string, query url.Values) (int, string) {
	t.Helper()
	response, err := http.Get(endpoint + "?" + query.Encode())
	if err != nil {
		t.Fatalf("request source: %v", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read source answer: %v", err)
	}
	return response.StatusCode, string(body)
}

// numericQuery is the shape production sends for one point.
func numericQuery(key string, cell smokeCell) url.Values {
	return url.Values{"API_KEY": {key}, "coords": {coordsOf(cell)}}
}

func solarQuery(cell smokeCell) url.Values {
	return url.Values{"API_KEY": {smokeForecastKey}, "coords": {coordsOf(cell)},
		"startTime": {"2026-11-15T00:00:00"}, "endTime": {"2026-11-18T00:00:00"}}
}

func coordsOf(cell smokeCell) string {
	return strconv.FormatFloat(cell.centre.Longitude, 'g', -1, 64) + "," + strconv.FormatFloat(cell.centre.Latitude, 'g', -1, 64)
}

func TestLocationExperienceBrowserSourceCountsEachOwnedCellSeparately(t *testing.T) {
	schedule := newSmokeSchedule(smokeContractBaseline)
	source := newSmokeWeatherSource(t, schedule)
	coordinate, named := smokeCoordinateCase.cell, smokeNamedCase.cell

	for range 2 {
		if status, _ := getSmokeSource(t, source.numericURL(), numericQuery(smokeForecastKey, coordinate)); status != http.StatusOK {
			t.Fatalf("numeric status = %d, want 200", status)
		}
	}
	if status, _ := getSmokeSource(t, source.solarURL(), solarQuery(named)); status != http.StatusOK {
		t.Fatalf("solar status = %d, want 200", status)
	}

	if got, want := source.counts(coordinate), (smokeWeatherCount{Numeric: 2}); got != want {
		t.Errorf("coordinate cell counts = %+v, want %+v", got, want)
	}
	if got, want := source.counts(named), (smokeWeatherCount{Solar: 1}); got != want {
		t.Errorf("named cell counts = %+v, want %+v", got, want)
	}
	if got := source.unexpectedRequests(); got != 0 {
		t.Errorf("unexpected requests = %d, want 0", got)
	}
}

func TestLocationExperienceBrowserSourceRejectsUnknownRequests(t *testing.T) {
	source := newSmokeWeatherSource(t, newSmokeSchedule(smokeContractBaseline))
	offGrid := smokeCoordinateCase.cell
	offGrid.centre = smokeCoordinateCase.selected
	cases := []struct {
		name     string
		endpoint string
		query    url.Values
	}{
		{"wrong key", source.numericURL(), numericQuery("another-key", smokeCoordinateCase.cell)},
		{"unowned point", source.numericURL(), numericQuery(smokeForecastKey, offGrid)},
		{"malformed point", source.numericURL(), url.Values{"API_KEY": {smokeForecastKey}, "coords": {"-8.0"}}},
		{"search text sent to weather", source.numericURL(), url.Values{"API_KEY": {smokeForecastKey}, "coords": {coordsOf(smokeCoordinateCase.cell)}, "q": {smokeSearchText}}},
		{"unknown operation", source.server.URL + "/apiv5/getTidesInfo", numericQuery(smokeForecastKey, smokeCoordinateCase.cell)},
	}
	for index, test := range cases {
		status, body := getSmokeSource(t, test.endpoint, test.query)
		if status < http.StatusBadRequest || body != "" {
			t.Errorf("%s: status %d body %q, want an empty client error", test.name, status, body)
		}
		if got := source.unexpectedRequests(); got != index+1 {
			t.Errorf("%s: unexpected = %d, want %d", test.name, got, index+1)
		}
	}
	if got := source.counts(smokeCoordinateCase.cell); got != (smokeWeatherCount{}) {
		t.Errorf("owned counts = %+v, want none after unknown requests", got)
	}
}

func TestLocationExperienceBrowserSourceFailureIsBoundedAndRestorable(t *testing.T) {
	source := newSmokeWeatherSource(t, newSmokeSchedule(smokeContractBaseline))
	cell, other := smokeCoordinateCase.cell, smokeNamedCase.cell
	source.armFailure(cell, 1)

	if status, body := getSmokeSource(t, source.numericURL(), numericQuery(smokeForecastKey, other)); status != http.StatusOK || body == "" {
		t.Fatalf("other cell status = %d, want 200 while one cell is armed", status)
	}
	if status, body := getSmokeSource(t, source.numericURL(), numericQuery(smokeForecastKey, cell)); status != http.StatusServiceUnavailable || body != "" {
		t.Fatalf("armed status %d body %q, want an empty 503", status, body)
	}
	if status, _ := getSmokeSource(t, source.numericURL(), numericQuery(smokeForecastKey, cell)); status != http.StatusServiceUnavailable {
		t.Fatalf("over-limit status = %d, want 503 while still armed", status)
	}
	if got := source.unexpectedRequests(); got != 1 {
		t.Errorf("unexpected = %d, want the over-limit failure counted", got)
	}
	if served := source.restore(cell); served != 2 {
		t.Errorf("restore reported %d failures, want 2", served)
	}
	if status, _ := getSmokeSource(t, source.numericURL(), numericQuery(smokeForecastKey, cell)); status != http.StatusOK {
		t.Fatalf("restored status = %d, want 200", status)
	}
	if got, want := source.counts(cell), (smokeWeatherCount{Numeric: 3, Failed: 2}); got != want {
		t.Errorf("counts = %+v, want %+v", got, want)
	}
}

func TestLocationExperienceBrowserSourceServesTheScheduleHourly(t *testing.T) {
	schedule := newSmokeSchedule(smokeContractBaseline)
	source := newSmokeWeatherSource(t, schedule)
	status, body := getSmokeSource(t, source.numericURL(), numericQuery(smokeForecastKey, smokeCoordinateCase.cell))
	if status != http.StatusOK {
		t.Fatalf("numeric status = %d", status)
	}
	values := decodeSmokeNumeric(t, body)
	first, last := schedule.modelRun, schedule.horizonEnd
	if got, want := len(values.instants), int(last.Sub(first)/time.Hour)+1; got != want {
		t.Fatalf("instants = %d, want %d hourly from the run to the horizon", got, want)
	}
	if !values.instants[0].Equal(first) || !values.instants[len(values.instants)-1].Equal(last) {
		t.Errorf("instants span %s..%s, want %s..%s", values.instants[0], values.instants[len(values.instants)-1], first, last)
	}
	if got := values.precipitation[schedule.rainInstant()]; got != smokeRainMillimetres {
		t.Errorf("rain at %s = %v, want %v", schedule.rainInstant(), got, smokeRainMillimetres)
	}
	if got := values.wind[schedule.windInstant()]; got != smokeGustKilometresPerHour {
		t.Errorf("wind at %s = %v, want %v", schedule.windInstant(), got, smokeGustKilometresPerHour)
	}
	for _, effective := range values.effective {
		if !smokeCoordinateCase.cell.hasEffectivePoint(effective) {
			t.Errorf("effective point %+v is not an anchor of the requested cell", effective)
		}
	}
}

// smokeNames composes production search and resolution over a smoke name source.
func smokeNames(t *testing.T) (*smokeNameSource, geographicNames) {
	t.Helper()
	source := newSmokeNameSource()
	names, err := newGeographicNames(source.provider())
	if err != nil {
		t.Fatalf("compose names: %v", err)
	}
	t.Cleanup(names.Close)
	return source, names
}

func TestLocationExperienceBrowserSourceNamesAdmitTheReviewedResults(t *testing.T) {
	source, names := smokeNames(t)
	text, err := locationexperience.ParseSearchText(smokeSearchText)
	if err != nil {
		t.Fatalf("search text: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	found, err := names.searcher.Search(ctx, text)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	var shown []string
	for _, candidate := range found.Candidates {
		shown = append(shown, string(candidate.Source)+":"+candidate.ID+":"+candidate.Name)
	}
	if got, want := shown, smokeExpectedSearchResults; !slices.Equal(got, want) || found.MayBeIncomplete {
		t.Fatalf("results = %q (incomplete %v), want %q complete", got, found.MayBeIncomplete, want)
	}
	if counts := source.counts(); counts.unexpected != 0 || counts.candidates != 4 {
		t.Errorf("name counts = %+v, want 4 province searches and nothing unexpected", counts)
	}
}

func TestLocationExperienceBrowserSourceNamesResolveTheNonFirstNGBEResult(t *testing.T) {
	source, names := smokeNames(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	resolved, err := names.resolver.Resolve(ctx, locationexperience.GeographicNameSelection{
		Source: locationexperience.SourceNGBE, ID: smokeNamedSelection.id})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	want := smokeNamedCase.selected
	if resolved.Name != smokeNamedSelection.name || resolved.Coordinate.Latitude != want.Latitude || resolved.Coordinate.Longitude != want.Longitude {
		t.Errorf("resolved %+v, want %q at %+v", resolved, smokeNamedSelection.name, want)
	}
	if counts := source.counts(); counts.unexpected != 0 || counts.candidates != 0 || counts.items[smokeNamedSelection.id] != 1 {
		t.Errorf("name counts = %+v, want one selected item read and nothing else", counts)
	}
}

func TestLocationExperienceBrowserSourceNamesRejectUnknownRequests(t *testing.T) {
	source := newSmokeNameSource()
	for _, target := range []string{
		"https://www.cartociudad.es/geocoder/api/geocoder/candidates?q=Another+text&provincia_filter=Lugo",
		"https://api-features.ign.es/collections/namedplace/items/123",
		"https://api-features.ign.es/collections/other/items/" + smokeNamedSelection.id,
	} {
		request, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		response, err := source.upstream.RoundTrip(request)
		if err != nil || response.StatusCode != http.StatusNotFound {
			t.Errorf("%s answered %v, %v; want 404", target, response, err)
		}
	}
	if got := source.counts().unexpected; got != 3 {
		t.Errorf("unexpected = %d, want 3", got)
	}
}

// smokeNumeric is a served numeric answer read back by instant.
type smokeNumeric struct {
	instants      []time.Time
	precipitation map[time.Time]float64
	wind          map[time.Time]float64
	effective     []forecast.Point
}

func decodeSmokeNumeric(t *testing.T, body string) smokeNumeric {
	t.Helper()
	var answer struct {
		Features []struct {
			Properties struct {
				Days []struct {
					Variables []struct {
						Name     string `json:"name"`
						Geometry struct {
							Coordinates []float64 `json:"coordinates"`
						} `json:"geometry"`
						Values []struct {
							TimeInstant time.Time `json:"timeInstant"`
							Value       float64   `json:"value"`
							ModuleValue float64   `json:"moduleValue"`
						} `json:"values"`
					} `json:"variables"`
				} `json:"days"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal([]byte(body), &answer); err != nil || len(answer.Features) != 1 || len(answer.Features[0].Properties.Days) != 1 {
		t.Fatalf("decode numeric answer: %v", err)
	}
	decoded := smokeNumeric{precipitation: map[time.Time]float64{}, wind: map[time.Time]float64{}}
	for _, variable := range answer.Features[0].Properties.Days[0].Variables {
		coordinates := variable.Geometry.Coordinates
		decoded.effective = append(decoded.effective, forecast.Point{Longitude: coordinates[0], Latitude: coordinates[1]})
		for _, value := range variable.Values {
			switch variable.Name {
			case "temperature":
				decoded.instants = append(decoded.instants, value.TimeInstant)
			case "precipitation_amount":
				decoded.precipitation[value.TimeInstant.UTC()] = value.Value
			case "wind":
				decoded.wind[value.TimeInstant.UTC()] = value.ModuleValue
			}
		}
	}
	return decoded
}
