package main

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	api "github.com/DeJordev/saefora/internal/generated"
)

// The route evaluation schemas are proved here, against the source contract,
// before any operation references them. Each fixture is a complete document;
// mutations remove, add or replace one value at a dotted path.

const readyResponse = `{
  "route": {
    "id": "6f1d2c1e-8a8c-4c47-9f61-5d1c8c2a6b10",
    "origin": "manual",
    "name": {"gl": "Ruta do Pindo", "es": "Ruta del Pindo"},
    "shortDescription": {"gl": "Subida ao miradoiro."},
    "distanceMeters": 11250.5,
    "ascentMeters": 0,
    "intendedDurationMinutes": 241,
    "rights": {"author": "Autora", "source": "Fonte", "rightsBasis": "license", "publicAttribution": "CC BY 4.0"},
    "accessReviewedOn": "2026-09-30",
    "evaluationPoints": [
      {"order": 1, "latitude": 42.88, "longitude": -9.13, "altitudeMeters": 0},
      {"order": 2, "latitude": 42.89, "longitude": -9.12},
      {"order": 3, "latitude": 42.90, "longitude": -9.11, "altitudeMeters": 627}
    ],
    "track": {"type": "LineString", "coordinates": [[-9.13, 42.88], [-9.12, 42.89], [-9.11, 42.90]]}
  },
  "publicationToken": "P5aKjvKlT1sjHvduj6S9giabpB2jNz3CSRKf2lfnAGY",
  "consultedAt": "2026-10-02T08:15:30.5Z",
  "evaluationDurationHours": 5,
  "evaluation": {
    "status": "ready",
    "policyVersion": "hiking-2026-09",
    "forecast": {
      "model": "WRF",
      "grid": "1km",
      "referenceTime": "2026-10-02T00:00:00Z",
      "runAgeSeconds": 29730.5,
      "warnings": [{"code": "stale_run", "ageSeconds": 43200.25}]
    },
    "points": [
      {
        "order": 1, "latitude": 42.88, "longitude": -9.13, "altitudeMeters": 0,
        "forecastCoordinate": {"latitude": 42.881, "longitude": -9.131},
        "effectivePoints": [
          {"variable": "air_temperature", "coordinate": {"latitude": 42.882, "longitude": -9.132}},
          {"variable": "snow_level", "coordinate": {"latitude": 42.883, "longitude": -9.133}}
        ]
      },
      {
        "order": 2, "latitude": 42.89, "longitude": -9.12,
        "forecastCoordinate": {"latitude": 42.881, "longitude": -9.131},
        "effectivePoints": []
      },
      {
        "order": 3, "latitude": 42.90, "longitude": -9.11, "altitudeMeters": 627,
        "forecastCoordinate": {"latitude": 42.901, "longitude": -9.111},
        "effectivePoints": [{"variable": "wind_direction", "coordinate": {"latitude": 42.902, "longitude": -9.112}}]
      }
    ],
    "candidates": [
      {
        "start": "2026-10-02T09:00:00Z",
        "end": "2026-10-02T14:00:00Z",
        "category": "mixed",
        "indicators": [
          {
            "indicator": "precipitation", "category": "favorable", "worstKnown": "favorable",
            "worstObservation": {"indicator": "precipitation", "category": "favorable", "pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "value": 0},
            "absences": [{"indicator": "precipitation", "pointOrder": 2, "instant": "2026-10-02T10:00:00Z", "cause": "unprocessed"}]
          },
          {
            "indicator": "wind", "category": "mixed", "worstKnown": "mixed",
            "worstObservation": {"indicator": "wind", "category": "mixed", "pointOrder": 3, "instant": "2026-10-02T12:00:00Z", "value": 42, "windDirectionDegrees": 0},
            "absences": []
          },
          {
            "indicator": "temperature", "category": "favorable", "worstKnown": "favorable",
            "worstObservation": {"indicator": "temperature", "category": "favorable", "pointOrder": 3, "instant": "2026-10-02T09:00:00Z", "value": -2.5},
            "absences": [{"indicator": "temperature", "pointOrder": 1, "instant": "2026-10-02T11:00:00Z", "cause": "target_error"}]
          },
          {
            "indicator": "daylight", "category": "favorable", "worstKnown": "favorable",
            "worstObservation": {"indicator": "daylight", "category": "favorable", "pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "sunrise": "2026-10-02T06:41:12Z", "sunset": "2026-10-02T18:24:50.25Z"},
            "absences": [{"indicator": "daylight", "pointOrder": 2, "solarDate": "2026-10-02", "cause": "missing"}]
          }
        ],
        "limitingCondition": {"indicator": "wind", "category": "mixed", "pointOrder": 3, "instant": "2026-10-02T12:00:00Z", "value": 42, "windDirectionDegrees": 0},
        "snowAbsences": [{"indicator": "snow_level", "pointOrder": 2, "instant": "2026-10-02T09:00:00Z", "cause": "source_absent"}],
        "snowReadings": [{"pointOrder": 1, "instant": "2026-10-02T09:00:00Z", "levelMeters": 0}],
        "warnings": [{"code": "snow_level_near_point", "pointOrder": 3, "instant": "2026-10-02T10:00:00Z", "lowestLevelMeters": 650}]
      },
      {
        "start": "2026-10-02T23:00:00Z",
        "end": "2026-10-03T04:00:00Z",
        "category": "incomplete",
        "indicators": [
          {"indicator": "precipitation", "category": "incomplete", "absences": [{"indicator": "precipitation", "pointOrder": 1, "instant": "2026-10-03T00:00:00Z", "cause": "attempt_failed"}]},
          {"indicator": "wind", "category": "favorable", "worstKnown": "favorable", "worstObservation": {"indicator": "wind", "category": "favorable", "pointOrder": 2, "instant": "2026-10-03T01:00:00Z", "value": 12}, "absences": []},
          {"indicator": "temperature", "category": "incomplete", "worstKnown": "favorable", "absences": [{"indicator": "temperature", "pointOrder": 3, "instant": "2026-10-03T02:00:00Z", "cause": "not_attempted"}]},
          {"indicator": "daylight", "category": "unfavorable", "worstKnown": "unfavorable", "worstObservation": {"indicator": "daylight", "category": "unfavorable", "pointOrder": 1, "instant": "2026-10-02T23:00:00Z", "sunrise": "2026-10-03T06:42:00Z", "sunset": "2026-10-02T18:24:00Z"}, "absences": []}
        ],
        "snowAbsences": [],
        "snowReadings": [],
        "warnings": []
      }
    ]
  }
}`

