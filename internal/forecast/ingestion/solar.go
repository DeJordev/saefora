package ingestion

import (
	"context"
	"fmt"

	"github.com/DeJordev/saefora/internal/forecast"
)

// ingestSolar fetches and stores solar information for the civil dates
// response's own ValidInstants confirmed, after a successful atmospheric
// pass. A non-nil outcome.Err never invalidates the atmospheric result it is
// attached to: the caller always returns (result, nil) regardless of this
// outcome.
func ingestSolar(ctx context.Context, target forecast.TargetReference, solarProvider forecast.SolarProvider, valueStore ValueStore, response forecast.NumericForecast) forecast.SolarIngestOutcome {
	start, end, ok := forecast.SolarCoverageRange(response)
	if !ok {
		return forecast.SolarIngestOutcome{}
	}

	days, absences, err := solarProvider.FetchSolar(ctx, target.Point, start, end)
	if err != nil {
		return forecast.SolarIngestOutcome{Err: fmt.Errorf("fetch solar: %w", err)}
	}

	var outcome forecast.SolarIngestOutcome
	outcome.Days, outcome.Err = storeSolarDays(ctx, valueStore, target, days)
	if outcome.Err != nil {
		return outcome
	}
	outcome.Absences, outcome.Err = storeSolarAbsences(ctx, valueStore, target, absences)
	return outcome
}

// storeSolarDays stores days in order and returns how many it stored before
// any failure.
func storeSolarDays(ctx context.Context, valueStore ValueStore, target forecast.TargetReference, days []forecast.SolarDay) (int, error) {
	stored := 0
	for _, day := range days {
		if err := ctx.Err(); err != nil {
			return stored, fmt.Errorf("store solar days: %w", err)
		}
		if day.Point != target.Point {
			return stored, fmt.Errorf("store solar day: point does not match target")
		}
		if err := valueStore.StoreSolarDay(ctx, target.Revision, day); err != nil {
			return stored, fmt.Errorf("store solar day: %w", err)
		}
		stored++
	}
	return stored, nil
}

// storeSolarAbsences stores absences in order and returns how many it stored
// before any failure.
func storeSolarAbsences(ctx context.Context, valueStore ValueStore, target forecast.TargetReference, absences []forecast.SolarAbsence) (int, error) {
	stored := 0
	for _, absence := range absences {
		if err := ctx.Err(); err != nil {
			return stored, fmt.Errorf("store solar absences: %w", err)
		}
		if absence.Point != target.Point {
			return stored, fmt.Errorf("store solar absence: point does not match target")
		}
		if err := valueStore.StoreSolarAbsence(ctx, target.Revision, absence); err != nil {
			return stored, fmt.Errorf("store solar absence: %w", err)
		}
		stored++
	}
	return stored, nil
}
