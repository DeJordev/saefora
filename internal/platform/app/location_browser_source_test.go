//go:build integration

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/locationexperience/cartociudad"
	"github.com/DeJordev/saefora/internal/locationexperience/ngbe"
)

// The location browser smoke's controlled upstreams. They replace only the
// external transports: production clients, normalization, evaluation and
// storage run unchanged. They serve the reviewed inputs of
// location_browser_expectations_test.go and count what reaches them.
const (
	smokeForecastKey = "synthetic-location-smoke-forecast-key"
	// smokeCellTolerance matches a requested centre, in degrees (about 1 cm).
	smokeCellTolerance = 1e-7
)

// smokeWeatherCount is what one owned cell's upstream received.
type smokeWeatherCount struct{ Numeric, Solar, Failed int }

// smokeWeatherSource is a loopback MeteoSIX double serving the schedule for
// the owned cells only. Anything else is answered with an empty client error
// and counted as unexpected, so an owner can fail on it.
type smokeWeatherSource struct {
	server     *httptest.Server
	schedule   smokeSchedule
	cells      []smokeCell
	mu         sync.Mutex
	tally      map[smokeCell]smokeWeatherCount
	armed      map[smokeCell]int // failures still allowed while armed
	served     map[smokeCell]int // failures answered since arming
	unexpected int
}

func newSmokeWeatherSource(t *testing.T, schedule smokeSchedule) *smokeWeatherSource {
	t.Helper()
	source := &smokeWeatherSource{schedule: schedule, cells: []smokeCell{smokeCoordinateCase.cell, smokeNamedCase.cell},
		tally: map[smokeCell]smokeWeatherCount{}, armed: map[smokeCell]int{}, served: map[smokeCell]int{}}
	source.server = httptest.NewServer(http.HandlerFunc(source.serve))
	t.Cleanup(source.server.Close)
	return source
}

func (s *smokeWeatherSource) numericURL() string {
	return s.server.URL + "/apiv5/getNumericForecastInfo"
}
func (s *smokeWeatherSource) solarURL() string { return s.server.URL + "/apiv5/getSolarInfo" }

func (s *smokeWeatherSource) provider() forecastProvider {
	return forecastProvider{numericURL: s.numericURL(), solarURL: s.solarURL(),
		client: &http.Client{Timeout: forecastClientTimeout, Transport: http.DefaultTransport.(*http.Transport).Clone()}}
}

func (s *smokeWeatherSource) counts(cell smokeCell) smokeWeatherCount {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tally[cell]
}

func (s *smokeWeatherSource) unexpectedRequests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unexpected
}

// armFailure answers the cell's numeric requests with an empty 503. Beyond
// limit they still fail but count as unexpected, bounding retries.
func (s *smokeWeatherSource) armFailure(cell smokeCell, limit int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.armed[cell], s.served[cell] = limit, 0
}

// restore disarms the cell and reports how many failures it answered.
func (s *smokeWeatherSource) restore(cell smokeCell) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	served := s.served[cell]
	delete(s.armed, cell)
	delete(s.served, cell)
	return served
}

func (s *smokeWeatherSource) serve(w http.ResponseWriter, r *http.Request) {
	cell, numeric, status := s.classify(r)
	if status == http.StatusOK && !numeric {
		days, ok := s.solarDays(r)
		if ok {
			s.record(cell, false)
			writeSmokeFeature(w, cell.centre, days)
			return
		}
		status = http.StatusBadRequest
	}
	if status != http.StatusOK {
		s.mu.Lock()
		s.unexpected++
		s.mu.Unlock()
		w.WriteHeader(status)
		return
	}
	if s.record(cell, true) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	writeSmokeFeature(w, cell.centre, []map[string]any{s.numericDay(cell)})
}

func (s *smokeWeatherSource) classify(r *http.Request) (smokeCell, bool, int) {
	numeric := r.URL.Path == "/apiv5/getNumericForecastInfo"
	if !numeric && r.URL.Path != "/apiv5/getSolarInfo" {
		return smokeCell{}, false, http.StatusNotFound
	}
	query := r.URL.Query()
	if query.Get("API_KEY") != smokeForecastKey || smokeSourceCarriesPrivateInput(r, "API_KEY", smokeForecastKey) {
		return smokeCell{}, false, http.StatusForbidden
	}
	centre, ok := requestedCentre(query.Get("coords"))
	if !ok {
		return smokeCell{}, false, http.StatusBadRequest
	}
	for _, cell := range s.cells {
		if nearPoint(cell.centre, centre, smokeCellTolerance) {
			return cell, numeric, http.StatusOK
		}
	}
	return smokeCell{}, false, http.StatusNotFound
}