// noHorizonEvaluation replaces readyResponse's evaluation for an empty horizon.
const noHorizonEvaluation = `{
  "status": "no_forecast",
  "reason": "no_horizon",
  "policyVersion": "hiking-2026-09",
  "forecast": {"model": "WRF", "grid": "1km", "referenceTime": "2026-10-02T00:00:00Z", "runAgeSeconds": -1.5, "warnings": []},
  "points": [
    {"order": 1, "latitude": 42.88, "longitude": -9.13, "forecastCoordinate": {"latitude": 42.881, "longitude": -9.131}, "effectivePoints": []},
    {"order": 2, "latitude": 42.89, "longitude": -9.12, "forecastCoordinate": {"latitude": 42.881, "longitude": -9.131}, "effectivePoints": []},
    {"order": 3, "latitude": 42.90, "longitude": -9.11, "forecastCoordinate": {"latitude": 42.901, "longitude": -9.111}, "effectivePoints": []}
  ],
  "candidates": []
}`

func loadSchema(t *testing.T, name string) *openapi3.Schema {
	t.Helper()
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = false
	document, err := loader.LoadFromFile(contractPath)
	if err != nil {
		t.Fatalf("load contract: %v", err)
	}
	if err := document.Validate(context.Background()); err != nil {
		t.Fatalf("validate contract: %v", err)
	}
	ref, ok := document.Components.Schemas[name]
	if !ok || ref.Value == nil {
		t.Fatalf("contract has no component schema %s", name)
	}
	return ref.Value
}

