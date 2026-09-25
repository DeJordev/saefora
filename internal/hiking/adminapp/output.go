package adminapp

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/DeJordev/saefora/internal/hiking"
)

func writeResult(w io.Writer, result hiking.Result) {
	fmt.Fprintf(w, "policy=%s model=%s grid=%s run=%s age=%s\n",
		result.PolicyVersion, result.Model, result.Grid, utc(result.ModelRun), result.RunAge)
	for _, warning := range result.Warnings {
		fmt.Fprintf(w, "warning: code=%s age=%s\n", warning.Code, warning.Age)
	}
	for _, point := range result.Points {
		writePoint(w, point)
	}
	if result.EmptyReason != "" {
		fmt.Fprintf(w, "empty: %s\n", result.EmptyReason)
	}
	for _, window := range result.Windows {
		writeWindow(w, window)
	}
}

func writePoint(w io.Writer, point hiking.PointResult) {
	altitude := "-"
	if point.Altitude != nil {
		altitude = fmt.Sprintf("%g m", *point.Altitude)
	}
	if point.Reference.Source == hiking.SourceCoordinate {
		fmt.Fprintf(w, "point: order=%d cell_center=%g,%g altitude=%s\n",
			point.Order+1, point.Reference.Coordinate.Latitude, point.Reference.Coordinate.Longitude, altitude)
	} else {
		fmt.Fprintf(w, "point: order=%d revision=%d requested=%g,%g altitude=%s\n",
			point.Order+1, point.Reference.TargetRevision, point.Reference.Coordinate.Latitude,
			point.Reference.Coordinate.Longitude, altitude)
	}
	for _, effective := range point.EffectivePoints {
		fmt.Fprintf(w, "effective_point: order=%d variable=%s coordinate=%g,%g\n", point.Order+1,
			effective.Variable, effective.Coordinate.Latitude, effective.Coordinate.Longitude)
	}
}

func writeWindow(w io.Writer, window hiking.Window) {
	indicators := make([]string, 0, len(window.Indicators))
	for _, indicator := range window.Indicators {
		indicators = append(indicators, fmt.Sprintf("%s=%s", indicator.Indicator, indicator.Category))
	}
	limit := "-"
	if window.LimitingCondition != nil {
		limit = observation(*window.LimitingCondition)
	}
	fmt.Fprintf(w, "window: start=%s end=%s category=%s indicators=%s limiting=%s\n",
		utc(window.Start), utc(window.End), window.Category, strings.Join(indicators, ","), limit)
	for _, indicator := range window.Indicators {
		for _, absence := range indicator.Absences {
			writeAbsence(w, absence)
		}
	}
	for _, absence := range window.SnowAbsences {
		writeAbsence(w, absence)
	}
	for _, warning := range window.Warnings {
		fmt.Fprintf(w, "warning: code=%s point=%d instant=%s lowest_level=%g m\n",
			warning.Code, warning.PointOrder+1, utc(warning.Instant), warning.LowestLevel)
	}
}

func observation(o hiking.ConditionObservation) string {
	value := "-"
	if o.Value != nil {
		unit := map[hiking.Indicator]string{
			hiking.IndicatorPrecipitation: "mm", hiking.IndicatorWind: "km/h", hiking.IndicatorTemperature: "°C",
		}[o.Indicator]
		value = fmt.Sprintf("%g%s", *o.Value, unit)
	}
	text := fmt.Sprintf("%s:point=%d:instant=%s:value=%s", o.Indicator, o.PointOrder+1, utc(o.Instant), value)
	if o.WindDirection != nil {
		text += fmt.Sprintf(":direction=%g°", *o.WindDirection)
	}
	if o.Indicator == hiking.IndicatorDaylight && o.Sunrise != nil && o.Sunset != nil {
		text += fmt.Sprintf(":sunrise=%s:sunset=%s", utc(*o.Sunrise), utc(*o.Sunset))
	}
	return text
}

func writeAbsence(w io.Writer, absence hiking.ConditionAbsence) {
	when := "instant=" + utc(absence.Instant)
	if absence.Indicator == hiking.IndicatorDaylight {
		when = fmt.Sprintf("solar_day=%04d-%02d-%02d", absence.SolarDate.Year, absence.SolarDate.Month, absence.SolarDate.Day)
	}
	fmt.Fprintf(w, "absence: indicator=%s point=%d %s cause=%s\n",
		absence.Indicator, absence.PointOrder+1, when, absence.Cause)
}

func utc(t time.Time) string { return t.UTC().Format(time.RFC3339) }
