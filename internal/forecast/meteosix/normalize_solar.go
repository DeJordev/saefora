package meteosix

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
)

const (
	solarSourceField = "solar"

	// detailInvalidDuration is the safe diagnostic code for a solar day whose
	// duration field does not match the documented "Xh Xm" format.
	detailInvalidDuration = "invalid_duration"
)

type solarFeatureCollection struct {
	Features []solarFeature `json:"features"`
}

type solarFeature struct {
	Properties *solarProperties   `json:"properties"`
	Exception  *providerException `json:"exception"`
}

type solarProperties struct {
	Days []solarDayBlock `json:"days"`
}

// solarDayBlock is one day of a location's solar response. TimePeriod
// identifies the calendar day itself; Variables holds the "solar" variable
// when the source returned it (manual §4.5 documents a day that returns no
// data as simply carrying no matching variable).
type solarDayBlock struct {
	TimePeriod solarTimePeriod `json:"timePeriod"`
	Variables  []solarVariable `json:"variables"`
}

type solarTimePeriod struct {
	Begin solarTimeInstant `json:"begin"`
}

type solarTimeInstant struct {
	TimeInstant string `json:"timeInstant"`
}

// solarVariable is MeteoSIX's "solar" variable object (manual §8.4). Unlike a
// numeric variable, it carries no model, grid, units or effective-point
// geometry: the source always answers the exact requested point (§8.5).
type solarVariable struct {
	Name     string `json:"name"`
	Sunrise  string `json:"sunrise"`
	Midday   string `json:"midday"`
	Sunset   string `json:"sunset"`
	Duration string `json:"duration"`
}

// NormalizeSolar decodes one successful SolarBatch's raw response into
// normalized solar days and absences. points must be the exact, ordered
// point slice the batch was requested with (batch.PointCount entries); the
// i-th response feature is associated with points[i].
//
// A malformed day or a documented provider absence/error excludes only its
// own day or point and is reported as a forecast.SolarAbsence; every
// unaffected sibling day still normalizes. error is reserved for structural
// conditions that make the whole batch unusable: a point-count mismatch or
// fewer response features than points.
func NormalizeSolar(batch SolarBatch, points []Point) ([]forecast.SolarDay, []forecast.SolarAbsence, error) {
	if len(points) != batch.PointCount {
		return nil, nil, fmt.Errorf("meteosix: normalize solar: got %d points, batch reports %d", len(points), batch.PointCount)
	}

	var collection solarFeatureCollection
	if err := json.Unmarshal(batch.RawResponse, &collection); err != nil {
		return nil, nil, fmt.Errorf("meteosix: normalize solar: decode response: %w", err)
	}
	if len(collection.Features) < len(points) {
		return nil, nil, fmt.Errorf("meteosix: normalize solar: got %d features, expected at least %d", len(collection.Features), len(points))
	}

	var days []forecast.SolarDay
	var absences []forecast.SolarAbsence

	for i, point := range points {
		requestedPoint := forecast.Point{Longitude: point.Longitude, Latitude: point.Latitude}
		feature := collection.Features[i]

		if feature.Exception != nil {
			absences = append(absences, forecast.SolarAbsence{
				Cause:  forecast.CauseTargetError,
				Point:  requestedPoint,
				Detail: feature.Exception.Code,
			})
			continue
		}
		if feature.Properties == nil {
			continue
		}

		for _, dayBlock := range feature.Properties.Days {
			dayValues, dayAbsences := normalizeSolarDay(dayBlock, requestedPoint)
			days = append(days, dayValues...)
			absences = append(absences, dayAbsences...)
		}
	}

	return days, absences, nil
}