func decode(t *testing.T, document string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(document), &value); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	return value
}

// parent walks a dotted path of object keys and array indices and returns the
// container of its last element together with that element's key.
func parent(t *testing.T, document any, path string) (any, string) {
	t.Helper()
	keys := strings.Split(path, ".")
	current := document
	for _, key := range keys[:len(keys)-1] {
		switch container := current.(type) {
		case map[string]any:
			current = container[key]
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index >= len(container) {
				t.Fatalf("path %s: invalid index %s", path, key)
			}
			current = container[index]
		default:
			t.Fatalf("path %s: %s is not a container", path, key)
		}
	}
	return current, keys[len(keys)-1]
}

type mutation func(t *testing.T, document any)

func set(path string, value any) mutation {
	return func(t *testing.T, document any) {
		t.Helper()
		container, key := parent(t, document, path)
		switch container := container.(type) {
		case map[string]any:
			container[key] = value
		case []any:
			index, _ := strconv.Atoi(key)
			container[index] = value
		default:
			t.Fatalf("path %s: cannot set", path)
		}
	}
}

func setJSON(path, document string) mutation {
	return func(t *testing.T, root any) {
		t.Helper()
		set(path, decode(t, document))(t, root)
	}
}

func remove(path string) mutation {
	return func(t *testing.T, document any) {
		t.Helper()
		container, key := parent(t, document, path)
		object, ok := container.(map[string]any)
		if !ok {
			t.Fatalf("path %s: not an object member", path)
		}
		if _, present := object[key]; !present {
			t.Fatalf("path %s: fixture has no such member", path)
		}
		delete(object, key)
	}
}

// truncate keeps only the first n items of the array at path.
func truncate(path string, n int) mutation {
	return func(t *testing.T, document any) {
		t.Helper()
		container, key := parent(t, document, path)
		object := container.(map[string]any)
		object[key] = object[key].([]any)[:n]
	}
}

// duplicateLast appends a copy of the array's last item.
func duplicateLast(path string, copies int) mutation {
	return func(t *testing.T, document any) {
		t.Helper()
		container, key := parent(t, document, path)
		object := container.(map[string]any)
		items := object[key].([]any)
		for range copies {
			items = append(items, items[len(items)-1])
		}
		object[key] = items
	}
}

// withValidCandidate gives the evaluation one candidate window that is valid
// on its own, so a rejection can only come from the outcome's cardinality.
func withValidCandidate() mutation {
	return func(t *testing.T, document any) {
		t.Helper()
		candidate, key := parent(t, decode(t, readyResponse), "evaluation.candidates.0")
		set("evaluation.candidates", []any{candidate.([]any)[mustIndex(t, key)]})(t, document)
	}
}

func mustIndex(t *testing.T, key string) int {
	t.Helper()
	index, err := strconv.Atoi(key)
	if err != nil {
		t.Fatalf("invalid index %s", key)
	}
	return index
}

func readyWith(t *testing.T, mutations ...mutation) any {
	t.Helper()
	document := decode(t, readyResponse)
	for _, apply := range mutations {
		apply(t, document)
	}
	return document
}

