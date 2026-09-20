package meteosix

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// absentInstant reports whether raw is the documented "no data for this
// hour" shape: modelRun is null alongside every value field.
func absentInstant(raw numericValue) bool {
	return raw.ModelRun == nil
}

// isJSONNull reports whether raw is an explicit JSON null (or an absent
// key, decoded as an empty RawMessage).
func isJSONNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

// decodeFiniteFloat decodes raw into a finite float64. It returns a nil
// value and empty detail for an explicit JSON null (the caller decides what
// null means for that field). A decode failure returns detailNonFiniteNumber
// when the JSON token was a numeric literal (an overflowing literal such as
// 1e400, which Go's json package rejects rather than saturating to ±Inf) and
// detailInvalidType for any other type mismatch. A successfully decoded but
// non-finite value is also detailNonFiniteNumber, as defence in depth.
func decodeFiniteFloat(raw json.RawMessage) (value *float64, detail string) {
	if isJSONNull(raw) {
		return nil, ""
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && strings.HasPrefix(typeErr.Value, "number") {
			return nil, detailNonFiniteNumber
		}
		return nil, detailInvalidType
	}
	if value != nil && (math.IsNaN(*value) || math.IsInf(*value, 0)) {
		return nil, detailNonFiniteNumber
	}
	return value, ""
}

func normalizeScalarValues(
	sourceField string,
	mapping scalarMapping,
	rawValues []numericValue,
	requestedPoint, effectivePoint forecast.Point,
) ([]forecast.NumericValue, []forecast.NumericAbsence) {
	results := make([]forecast.NumericValue, 0, len(rawValues))
	var absences []forecast.NumericAbsence

	for _, raw := range rawValues {
		validInstant, ok, rejected := parseTimeInstant(raw.TimeInstant, sourceField, requestedPoint)
		if rejected != nil {
			absences = append(absences, *rejected)
			continue
		}
		if !ok {
			continue
		}

		if absentInstant(raw) {
			absences = append(absences, sourceAbsentInstant(sourceField, requestedPoint, validInstant))
			continue
		}

		modelRun, rejected := parseModelRun(*raw.ModelRun, sourceField, requestedPoint, validInstant)
		if rejected != nil {
			absences = append(absences, *rejected)
			continue
		}

		value, detail := decodeFiniteFloat(raw.Value)
		if detail != "" {
			absences = append(absences, rejectedInstant(sourceField, requestedPoint, validInstant, detail))
			continue
		}
		if value == nil {
			absences = append(absences, sourceAbsentInstant(sourceField, requestedPoint, validInstant))
			continue
		}

		results = append(results, forecast.NumericValue{
			Model:          wrfModel,
			Grid:           wrf1KmGrid,
			ModelRun:       modelRun,
			ValidInstant:   validInstant,
			Variable:       mapping.variable,
			Unit:           mapping.unit,
			Value:          *value,
			RequestedPoint: requestedPoint,
			EffectivePoint: effectivePoint,
			Provenance:     newProvenance(sourceField),
		})
	}
	return results, absences
}

func normalizeWindValues(
	rawValues []numericValue,
	requestedPoint, effectivePoint forecast.Point,
) ([]forecast.NumericValue, []forecast.NumericAbsence) {
	results := make([]forecast.NumericValue, 0, len(rawValues)*2)
	var absences []forecast.NumericAbsence

	for _, raw := range rawValues {
		validInstant, ok, rejected := parseTimeInstant(raw.TimeInstant, windSourceField, requestedPoint)
		if rejected != nil {
			absences = append(absences, *rejected)
			continue
		}
		if !ok {
			continue
		}

		if absentInstant(raw) || isJSONNull(raw.ModuleValue) || isJSONNull(raw.DirectionValue) {
			absences = append(absences, sourceAbsentInstant(windSourceField, requestedPoint, validInstant))
			continue
		}

		modelRun, rejected := parseModelRun(*raw.ModelRun, windSourceField, requestedPoint, validInstant)
		if rejected != nil {
			absences = append(absences, *rejected)
			continue
		}

		moduleValue, detail := decodeFiniteFloat(raw.ModuleValue)
		if detail != "" {
			absences = append(absences, rejectedInstant(windSourceField, requestedPoint, validInstant, detail))
			continue
		}
		directionValue, detail := decodeFiniteFloat(raw.DirectionValue)
		if detail != "" {
			absences = append(absences, rejectedInstant(windSourceField, requestedPoint, validInstant, detail))
			continue
		}
		// Both were already proven non-null above, so decodeFiniteFloat
		// cannot have returned a nil value alongside an empty detail here.

		provenance := newProvenance(windSourceField)
		results = append(results,
			forecast.NumericValue{
				Model:          wrfModel,
				Grid:           wrf1KmGrid,
				ModelRun:       modelRun,
				ValidInstant:   validInstant,
				Variable:       forecast.VariableWindSpeed,
				Unit:           forecast.UnitMetresPerSecond,
				Value:          *moduleValue / windToMetresPerSecond,
				RequestedPoint: requestedPoint,
				EffectivePoint: effectivePoint,
				Provenance:     provenance,
			},
			forecast.NumericValue{
				Model:          wrfModel,
				Grid:           wrf1KmGrid,
				ModelRun:       modelRun,
				ValidInstant:   validInstant,
				Variable:       forecast.VariableWindDirection,
				Unit:           forecast.UnitDegrees,
				Value:          *directionValue,
				RequestedPoint: requestedPoint,
				EffectivePoint: effectivePoint,
				Provenance:     provenance,
			},
		)
	}
	return results, absences
}

