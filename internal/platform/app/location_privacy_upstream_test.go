//go:build integration

package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

const (
	privacyForecastKey = "synthetic-privacy-forecast-key"
	// hostileWeatherDetail is echoed by a failing weather source; no answer
	// or log may carry it.
	hostileWeatherDetail = "hostile-weather-detail"
	// weatherHours is how many hourly instants each numeric variable covers
	// from the model run: enough for a six-hour window starting now.
	weatherHours = 12
)

// Offsets from the requested cell centre at which the weather source places
// each variable's effective point. Precipitation stays at the centre.
var (
	privacyTemperatureOffset = forecast.Point{Longitude: 0.001, Latitude: 0.0005}
	privacyWindOffset        = forecast.Point{Longitude: -0.002, Latitude: 0.001}
	privacySnowLevelOffset   = forecast.Point{Longitude: 0.003, Latitude: -0.0015}
)

// effectivePoints are the only coordinates the weather source returns for a
// request at center: the legitimate locations a cache generation may hold.
func effectivePoints(center forecast.Point) []forecast.Point {
	return []forecast.Point{center, shift(center, privacyTemperatureOffset), shift(center, privacyWindOffset),
		shift(center, privacySnowLevelOffset)}
}

func shift(center, by forecast.Point) forecast.Point {
	return forecast.Point{Longitude: center.Longitude + by.Longitude, Latitude: center.Latitude + by.Latitude}
}

// sourceRequest is what reached a controlled source.
type sourceRequest struct {
	url    *url.URL
	header http.Header
}

// weatherSource is a loopback MeteoSIX double. It requires the configured
// key, answers for the requested cell centre with values dated from modelRun,
// and records every request. While failing it answers 502 with a hostile body.
type weatherSource struct {
	server   *httptest.Server
	modelRun time.Time
	numeric  atomic.Int32
	mu       sync.Mutex
	failing  bool
	requests []sourceRequest
}

func newWeatherSource(t *testing.T, modelRun time.Time) *weatherSource {
	t.Helper()
	source := &weatherSource{modelRun: modelRun}
	source.server = httptest.NewServer(source)
	t.Cleanup(source.server.Close)
	return source
}

// provider points the production forecast provider at the source with a
// client the dependencies own and release.
func (s *weatherSource) provider() forecastProvider {
	return forecastProvider{numericURL: s.server.URL + "/apiv5/getNumericForecastInfo", solarURL: s.server.URL + "/apiv5/getSolarInfo",
		client: &http.Client{Timeout: forecastClientTimeout, Transport: http.DefaultTransport.(*http.Transport).Clone()}}
}

func (s *weatherSource) fail(failing bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failing = failing
}

func (s *weatherSource) recorded() []sourceRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sourceRequest(nil), s.requests...)
}

func (s *weatherSource) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, sourceRequest{url: r.URL, header: r.Header.Clone()})
	failing := s.failing
	s.mu.Unlock()
	query := r.URL.Query()
	if query.Get("API_KEY") != privacyForecastKey {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	center, ok := requestedCentre(query.Get("coords"))
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "getSolarInfo") {
		s.numeric.Add(1)
	}
	if failing {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(hostileWeatherDetail + " " + r.URL.String()))
		return
	}
	days := []map[string]any{s.numericDay(center)}
	if strings.HasSuffix(r.URL.Path, "getSolarInfo") {
		days = s.solarDays()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "FeatureCollection", "features": []any{map[string]any{
		"type": "Feature", "geometry": geoPoint(center), "properties": map[string]any{"days": days},
	}}})
}

// requestedCentre parses the one "longitude,latitude" pair a point query sends.
func requestedCentre(coords string) (forecast.Point, bool) {
	longitude, latitude, found := strings.Cut(coords, ",")
	lon, lonErr := strconv.ParseFloat(longitude, 64)
	lat, latErr := strconv.ParseFloat(latitude, 64)
	return forecast.Point{Longitude: lon, Latitude: lat}, found && lonErr == nil && latErr == nil
}

func (s *weatherSource) numericDay(center forecast.Point) map[string]any {
	scalar := func(value float64) func(map[string]any) { return func(v map[string]any) { v["value"] = value } }
	start := s.modelRun.UTC().Truncate(time.Hour)
	return map[string]any{
		"timePeriod": map[string]any{"begin": instantOf(start), "end": instantOf(start.Add(weatherHours * time.Hour))},
		"variables": []map[string]any{
			s.variable("temperature", map[string]any{"units": "degc"}, shift(center, privacyTemperatureOffset), scalar(14)),
			s.variable("precipitation_amount", map[string]any{"units": "lm2"}, center, scalar(0)),
			s.variable("wind", map[string]any{"moduleUnits": "kmh", "directionUnits": "deg"}, shift(center, privacyWindOffset),
				func(v map[string]any) { v["moduleValue"], v["directionValue"] = 5, 200 }),
			s.variable("snow_level", map[string]any{"units": "m"}, shift(center, privacySnowLevelOffset), scalar(2500)),
		},
	}
}

func (s *weatherSource) variable(name string, units map[string]any, effective forecast.Point, set func(map[string]any)) map[string]any {
	variable := map[string]any{"name": name, "model": "WRF", "grid": "1km", "geometry": geoPoint(effective)}
	for key, value := range units {
		variable[key] = value
	}
	var values []any
	first := s.modelRun.UTC().Truncate(time.Hour)
	for hour := range weatherHours {
		value := map[string]any{"timeInstant": stamp(first.Add(time.Duration(hour) * time.Hour)), "modelRun": stamp(s.modelRun)}
		set(value)
		values = append(values, value)
	}
	variable["values"] = values
	return variable
}

func (s *weatherSource) solarDays() []map[string]any {
	var days []map[string]any
	for offset := range 3 {
		day := s.modelRun.UTC().Truncate(24*time.Hour).AddDate(0, 0, offset)
		days = append(days, map[string]any{
			"timePeriod": map[string]any{"begin": instantOf(day), "end": instantOf(day.Add(24*time.Hour - time.Second))},
			"variables": []map[string]any{{"name": "solar", "sunrise": stamp(day.Add(7 * time.Hour)),
				"midday": stamp(day.Add(13*time.Hour + 30*time.Minute)), "sunset": stamp(day.Add(20 * time.Hour)), "duration": "13h 0m"}},
		})
	}
	return days
}

func geoPoint(point forecast.Point) map[string]any {
	return map[string]any{"type": "Point", "coordinates": []float64{point.Longitude, point.Latitude}}
}

func instantOf(at time.Time) map[string]any { return map[string]any{"timeInstant": stamp(at)} }
func stamp(at time.Time) string             { return at.UTC().Format(time.RFC3339Nano) }

// nameSources answers the official name clients through a reply that tests
// may switch between requests.
type nameSources struct {
	upstream *namesUpstream
	mu       sync.Mutex
	reply    func(*http.Request) upstreamReply
}

func newNameSources() *nameSources {
	sources := &nameSources{reply: healthySources()}
	sources.upstream = &namesUpstream{respond: sources.respond}
	return sources
}

func (s *nameSources) respond(request *http.Request) upstreamReply {
	s.mu.Lock()
	reply := s.reply
	s.mu.Unlock()
	return reply(request)
}

func (s *nameSources) answer(reply func(*http.Request) upstreamReply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reply = reply
}