func TestRouteEvaluationResponseAcceptsEveryOutcome(t *testing.T) {
	schema := loadSchema(t, "RouteEvaluationResponse")
	tests := map[string][]mutation{
		"ready with evidence, omissions and zero values": nil,
		"ready with no favourable candidate": {
			set("evaluation.candidates.0.category", "unfavorable"),
			truncate("evaluation.candidates", 1),
		},
		"five points": {
			duplicateLast("evaluation.points", 2),
			duplicateLast("route.evaluationPoints", 2),
		},
		"no promoted run": {
			setJSON("evaluation", `{"status": "no_forecast", "reason": "no_promoted_run"}`),
		},
		"no horizon": {
			setJSON("evaluation", noHorizonEvaluation),
		},
		"insufficient horizon": {
			setJSON("evaluation", noHorizonEvaluation),
			set("evaluation.status", "insufficient_horizon"),
			set("evaluation.reason", "horizon_shorter_than_duration"),
		},
		"unsupported duration above twelve hours": {
			set("evaluationDurationHours", 13),
			setJSON("evaluation", `{"status": "unsupported_duration", "maximumDurationHours": 12}`),
		},
		"temporary failure": {
			setJSON("evaluation", `{"status": "temporary_failure"}`),
		},
		// The server pairs the solar times; the schema cannot express it.
		"daylight reaching the next UTC date without solar times": {
			set("evaluation.candidates.0.indicators.3.worstObservation.category", "unfavorable"),
			remove("evaluation.candidates.0.indicators.3.worstObservation.sunrise"),
			remove("evaluation.candidates.0.indicators.3.worstObservation.sunset"),
		},
	}
	for name, mutations := range tests {
		t.Run(name, func(t *testing.T) {
			if err := schema.VisitJSON(readyWith(t, mutations...)); err != nil {
				t.Fatalf("expected a valid response, got %v", err)
			}
		})
	}
}

