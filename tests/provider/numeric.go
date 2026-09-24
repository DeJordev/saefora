package provider

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

// checkNumeric fills the numeric part of summary and returns every hard
// assertion that failed. The adapter has already rejected divergent model
// runs; normalization turns a wrong model, grid, unit, timestamp or geometry
// into a normalization_rejected absence, so such absences are drift.
func checkNumeric(numeric forecast.NumericForecast, summary *Summary) []string {
	summary.Model = numeric.Model
	summary.Grid = numeric.Grid
	summary.ModelRun = numeric.ModelRun

	var failures []string
	if numeric.ModelRun.IsZero() {
		failures = append(failures, "numeric response confirmed no model run")
	}
	if !instantsAreUTC(numeric.RawResponse) {
		failures = append(failures, "numeric response instants are not UTC")
	}

	covered := make(map[string]bool, len(approvedSourceFields))
	instants, offset := observeValues(numeric, covered, summary)
	failures = append(failures, checkAbsences(numeric.Absences, covered, summary)...)
	for _, field := range approvedSourceFields {
		if !covered[field] {
			failures = append(failures, "source field "+field+" missing")
		}
	}

	summary.EffectiveOffsetMetres = int(math.Round(offset/10) * 10)
	if offset > maxEffectiveOffsetMetres {
		failures = append(failures, fmt.Sprintf("effective point %d m away exceeds %d m", summary.EffectiveOffsetMetres, maxEffectiveOffsetMetres))
	}
	describeSchedule(instants, summary)
	return failures
}

// observeValues marks the source fields that produced values or sky
// conditions, counts them and returns their valid instants and the largest
// requested-to-effective distance in metres.
func observeValues(numeric forecast.NumericForecast, covered map[string]bool, summary *Summary) ([]time.Time, float64) {
	summary.ValuesByVariable = make(map[string]int)
	var instants []time.Time
	offset := 0.0
	observe := func(sourceField string, valid time.Time, effective forecast.Point) {
		covered[sourceField] = true
		summary.ValuesByVariable[sourceField]++
		instants = append(instants, valid)
		offset = math.Max(offset, distanceMetres(ReferencePoint, effective))
	}
	for _, value := range numeric.Values {
		observe(value.Provenance.SourceField, value.ValidInstant, value.EffectivePoint)
	}
	for _, condition := range numeric.SkyConditions {
		observe(condition.Provenance.SourceField, condition.ValidInstant, condition.EffectivePoint)
	}
	return instants, offset
}

// checkAbsences counts absences by cause and marks their source fields as
// covered. Only source_absent is an expected gap; a rejected block or an
// unserved point is drift. A target_error detail is the provider's exception
// code and a rejected block may carry an unvalidated field name, so neither
// reaches the failure text; rejection details are the normalizer's own codes.
func checkAbsences(absences []forecast.NumericAbsence, covered map[string]bool, summary *Summary) []string {
	summary.AbsencesByCause = make(map[string]int)
	var failures []string
	for _, absence := range absences {
		covered[absence.SourceField] = true
		summary.AbsencesByCause[string(absence.Cause)]++
		switch absence.Cause {
		case forecast.CauseTargetError:
			failures = append(failures, "numeric target_error")
		case forecast.CauseNormalizationRejected:
			failures = append(failures, fmt.Sprintf("numeric %s %s (%s)", absence.Cause, approvedFieldOrUnrecognized(absence.SourceField), absence.Detail))
		}
	}
	return failures
}

func approvedFieldOrUnrecognized(sourceField string) string {
	if slices.Contains(approvedSourceFields, sourceField) {
		return sourceField
	}
	return "unrecognized"
}

// describeSchedule records the informative schedule fields. Run hour,
// horizon and step are source expectations, not guarantees, so they never
// fail the smoke.
func describeSchedule(instants []time.Time, summary *Summary) {
	slices.SortFunc(instants, time.Time.Compare)
	instants = slices.CompactFunc(instants, time.Time.Equal)
	if len(instants) == 0 {
		return
	}
	summary.FirstValid = instants[0]
	summary.LastValid = instants[len(instants)-1]
	if !summary.ModelRun.IsZero() {
		summary.HorizonHours = int(summary.LastValid.Sub(summary.ModelRun).Hours())
	}
	summary.StepHours = stepHours(instants)
}

// stepHours returns the common spacing of sorted, distinct instants in whole
// hours, or "irregular" when the spacing varies.
func stepHours(instants []time.Time) string {
	if len(instants) < 2 {
		return ""
	}
	step := instants[1].Sub(instants[0])
	for i := 2; i < len(instants); i++ {
		if instants[i].Sub(instants[i-1]) != step {
			return "irregular"
		}
	}
	return fmt.Sprintf("%g", step.Hours())
}

// instantsAreUTC proves the provider honoured tz=UTC: normalization converts
// any offset to UTC, so only the raw strings show which zone was served. It
// requires at least one timeInstant or modelRun and a zero offset on each.
// The raw bytes are scanned here and never reach any output.
func instantsAreUTC(raw []byte) bool {
	var document any
	if err := json.Unmarshal(raw, &document); err != nil {
		return false
	}
	scan := utcScan{utc: true}
	scan.walk(document)
	return scan.utc && scan.checked > 0
}

// utcScan counts the string timeInstant and modelRun fields of a decoded
// JSON document and records whether each has a zero offset.
type utcScan struct {
	checked int
	utc     bool
}

func (s *utcScan) walk(node any) {
	switch typed := node.(type) {
	case map[string]any:
		for key, child := range typed {
			if text, ok := child.(string); ok && (key == "timeInstant" || key == "modelRun") {
				s.check(text)
				continue
			}
			s.walk(child)
		}
	case []any:
		for _, child := range typed {
			s.walk(child)
		}
	}
}

func (s *utcScan) check(instant string) {
	s.checked++
	parsed, err := time.Parse(time.RFC3339, instant)
	if _, offset := parsed.Zone(); err != nil || offset != 0 {
		s.utc = false
	}
}

// distanceMetres is the haversine great-circle distance between two WGS 84
// points on a spherical Earth, precise enough for a 1 km grid check.
func distanceMetres(a, b forecast.Point) float64 {
	const earthRadiusMetres = 6371008.8
	toRadians := func(degrees float64) float64 { return degrees * math.Pi / 180 }
	dLat := toRadians(b.Latitude - a.Latitude)
	dLon := toRadians(b.Longitude - a.Longitude)
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(toRadians(a.Latitude))*math.Cos(toRadians(b.Latitude))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusMetres * math.Asin(math.Sqrt(h))
}
