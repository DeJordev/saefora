package meteosix

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// TestNormalizersRecordEveryPerInstantRejection pins the exact absence each
// value normalizer records for an instant it cannot normalize, and that it
// produces nothing for it.
func TestNormalizersRecordEveryPerInstantRejection(t *testing.T) {
	requested := forecast.Point{Longitude: -8.5, Latitude: 43.2}
	effective := forecast.Point{Longitude: -8.49, Latitude: 43.21}
	instant := "2026-09-22T01:00:00Z"
	validInstant := time.Date(2026, 9, 22, 1, 0, 0, 0, time.UTC)
	run, badRun := "2026-09-22T00:00:00Z", "yesterday"
	number := json.RawMessage(`10`)

	scalar := func(raw numericValue) (int, []forecast.NumericAbsence) {
		values, absences := normalizeScalarValues("temperature", scalarMappings["temperature"], []numericValue{raw}, requested, effective)
		return len(values), absences
	}
	wind := func(raw numericValue) (int, []forecast.NumericAbsence) {
		values, absences := normalizeWindValues([]numericValue{raw}, requested, effective)
		return len(values), absences
	}
	sky := func(raw numericValue) (int, []forecast.NumericAbsence) {
		conditions, absences := normalizeSkyStateValues([]numericValue{raw}, requested, effective)
		return len(conditions), absences
	}
	rejected := func(field string, at time.Time, detail string) forecast.NumericAbsence {
		return forecast.NumericAbsence{Cause: forecast.CauseNormalizationRejected, SourceField: field, RequestedPoint: requested, ValidInstant: at, Detail: detail}
	}
	absent := func(field string) forecast.NumericAbsence {
		return forecast.NumericAbsence{Cause: forecast.CauseSourceAbsent, SourceField: field, RequestedPoint: requested, ValidInstant: validInstant}
	}

	cases := []struct {
		name      string
		normalize func(numericValue) (int, []forecast.NumericAbsence)
		raw       numericValue
		want      forecast.NumericAbsence
	}{
		{"scalar model run", scalar, numericValue{TimeInstant: instant, ModelRun: &badRun, Value: number}, rejected("temperature", validInstant, detailInvalidTimestamp)},
		{"scalar null value", scalar, numericValue{TimeInstant: instant, ModelRun: &run, Value: json.RawMessage(`null`)}, absent("temperature")},
		{"wind valid instant", wind, numericValue{TimeInstant: "later", ModelRun: &run, ModuleValue: number, DirectionValue: number}, rejected(windSourceField, time.Time{}, detailInvalidTimestamp)},
		{"wind model run", wind, numericValue{TimeInstant: instant, ModelRun: &badRun, ModuleValue: number, DirectionValue: number}, rejected(windSourceField, validInstant, detailInvalidTimestamp)},
		{"wind module", wind, numericValue{TimeInstant: instant, ModelRun: &run, ModuleValue: json.RawMessage(`"fast"`), DirectionValue: number}, rejected(windSourceField, validInstant, detailInvalidType)},
		{"wind direction", wind, numericValue{TimeInstant: instant, ModelRun: &run, ModuleValue: number, DirectionValue: json.RawMessage(`"north"`)}, rejected(windSourceField, validInstant, detailInvalidType)},
		{"sky valid instant", sky, numericValue{TimeInstant: "later", ModelRun: &run, Value: json.RawMessage(`"SUNNY"`)}, rejected(skyStateSourceField, time.Time{}, detailInvalidTimestamp)},
		{"sky model run", sky, numericValue{TimeInstant: instant, ModelRun: &badRun, Value: json.RawMessage(`"SUNNY"`)}, rejected(skyStateSourceField, validInstant, detailInvalidTimestamp)},
		{"sky code type", sky, numericValue{TimeInstant: instant, ModelRun: &run, Value: number}, rejected(skyStateSourceField, validInstant, detailInvalidType)},
		{"sky null code", sky, numericValue{TimeInstant: instant, ModelRun: &run, Value: json.RawMessage(`null`)}, absent(skyStateSourceField)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			produced, absences := tc.normalize(tc.raw)
			if produced != 0 || !reflect.DeepEqual(absences, []forecast.NumericAbsence{tc.want}) {
				t.Fatalf("produced %d, absences %+v; want none and %+v", produced, absences, tc.want)
			}
		})
	}
}

func TestNormalizeNumericRejectsAnUndecodableResponse(t *testing.T) {
	_, _, _, err := NormalizeNumeric(NumericBatch{PointCount: 1, RawResponse: []byte(`{`)}, []Point{{Longitude: -8.5, Latitude: 43.2}})
	if err == nil {
		t.Fatal("expected an undecodable response to fail the batch")
	}
}