func TestRouteEvaluationResponseRejectsInvalidDocuments(t *testing.T) {
	schema := loadSchema(t, "RouteEvaluationResponse")
	const (
		candidate   = "evaluation.candidates.0"
		precip      = candidate + ".indicators.0"
		wind        = candidate + ".indicators.1"
		daylight    = candidate + ".indicators.3"
		point       = "evaluation.points.0"
		instantText = "2026-10-02T09:00:00Z"
	)
	tests := map[string][]mutation{
		// Unknown properties at every object level.
		"unknown response property":        {set("diagnostic", "x")},
		"unknown outcome property":         {set("evaluation.targetId", 7)},
		"unknown forecast property":        {set("evaluation.forecast.horizonEnd", instantText)},
		"unknown run warning property":     {set("evaluation.forecast.warnings.0.message", "x")},
		"unknown point property":           {set(point+".targetRevision", 3)},
		"unknown coordinate property":      {set(point+".forecastCoordinate.source", "x")},
		"unknown effective point property": {set(point+".effectivePoints.0.unit", "x")},
		"unknown window property":          {set(candidate+".day", "2026-10-02")},
		"unknown indicator property":       {set(precip+".rank", 1)},
		"unknown observation property":     {set(precip+".worstObservation.unit", "mm")},
		"unknown limiting property":        {set(candidate+".limitingCondition.reason", "x")},
		"unknown absence property":         {set(precip+".absences.0.error", "x")},
		"unknown snow reading property":    {set(candidate+".snowReadings.0.targetId", 1)},
		"unknown window warning property":  {set(candidate+".warnings.0.message", "x")},

		// Missing required members.
		"missing route":                 {remove("route")},
		"missing publication token":     {remove("publicationToken")},
		"missing consultation instant":  {remove("consultedAt")},
		"missing evaluation duration":   {remove("evaluationDurationHours")},
		"missing evaluation":            {remove("evaluation")},
		"missing policy version":        {remove("evaluation.policyVersion")},
		"missing forecast":              {remove("evaluation.forecast")},
		"missing points":                {remove("evaluation.points")},
		"missing candidates":            {remove("evaluation.candidates")},
		"missing run reference time":    {remove("evaluation.forecast.referenceTime")},
		"missing run age":               {remove("evaluation.forecast.runAgeSeconds")},
		"missing run warnings":          {remove("evaluation.forecast.warnings")},
		"missing forecast coordinate":   {remove(point + ".forecastCoordinate")},
		"missing effective points":      {remove(point + ".effectivePoints")},
		"missing point order":           {remove(point + ".order")},
		"missing indicators":            {remove(candidate + ".indicators")},
		"missing snow absences":         {remove(candidate + ".snowAbsences")},
		"missing snow readings":         {remove(candidate + ".snowReadings")},
		"missing window warnings":       {remove(candidate + ".warnings")},
		"missing indicator absences":    {remove(wind + ".absences")},
		"missing observation value":     {remove(wind + ".worstObservation.value")},
		"missing observation instant":   {remove(wind + ".worstObservation.instant")},
		"malformed daylight sunset":     {set(daylight+".worstObservation.sunset", "20:00")},
		"missing absence instant":       {remove(precip + ".absences.0.instant")},
		"missing absence cause":         {remove(precip + ".absences.0.cause")},
		"missing daylight solar date":   {remove(daylight + ".absences.0.solarDate")},
		"missing snow level":            {remove(candidate + ".snowReadings.0.levelMeters")},
		"missing lowest snow level":     {remove(candidate + ".warnings.0.lowestLevelMeters")},
		"missing no forecast reason":    {setJSON("evaluation", `{"status": "no_forecast"}`)},
		"missing maximum duration":      {setJSON("evaluation", `{"status": "unsupported_duration"}`)},
		"no horizon without its points": {setJSON("evaluation", noHorizonEvaluation), remove("evaluation.points")},

		// Arrays are always arrays, with their declared cardinality.
		"null candidates":            {set("evaluation.candidates", nil)},
		"null run warnings":          {set("evaluation.forecast.warnings", nil)},
		"null effective points":      {set(point+".effectivePoints", nil)},
		"null indicator absences":    {set(wind+".absences", nil)},
		"null snow readings":         {set(candidate+".snowReadings", nil)},
		"ready without candidates":   {set("evaluation.candidates", []any{})},
		"two points":                 {truncate("evaluation.points", 2)},
		"six points":                 {duplicateLast("evaluation.points", 3)},
		"three indicators":           {truncate(candidate+".indicators", 3)},
		"five indicators":            {duplicateLast(candidate+".indicators", 1)},
		"no horizon with candidates": {setJSON("evaluation", noHorizonEvaluation), withValidCandidate()},
		"insufficient horizon with candidates": {
			setJSON("evaluation", noHorizonEvaluation),
			set("evaluation.status", "insufficient_horizon"),
			set("evaluation.reason", "horizon_shorter_than_duration"),
			withValidCandidate(),
		},

		// Discriminators and variant-exclusive members.
		"unknown status":                    {set("evaluation.status", "partial")},
		"no forecast with a horizon reason": {setJSON("evaluation", noHorizonEvaluation), set("evaluation.reason", "horizon_shorter_than_duration")},
		"insufficient horizon with no horizon reason": {
			setJSON("evaluation", noHorizonEvaluation),
			set("evaluation.status", "insufficient_horizon"),
		},
		"no promoted run with an invented run": {
			setJSON("evaluation", `{"status": "no_forecast", "reason": "no_promoted_run", "forecast": {"model": "WRF", "grid": "1km", "referenceTime": "2026-10-02T00:00:00Z", "runAgeSeconds": 0, "warnings": []}}`),
		},
		"unsupported duration with another maximum": {setJSON("evaluation", `{"status": "unsupported_duration", "maximumDurationHours": 11}`)},
		"unsupported duration with candidates": {
			setJSON("evaluation", `{"status": "unsupported_duration", "maximumDurationHours": 12, "candidates": []}`),
		},
		"temporary failure with a cause":          {setJSON("evaluation", `{"status": "temporary_failure", "cause": "timeout"}`)},
		"daylight observation with value":         {set(daylight+".worstObservation.value", 1)},
		"precipitation with solar times":          {set(precip+".worstObservation.sunrise", instantText)},
		"wind direction on temperature":           {set(candidate+".indicators.2.worstObservation.windDirectionDegrees", 90)},
		"daylight absence with an instant":        {set(daylight+".absences.0.instant", instantText)},
		"precipitation absence with a solar date": {set(precip+".absences.0.solarDate", "2026-10-02")},
		"snow absence of another indicator":       {set(candidate+".snowAbsences.0.indicator", "wind")},
		"limiting snow level":                     {set(candidate+".limitingCondition.indicator", "snow_level")},

		// Enumerations keep the evaluator codes and nothing else.
		"unknown window category":       {set(candidate+".category", "dangerous")},
		"incomplete worst known":        {set(wind+".worstKnown", "incomplete")},
		"incomplete observation":        {set(wind+".worstObservation.category", "incomplete")},
		"unknown absence cause":         {set(precip+".absences.0.cause", "timeout")},
		"unknown indicator":             {set(wind+".indicator", "snow_level")},
		"unprojected variable":          {set(point+".effectivePoints.0.variable", "relative_humidity")},
		"snow warning at run level":     {set("evaluation.forecast.warnings.0.code", "snow_level_near_point")},
		"stale run warning in a window": {set(candidate+".warnings.0.code", "stale_run")},

		// Scalars, ranges and formats.
		"padded token":             {set("publicationToken", "P5aKjvKlT1sjHvduj6S9giabpB2jNz3CSRKf2lfnAG=")},
		"short token":              {set("publicationToken", "P5aKjvKlT1sjHvduj6S9giabpB2jNz3CSRKf2lfnAG")},
		"standard alphabet token":  {set("publicationToken", "P5aKjvKlT1sjHvduj6S9giabpB2jNz3CSRKf2lfn+GY")},
		"zero duration hours":      {set("evaluationDurationHours", 0)},
		"fractional duration":      {set("evaluationDurationHours", 4.5)},
		"empty policy version":     {set("evaluation.policyVersion", "")},
		"consultation not instant": {set("consultedAt", "2026-10-02")},
		"window start not instant": {set(candidate+".start", "tomorrow")},
		"solar date as instant":    {set(daylight+".absences.0.solarDate", instantText)},
		"zero point order":         {set(precip+".absences.0.pointOrder", 0)},
		"sixth point order":        {set(candidate+".snowReadings.0.pointOrder", 6)},
		"latitude out of range":    {set(point+".forecastCoordinate.latitude", 91)},
		"longitude out of range":   {set(point+".effectivePoints.0.coordinate.longitude", -181)},
		"string snow level":        {set(candidate+".snowReadings.0.levelMeters", "650")},
	}
	for name, mutations := range tests {
		t.Run(name, func(t *testing.T) {
			if err := schema.VisitJSON(readyWith(t, mutations...)); err == nil {
				t.Fatal("expected the response to be rejected")
			}
		})
	}
}

