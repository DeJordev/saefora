package meteosix

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// absentInstant reports whether raw is the documented "no data for this
// hour" shape. It checks only ModelRun: the manual guarantees modelRun and
// every value field are null together for an absent hour, so a null
// ModelRun alone is trusted as sufficient signal. This is a deliberate
// trust boundary, not an oversight — see
// TestNormalizeNumericTreatsNullModelRunAsSourceAbsentEvenWith(A|Wind)Value(s)
// for the reviewed decision it locks in: an (undocumented,
// contract-violating) response that nulls modelRun but still carries a
// value is still classified source_absent, never normalized from the
// orphaned value.
func absentInstant(raw numericValue) bool {
	return raw.ModelRun == nil
}

// isJSONNull reports whether raw is an explicit JSON null (or an absent
// key, decoded as an empty RawMessage).
func isJSONNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

// decodeFiniteFloat decodes raw into a float64. It returns a nil value and
// empty detail for an explicit JSON null (the caller decides what null
// means for that field). A decode failure returns detailNonFiniteNumber
// when the JSON token was a numeric literal (an overflowing literal such as
// 1e400, which Go's json package rejects with a decode error rather than
// saturating to ±Inf — verified against the standard library, not assumed)
// and detailInvalidType for any other type mismatch. A successful decode
// is always finite: Go's json package cannot produce NaN or Inf from valid
// JSON input, so no separate finiteness check is needed after success.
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
	return value, ""
}

// valueInstants parses raw's valid instant and model run. When the valid
// instant is rejected, the instant is absent, or its model run is rejected,
// it returns instead the absence to record for raw.
func valueInstants(raw numericValue, sourceField string, requestedPoint forecast.Point, absent bool) (validInstant, modelRun time.Time, absence *forecast.NumericAbsence) {
	validInstant, rejected := parseNumericInstant(raw.TimeInstant, sourceField, requestedPoint, time.Time{})
	if rejected != nil {
		return time.Time{}, time.Time{}, rejected
	}
	if absent {
		sourceAbsent := sourceAbsentInstant(sourceField, requestedPoint, validInstant)
		return time.Time{}, time.Time{}, &sourceAbsent
	}
	modelRun, rejected = parseNumericInstant(*raw.ModelRun, sourceField, requestedPoint, validInstant)
	if rejected != nil {
		return time.Time{}, time.Time{}, rejected
	}
	return validInstant, modelRun, nil
}

// wrfValue builds one WRF 1 km value; sourceField becomes its provenance.
func wrfValue(sourceField string, modelRun, validInstant time.Time, variable forecast.CanonicalVariable, unit forecast.Unit, value float64, requestedPoint, effectivePoint forecast.Point) forecast.NumericValue {
	return forecast.NumericValue{
		Model:          wrfModel,
		Grid:           wrf1KmGrid,
		ModelRun:       modelRun,
		ValidInstant:   validInstant,
		Variable:       variable,
		Unit:           unit,
		Value:          value,
		RequestedPoint: requestedPoint,
		EffectivePoint: effectivePoint,
		Provenance:     newProvenance(sourceField),
	}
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
		validInstant, modelRun, absence := valueInstants(raw, sourceField, requestedPoint, absentInstant(raw))
		if absence != nil {
			absences = append(absences, *absence)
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

		results = append(results, wrfValue(sourceField, modelRun, validInstant, mapping.variable, mapping.unit, *value, requestedPoint, effectivePoint))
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
		absent := absentInstant(raw) || isJSONNull(raw.ModuleValue) || isJSONNull(raw.DirectionValue)
		validInstant, modelRun, absence := valueInstants(raw, windSourceField, requestedPoint, absent)
		if absence != nil {
			absences = append(absences, *absence)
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

		results = append(results,
			wrfValue(windSourceField, modelRun, validInstant, forecast.VariableWindSpeed, forecast.UnitMetresPerSecond, *moduleValue/windToMetresPerSecond, requestedPoint, effectivePoint),
			wrfValue(windSourceField, modelRun, validInstant, forecast.VariableWindDirection, forecast.UnitDegrees, *directionValue, requestedPoint, effectivePoint),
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
		validInstant, modelRun, absence := valueInstants(raw, skyStateSourceField, requestedPoint, absentInstant(raw))
		if absence != nil {
			absences = append(absences, *absence)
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

// iso8601HourOffsetLayout accepts hour-only offsets (e.g. "+01") observed on
// the tail of MeteoSIX horizons alongside full RFC 3339 offsets.
const iso8601HourOffsetLayout = "2006-01-02T15:04:05Z07"

// parseMeteoSIXInstant parses a MeteoSIX timestamp with a mandatory timezone
// offset. MeteoSIX documents RFC 3339 instants, yet occasionally emits
// ISO-8601 hour-only offsets ("+01" without ":00") on the horizon tail.
func parseMeteoSIXInstant(raw string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		parsed, err = time.Parse(iso8601HourOffsetLayout, raw)
		if err != nil {
			return time.Time{}, err
		}
	}
	return parsed.UTC(), nil
}

// parseNumericInstant parses one of a value's MeteoSIX instants (timeInstant
// or modelRun). knownInstant is the zero time.Time when parsing timeInstant
// itself (not yet known), or the already-parsed ValidInstant when parsing
// modelRun, so a rejection can carry it when available.
func parseNumericInstant(raw, sourceField string, requestedPoint forecast.Point, knownInstant time.Time) (time.Time, *forecast.NumericAbsence) {
	parsed, err := parseMeteoSIXInstant(raw)
	if err != nil {
		return time.Time{}, &forecast.NumericAbsence{
			Cause:          forecast.CauseNormalizationRejected,
			SourceField:    sourceField,
			RequestedPoint: requestedPoint,
			ValidInstant:   knownInstant,
			Detail:         detailInvalidTimestamp,
		}
	}
	return parsed, nil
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
