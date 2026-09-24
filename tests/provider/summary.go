package provider

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

const statusNotRun = "not_run"

// Summary is the only evidence a smoke run reports. Its fields are an
// allowlist: counts, safe statuses, model identity and UTC instants. Adding a
// field that could carry a coordinate, URL, header, key or provider text
// would break the redaction contract.
type Summary struct {
	Outcome               Outcome
	NumericStatus         string
	SolarStatus           string
	Model                 string
	Grid                  string
	ModelRun              time.Time
	FirstValid            time.Time
	LastValid             time.Time
	HorizonHours          int
	StepHours             string
	ValuesByVariable      map[string]int
	AbsencesByCause       map[string]int
	EffectiveOffsetMetres int
	SolarDays             int
	SolarAbsences         int
	Retries               int64
	Duration              time.Duration
}

// String renders the summary as one line of space-separated key=value pairs
// in a fixed order. Empty values render as "-".
func (s Summary) String() string {
	fields := []struct{ key, value string }{
		{"outcome", string(s.Outcome)},
		{"numeric_status", s.NumericStatus},
		{"solar_status", s.SolarStatus},
		{"model", s.Model},
		{"grid", s.Grid},
		{"model_run", instant(s.ModelRun)},
		{"first_valid", instant(s.FirstValid)},
		{"last_valid", instant(s.LastValid)},
		{"horizon_hours", fmt.Sprint(s.HorizonHours)},
		{"step_hours", s.StepHours},
		{"values_by_variable", counts(s.ValuesByVariable)},
		{"absences_by_cause", counts(s.AbsencesByCause)},
		{"effective_offset_m", fmt.Sprint(s.EffectiveOffsetMetres)},
		{"solar_days", fmt.Sprint(s.SolarDays)},
		{"solar_absences", fmt.Sprint(s.SolarAbsences)},
		{"retries", fmt.Sprint(s.Retries)},
		{"duration_ms", fmt.Sprint(s.Duration.Milliseconds())},
	}
	rendered := make([]string, 0, len(fields))
	for _, field := range fields {
		value := field.value
		if value == "" {
			value = "-"
		}
		rendered = append(rendered, field.key+"="+value)
	}
	return strings.Join(rendered, " ")
}

func instant(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func counts(values map[string]int) string {
	parts := make([]string, 0, len(values))
	for _, key := range slices.Sorted(maps.Keys(values)) {
		parts = append(parts, fmt.Sprintf("%s:%d", key, values[key]))
	}
	return strings.Join(parts, ",")
}