// TestGeneratedRouteEvaluationModelsRoundTrip proves the officially generated
// Go models keep every member and union variant of valid documents.
func TestGeneratedRouteEvaluationModelsRoundTrip(t *testing.T) {
	schema := loadSchema(t, "RouteEvaluationResponse")
	tests := map[string]struct {
		mutations []mutation
		variant   any
	}{
		"ready":                {variant: api.ReadyEvaluation{}},
		"no promoted run":      {mutations: []mutation{setJSON("evaluation", `{"status": "no_forecast", "reason": "no_promoted_run"}`)}, variant: api.NoForecastEvaluation{}},
		"no horizon":           {mutations: []mutation{setJSON("evaluation", noHorizonEvaluation)}, variant: api.NoForecastEvaluation{}},
		"unsupported duration": {mutations: []mutation{setJSON("evaluation", `{"status": "unsupported_duration", "maximumDurationHours": 12}`)}, variant: api.UnsupportedDurationEvaluation{}},
		"temporary failure":    {mutations: []mutation{setJSON("evaluation", `{"status": "temporary_failure"}`)}, variant: api.TemporaryFailureEvaluation{}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			want := readyWith(t, test.mutations...)
			source, err := json.Marshal(want)
			if err != nil {
				t.Fatalf("encode fixture: %v", err)
			}

			var model api.RouteEvaluationResponse
			if err := json.Unmarshal(source, &model); err != nil {
				t.Fatalf("decode into generated model: %v", err)
			}
			variant, err := model.Evaluation.ValueByDiscriminator()
			if err != nil {
				t.Fatalf("resolve outcome variant: %v", err)
			}
			if reflect.TypeOf(variant) != reflect.TypeOf(test.variant) {
				t.Fatalf("outcome variant = %T, want %T", variant, test.variant)
			}

			encoded, err := json.Marshal(model)
			if err != nil {
				t.Fatalf("encode generated model: %v", err)
			}
			got := decode(t, string(encoded))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("round trip changed the document:\ngot  %s\nwant %s", encoded, source)
			}
			if err := schema.VisitJSON(got); err != nil {
				t.Fatalf("round-tripped document is invalid: %v", err)
			}
		})
	}
}