func normalizeSkyStateValues(
	rawValues []numericValue,
	requestedPoint, effectivePoint forecast.Point,
) ([]forecast.SkyCondition, []forecast.NumericAbsence) {
	results := make([]forecast.SkyCondition, 0, len(rawValues))
	var absences []forecast.NumericAbsence

	for _, raw := range rawValues {
		validInstant, ok, rejected := parseTimeInstant(raw.TimeInstant, skyStateSourceField, requestedPoint)
		if rejected != nil {
			absences = append(absences, *rejected)
			continue
		}
		if !ok {
			continue
		}

		if absentInstant(raw) {
			absences = append(absences, sourceAbsentInstant(skyStateSourceField, requestedPoint, validInstant))
			continue
		}

		modelRun, rejected := parseModelRun(*raw.ModelRun, skyStateSourceField, requestedPoint, validInstant)
		if rejected != nil {
			absences = append(absences, *rejected)
			continue
		}

		var code *string
		if err := json.Unmarshal(raw.Value, &code); err != nil {
			absences = append(absences, rejectedInstant(skyStateSourceField, requestedPoint, validInstant, detailInvalidType))
			continue
		}
		if code == nil {
			absences = append(absences, sourceAbsentInstant(skyStateSourceField, requestedPoint, validInstant))
			continue
		}

		results = append(results, forecast.SkyCondition{
			Model:          wrfModel,
			Grid:           wrf1KmGrid,
			ModelRun:       modelRun,
			ValidInstant:   validInstant,
			Code:           *code,
			RequestedPoint: requestedPoint,
			EffectivePoint: effectivePoint,
			Provenance:     newProvenance(skyStateSourceField),
		})
	}
	return results, absences
}

func newProvenance(sourceField string) forecast.Provenance {
	return forecast.Provenance{SourceField: sourceField, SourceVersion: sourceContractVersion}
}

// parseTimeInstant parses a value's always-present timeInstant. ok is false
// only alongside a non-nil rejected, signalling the caller to skip this
// instant entirely (it never appears alongside a nil rejected and false).
func parseTimeInstant(raw, sourceField string, requestedPoint forecast.Point) (instant time.Time, ok bool, rejected *forecast.NumericAbsence) {
	instant, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, false, &forecast.NumericAbsence{
			Cause:          forecast.CauseNormalizationRejected,
			SourceField:    sourceField,
			RequestedPoint: requestedPoint,
			Detail:         detailInvalidTimestamp,
		}
	}
	return instant.UTC(), true, nil
}

// parseModelRun parses a value's modelRun once absentInstant has already
// ruled out the null-modelRun absence shape.
func parseModelRun(raw, sourceField string, requestedPoint forecast.Point, validInstant time.Time) (time.Time, *forecast.NumericAbsence) {
	modelRun, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, &forecast.NumericAbsence{
			Cause:          forecast.CauseNormalizationRejected,
			SourceField:    sourceField,
			RequestedPoint: requestedPoint,
			ValidInstant:   validInstant,
			Detail:         detailInvalidTimestamp,
		}
	}
	return modelRun.UTC(), nil
}

func sourceAbsentInstant(sourceField string, requestedPoint forecast.Point, validInstant time.Time) forecast.NumericAbsence {
	return forecast.NumericAbsence{
		Cause:          forecast.CauseSourceAbsent,
		SourceField:    sourceField,
		RequestedPoint: requestedPoint,
		ValidInstant:   validInstant,
	}
}

func rejectedInstant(sourceField string, requestedPoint forecast.Point, validInstant time.Time, detail string) forecast.NumericAbsence {
	return forecast.NumericAbsence{
		Cause:          forecast.CauseNormalizationRejected,
		SourceField:    sourceField,
		RequestedPoint: requestedPoint,
		ValidInstant:   validInstant,
		Detail:         detail,
	}
}
