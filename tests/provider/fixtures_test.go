package provider

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// numericFixture describes one generated numeric response around the
// reference point. The zero value is a valid, complete WRF/1 km response.
type numericFixture struct {
	offset        *time.Location
	model         string
	omitField     string
	divergentRun  bool
	effectiveDLat float64
	exceptionCode string
	extraField    string
}

// solarFixture describes one generated solar response; the zero value
// answers both requested days.
type solarFixture struct {
	omitTomorrow   bool
	badDuration    bool
	exceptionCode  string
	sourceAbsentOn string
}

// providerFixture configures both operations of one fake provider.
type providerFixture struct {
	numericStatus int
	numeric       numericFixture
	solarStatus   int
	solar         solarFixture
}

type fakeProvider struct {
	providerFixture
	hits atomic.Int32
}

func (p *fakeProvider) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	p.hits.Add(1)
	status, body := http.StatusOK, []byte(nil)
	switch {
	case strings.HasSuffix(request.URL.Path, "/getNumericForecastInfo"):
		status, body = orOK(p.numericStatus), numericResponse(p.numeric)
	case strings.HasSuffix(request.URL.Path, "/getSolarInfo"):
		status, body = orOK(p.solarStatus), solarResponse(p.solar)
	default:
		status = http.StatusNotFound
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if status == http.StatusOK {
		_, _ = writer.Write(body)
	}
}

func orOK(status int) int {
	if status == 0 {
		return http.StatusOK
	}
	return status
}

type object = map[string]any

func numericResponse(fixture numericFixture) []byte {
	if fixture.exceptionCode != "" {
		return mustJSON(featureCollection(object{"exception": object{"code": fixture.exceptionCode, "message": "free text"}}))
	}
	zone := fixture.offset
	if zone == nil {
		zone = time.UTC
	}
	model := fixture.model
	if model == "" {
		model = "WRF"
	}
	modelRun := time.Date(2026, time.September, 24, 0, 0, 0, 0, time.UTC)
	geometry := object{"type": "Point", "coordinates": []float64{ReferencePoint.Longitude, ReferencePoint.Latitude + fixture.effectiveDLat}}

	var variables []object
	for _, field := range append(slices.Clone(approvedSourceFields), fixture.extraField) {
		if field == "" || field == fixture.omitField {
			continue
		}
		variable := object{"name": field, "model": model, "grid": "1km", "geometry": geometry, "values": numericValues(field, fixture, modelRun, zone)}
		maps.Copy(variable, sampleUnits[field])
		variables = append(variables, variable)
	}
	return mustJSON(featureCollection(object{"properties": object{"days": []object{{"variables": variables}}}}))
}

// numericValues builds four hourly values after modelRun rendered in zone;
// a divergent fixture gives the last value the previous day's run.
func numericValues(field string, fixture numericFixture, modelRun time.Time, zone *time.Location) []object {
	var values []object
	for hour := 1; hour <= 4; hour++ {
		run := modelRun
		if fixture.divergentRun && hour == 4 {
			run = run.Add(-24 * time.Hour)
		}
		value := object{
			"timeInstant": modelRun.Add(time.Duration(hour) * time.Hour).In(zone).Format(time.RFC3339),
			"modelRun":    run.In(zone).Format(time.RFC3339),
		}
		maps.Copy(value, sampleValue(field))
		values = append(values, value)
	}
	return values
}

func sampleValue(field string) object {
	switch field {
	case "wind":
		return object{"moduleValue": 18, "directionValue": 270}
	case "sky_state":
		return object{"value": "SUNNY"}
	default:
		return object{"value": 12.5}
	}
}

// sampleUnits holds the unit fields the live service serves for each
// approved source field; sky_state carries none.
var sampleUnits = map[string]object{
	"temperature":               {"units": "degc"},
	"precipitation_amount":      {"units": "lm2"},
	"wind":                      {"moduleUnits": "kmh", "directionUnits": "deg"},
	"relative_humidity":         {"units": "perc"},
	"cloud_area_fraction":       {"units": "perc"},
	"air_pressure_at_sea_level": {"units": "hpa"},
	"snow_level":                {"units": "m"},
	"sky_state":                 {},
}

func solarResponse(fixture solarFixture) []byte {
	if fixture.exceptionCode != "" {
		return mustJSON(featureCollection(object{"exception": object{"code": fixture.exceptionCode, "message": "free text"}}))
	}
	var days []object
	for _, date := range []string{"2026-09-24", "2026-09-25"} {
		if fixture.omitTomorrow && date == "2026-09-25" {
			continue
		}
		period := object{"begin": object{"timeInstant": date + "T00:00:00+00:00"}}
		if date == fixture.sourceAbsentOn {
			days = append(days, object{"timePeriod": period, "variables": []object{}})
			continue
		}
		duration := "12h 5m"
		if fixture.badDuration {
			duration = "later"
		}
		days = append(days, object{"timePeriod": period, "variables": []object{{
			"name": "solar", "sunrise": date + "T06:05:00+00:00", "midday": date + "T12:07:00+00:00",
			"sunset": date + "T18:10:00+00:00", "duration": duration,
		}}})
	}
	return mustJSON(featureCollection(object{"properties": object{"days": days}}))
}

func featureCollection(feature object) object {
	feature["type"] = "Feature"
	return object{"type": "FeatureCollection", "features": []object{feature}}
}

func mustJSON(value any) []byte {
	body, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return body
}