// record counts one owned request and reports whether it must fail.
func (s *smokeWeatherSource) record(cell smokeCell, numeric bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := s.tally[cell]
	defer func() { s.tally[cell] = count }()
	if !numeric {
		count.Solar++
		return false
	}
	count.Numeric++
	remaining, armed := s.armed[cell]
	if !armed {
		return false
	}
	count.Failed++
	s.served[cell]++
	if remaining == 0 {
		s.unexpected++
	} else {
		s.armed[cell] = remaining - 1
	}
	return true
}

// numericDay serves every variable hourly from the run to the horizon end.
func (s *smokeWeatherSource) numericDay(cell smokeCell) map[string]any {
	scalar := func(value func(time.Time) float64) func(map[string]any, time.Time) {
		return func(v map[string]any, at time.Time) { v["value"] = value(at) }
	}
	constant := func(value float64) func(time.Time) float64 { return func(time.Time) float64 { return value } }
	schedule := s.schedule
	precipitation := func(at time.Time) float64 {
		if at.Equal(schedule.rainInstant()) {
			return smokeRainMillimetres
		}
		return 0
	}
	wind := func(v map[string]any, at time.Time) {
		v["moduleValue"], v["directionValue"] = smokeCalmKilometresPerHour, 200
		if at.Equal(schedule.windInstant()) {
			v["moduleValue"] = smokeGustKilometresPerHour
		}
	}
	return map[string]any{
		"timePeriod": map[string]any{"begin": instantOf(schedule.modelRun), "end": instantOf(schedule.horizonEnd)},
		"variables": []map[string]any{
			s.variable("temperature", map[string]any{"units": "degc"}, shift(cell.centre, smokeTemperatureOffset), scalar(constant(smokeTemperatureCelsius))),
			s.variable("precipitation_amount", map[string]any{"units": "lm2"}, cell.centre, scalar(precipitation)),
			s.variable("wind", map[string]any{"moduleUnits": "kmh", "directionUnits": "deg"}, shift(cell.centre, smokeWindOffset), wind),
			s.variable("snow_level", map[string]any{"units": "m"}, shift(cell.centre, smokeSnowLevelOffset), scalar(constant(smokeSnowLevelMetres))),
		},
	}
}

func (s *smokeWeatherSource) variable(name string, units map[string]any, effective forecast.Point, set func(map[string]any, time.Time)) map[string]any {
	variable := map[string]any{"name": name, "model": "WRF", "grid": "1km", "geometry": geoPoint(effective)}
	for key, value := range units {
		variable[key] = value
	}
	values := []any{}
	for at := s.schedule.modelRun; !at.After(s.schedule.horizonEnd); at = at.Add(time.Hour) {
		value := map[string]any{"timeInstant": stamp(at), "modelRun": stamp(s.schedule.modelRun)}
		set(value, at)
		values = append(values, value)
	}
	variable["values"] = values
	return variable
}

// solarDays answers each UTC date of the requested inclusive range.
func (s *smokeWeatherSource) solarDays(r *http.Request) ([]map[string]any, bool) {
	query := r.URL.Query()
	start, startErr := time.Parse("2006-01-02T15:04:05", query.Get("startTime"))
	end, endErr := time.Parse("2006-01-02T15:04:05", query.Get("endTime"))
	if startErr != nil || endErr != nil || end.Before(start) || end.Sub(start) > 10*24*time.Hour {
		return nil, false
	}
	var days []map[string]any
	for date := start; !date.After(end); date = date.AddDate(0, 0, 1) {
		days = append(days, map[string]any{
			"timePeriod": map[string]any{"begin": instantOf(date), "end": instantOf(date.Add(24*time.Hour - time.Second))},
			"variables": []map[string]any{{"name": "solar", "sunrise": stamp(smokeSunrise(date)),
				"midday": stamp(date.Add(12*time.Hour + 30*time.Minute)), "sunset": stamp(smokeSunset(date)), "duration": "10h 0m"}},
		})
	}
	return days, true
}