// decodeModel decodes a fixture document into the generated response model.
func decodeModel(t *testing.T, document any) api.RouteEvaluationResponse {
	t.Helper()
	source, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("encode fixture: %v", err)
	}
	var model api.RouteEvaluationResponse
	if err := json.Unmarshal(source, &model); err != nil {
		t.Fatalf("decode into generated model: %v", err)
	}
	return model
}

func readyWindow(t *testing.T) api.CandidateWindow {
	t.Helper()
	ready, err := decodeModel(t, readyWith(t)).Evaluation.AsReadyEvaluation()
	if err != nil {
		t.Fatalf("decode ready outcome: %v", err)
	}
	return ready.Candidates[0]
}

// The generated nested unions must resolve typed variants, so a generator
// change cannot silently flatten them.

func TestGeneratedWindLimitingConditionKeepsZeroDirection(t *testing.T) {
	limiting, err := readyWindow(t).LimitingCondition.ValueByDiscriminator()
	if err != nil {
		t.Fatalf("resolve limiting condition: %v", err)
	}
	wind, ok := limiting.(api.WindObservation)
	if !ok || wind.WindDirectionDegrees == nil || *wind.WindDirectionDegrees != 0 || wind.Value != 42 {
		t.Fatalf("limiting condition = %#v, want wind with zero direction", limiting)
	}
}

func TestGeneratedDaylightAbsenceKeepsSolarDate(t *testing.T) {
	value, err := readyWindow(t).Indicators[3].Absences[0].ValueByDiscriminator()
	if err != nil {
		t.Fatalf("resolve daylight absence: %v", err)
	}
	if absence, ok := value.(api.DaylightAbsence); !ok || absence.SolarDate.String() != "2026-10-02" {
		t.Fatalf("daylight absence = %#v, want solar date 2026-10-02", value)
	}
}

func TestGeneratedNoForecastResolvesReasonVariant(t *testing.T) {
	model := decodeModel(t, readyWith(t, setJSON("evaluation", noHorizonEvaluation)))
	noForecast, err := model.Evaluation.AsNoForecastEvaluation()
	if err != nil {
		t.Fatalf("decode no forecast outcome: %v", err)
	}
	reason, err := noForecast.ValueByDiscriminator()
	if err != nil {
		t.Fatalf("resolve no forecast reason: %v", err)
	}
	if horizon, ok := reason.(api.NoHorizonEvaluation); !ok || len(horizon.Points) != 3 || horizon.Candidates == nil {
		t.Fatalf("no forecast variant = %#v, want no horizon with points and candidates", reason)
	}
}