// normalizeSolarDay decodes one day block for one point. On success, exactly
// one SolarDay is returned; otherwise exactly one SolarAbsence is.
func normalizeSolarDay(block solarDayBlock, requestedPoint forecast.Point) ([]forecast.SolarDay, []forecast.SolarAbsence) {
	// The day's own timePeriod.begin is parsed first and unconditionally: a
	// malformed day identity is a defect in the day itself, not "no data for
	// this day", regardless of whether a "solar" variable is also present.
	date, err := parseCivilDateFromTimeInstant(block.TimePeriod.Begin.TimeInstant)
	if err != nil {
		return nil, []forecast.SolarAbsence{rejectedSolarDay(requestedPoint, forecast.CivilDate{}, detailInvalidTimestamp)}
	}

	variable, found := findSolarVariable(block.Variables)
	if !found {
		return nil, []forecast.SolarAbsence{{Cause: forecast.CauseSourceAbsent, Point: requestedPoint, Date: date}}
	}

	sunrise, midday, sunset, err := parseSolarInstants(variable.Sunrise, variable.Midday, variable.Sunset)
	if err != nil {
		return nil, []forecast.SolarAbsence{rejectedSolarDay(requestedPoint, date, detailInvalidTimestamp)}
	}
	duration, err := parseSolarDuration(variable.Duration)
	if err != nil {
		return nil, []forecast.SolarAbsence{rejectedSolarDay(requestedPoint, date, detailInvalidDuration)}
	}

	return []forecast.SolarDay{{
		Point:      requestedPoint,
		Date:       date,
		Sunrise:    sunrise.UTC(),
		SolarNoon:  midday.UTC(),
		Sunset:     sunset.UTC(),
		Duration:   duration,
		Provenance: forecast.Provenance{SourceField: solarSourceField, SourceVersion: sourceContractVersion},
	}}, nil
}

func rejectedSolarDay(point forecast.Point, date forecast.CivilDate, detail string) forecast.SolarAbsence {
	return forecast.SolarAbsence{Cause: forecast.CauseNormalizationRejected, Point: point, Date: date, Detail: detail}
}

func findSolarVariable(variables []solarVariable) (solarVariable, bool) {
	for _, variable := range variables {
		if variable.Name == solarSourceField {
			return variable, true
		}
	}
	return solarVariable{}, false
}

// parseCivilDateFromTimeInstant derives a day's CivilDate from its
// timePeriod.begin instant (the first instant of the day, manual §4.5).
func parseCivilDateFromTimeInstant(raw string) (forecast.CivilDate, error) {
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return forecast.CivilDate{}, err
	}

	utc := parsed.UTC()
	return forecast.CivilDate{Year: utc.Year(), Month: utc.Month(), Day: utc.Day()}, nil
}

// parseSolarInstants parses a variable's three RFC3339 instants, returning
// the first error encountered (the caller reports the same
// normalization_rejected absence regardless of which instant failed).
func parseSolarInstants(sunrise, midday, sunset string) (sunriseTime, middayTime, sunsetTime time.Time, err error) {
	if sunriseTime, err = time.Parse(time.RFC3339, sunrise); err != nil {
		return
	}
	if middayTime, err = time.Parse(time.RFC3339, midday); err != nil {
		return
	}
	sunsetTime, err = time.Parse(time.RFC3339, sunset)
	return
}

// parseSolarDuration parses the documented "Xh Xm" format (manual §8.4,
// e.g. "14h 2m"). Any other shape, including a negative component or extra
// leading/trailing content, is rejected. fmt.Sscanf alone would not catch
// trailing content: it stops as soon as the format is satisfied and never
// requires the whole string to be consumed, so the round-trip reformat below
// is what actually enforces the exact "Xh Xm" shape.
func parseSolarDuration(raw string) (time.Duration, error) {
	var hours, minutes int
	if n, err := fmt.Sscanf(raw, "%dh %dm", &hours, &minutes); err != nil || n != 2 {
		return 0, fmt.Errorf("meteosix: invalid solar duration %q", raw)
	}
	if hours < 0 || minutes < 0 || fmt.Sprintf("%dh %dm", hours, minutes) != raw {
		return 0, fmt.Errorf("meteosix: invalid solar duration %q", raw)
	}

	return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute, nil
}