func writeSmokeFeature(w http.ResponseWriter, centre forecast.Point, days []map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "FeatureCollection", "features": []any{map[string]any{
		"type": "Feature", "geometry": geoPoint(centre), "properties": map[string]any{"days": days},
	}}})
}

// smokeNamedSelection is the explicit non-first allowed NGBE result.
var smokeNamedSelection = struct{ id, name string }{id: "910002", name: "Pena Proba Sur"}

// smokeCandidates are the CartoCiudad replies by province filter. Lugo holds
// two permitted NGBE results; Pontevedra one excluded class; A Coruña a
// population whose placeholder point is never shown.
var smokeCandidates = map[string]string{
	"A Coruña": `[{"id":"150000123","type":"poblacion","poblacion":"Serra de Proba","muni":"Melide","province":"A Coruña","lat":0,"lng":0}]`,
	"Lugo": `[{"id":"ngbe_910001","type":"ngbe","muni":"Antas de Ulla","province":"Lugo","lat":42.70519,"lng":-7.88264},` +
		`{"id":"ngbe_910002","type":"ngbe","muni":"Monforte de Lemos","province":"Lugo","lat":42.61237,"lng":-7.57717}]`,
	"Ourense":    `[]`,
	"Pontevedra": `[{"id":"ngbe_910003","type":"ngbe","muni":"Lalín","province":"Pontevedra","lat":42.66,"lng":-8.11}]`,
}

// smokeItems are the official NGBE items; 3.x is an excluded class.
var smokeItems = map[string]string{
	"910001": smokeItem("910001", "4.1.1", "Monte Proba Norte", -7.88264, 42.70519),
	"910002": smokeItem(smokeNamedSelection.id, "4.1.1", smokeNamedSelection.name, -7.57717, 42.61237),
	"910003": smokeItem("910003", "3.1.1", "Rego Proba", -8.11, 42.66),
}

func smokeItem(id, code, name string, longitude, latitude float64) string {
	item, _ := json.Marshal(map[string]any{"type": "Feature", "id": id, "properties": map[string]any{"codigo_ngbe": code, "etiqueta": name},
		"geometry": geoPoint(forecast.Point{Longitude: longitude, Latitude: latitude})})
	return string(item)
}

// smokeNameCounts is what reached the name sources.
type smokeNameCounts struct {
	candidates int
	items      map[string]int
	unexpected int
}

// smokeNameSource answers the official name endpoints for the submitted
// search text and known items only; anything else is an unexpected 404.
type smokeNameSource struct {
	upstream *namesUpstream
	mu       sync.Mutex
	tally    smokeNameCounts
}

func newSmokeNameSource() *smokeNameSource {
	source := &smokeNameSource{tally: smokeNameCounts{items: map[string]int{}}}
	source.upstream = &namesUpstream{respond: source.respond}
	return source
}

func (s *smokeNameSource) provider() geographicNameProvider { return fixtureNames(s.upstream) }

func (s *smokeNameSource) counts() smokeNameCounts {
	s.mu.Lock()
	defer s.mu.Unlock()
	counts := s.tally
	counts.items = map[string]int{}
	for id, count := range s.tally.items {
		counts.items[id] = count
	}
	return counts
}

func (s *smokeNameSource) respond(request *http.Request) upstreamReply {
	s.mu.Lock()
	defer s.mu.Unlock()
	target := request.URL.Scheme + "://" + request.URL.Host + request.URL.Path
	query := request.URL.Query()
	if reply, ok := smokeCandidates[query.Get("provincia_filter")]; ok && target == cartociudad.OfficialCandidatesEndpoint &&
		query.Get("q") == smokeSearchText && !smokeSourceCarriesPrivateInput(request, "q", smokeSearchText) {
		s.tally.candidates++
		return upstreamReply{status: http.StatusOK, body: reply}
	}
	if id, found := strings.CutPrefix(target, ngbe.OfficialItemsEndpoint+"/"); found && smokeItems[id] != "" &&
		!smokeSourceCarriesPrivateInput(request, "", "") {
		s.tally.items[id]++
		return upstreamReply{status: http.StatusOK, body: smokeItems[id]}
	}
	s.tally.unexpected++
	return upstreamReply{status: http.StatusNotFound}
}
