package ingestion

import (
	"context"
	"fmt"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/operations"
)

// IngestTarget fetches, normalizes and archives one active target's numeric
// forecast. Raw response retention is diagnostic-only; normalized values are
// written through the existing ValueStore contract and may be replayed
// idempotently by its database implementation.
func IngestTarget(
	ctx context.Context,
	target forecast.TargetReference,
	provider forecast.NumericProvider,
	solarProvider forecast.SolarProvider,
	rawStore RawResponseStore,
	valueStore ValueStore,
	clock forecast.Clock,
) (forecast.IngestTargetResult, error) {
	if ctx == nil {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: context must not be nil")
	}
	if !target.Active() {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: target reference is inactive")
	}
	if err := forecast.ValidateTargetInput("forecast-core", "ingest", target.Point); err != nil {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: invalid target: %w", err)
	}
	if target.Revision <= 0 {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: target revision must be positive")
	}
	if provider == nil || solarProvider == nil || rawStore == nil || valueStore == nil || clock == nil {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: dependencies must not be nil")
	}

	response, err := provider.FetchNumeric(ctx, target.Point)
	if err != nil {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: fetch numeric forecast: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: fetch numeric forecast: %w", err)
	}
	if err := validateNumericForecast(response, target.Point); err != nil {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: validate numeric forecast: %w", err)
	}

	artifact := RawResponseArtifact{
		Model:       response.Model,
		Grid:        response.Grid,
		ModelRun:    response.ModelRun,
		RetrievedAt: clock(),
		Response:    response.RawResponse,
	}
	if _, err := rawStore.Store(ctx, artifact); err != nil {
		return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: store raw response: %w: %w", operations.ErrPersistence, err)
	}

	corrections := 0
	for _, value := range response.Values {
		if err := ctx.Err(); err != nil {
			return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: store numeric values: %w", err)
		}
		corrected, err := valueStore.StoreValue(ctx, target.Revision, value)
		if err != nil {
			return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: store numeric value: %w: %w", operations.ErrPersistence, err)
		}
		if corrected {
			corrections++
		}
	}
	for _, condition := range response.SkyConditions {
		if err := ctx.Err(); err != nil {
			return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: store sky conditions: %w", err)
		}
		corrected, err := valueStore.StoreSkyCondition(ctx, target.Revision, condition)
		if err != nil {
			return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: store sky condition: %w: %w", operations.ErrPersistence, err)
		}
		if corrected {
			corrections++
		}
	}
	rejected := 0
	for _, absence := range response.Absences {
		if err := ctx.Err(); err != nil {
			return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: store absences: %w", err)
		}
		if err := valueStore.StoreAbsence(ctx, target.Revision, response.Model, response.Grid, response.ModelRun, absence); err != nil {
			return forecast.IngestTargetResult{}, fmt.Errorf("ingest forecast target: store absence: %w: %w", operations.ErrPersistence, err)
		}
		if absence.Cause == forecast.CauseNormalizationRejected {
			rejected++
		}
	}

	result := forecast.IngestTargetResult{
		TargetRevision: target.Revision,
		Model:          response.Model,
		Grid:           response.Grid,
		ModelRun:       response.ModelRun,
		BatchesFetched: 1,
		RawArtifacts:   1,
		NumericValues:  len(response.Values),
		SkyConditions:  len(response.SkyConditions),
		Corrections:    corrections,
		Absences:       len(response.Absences),
		Rejected:       rejected,
		Solar:          ingestSolar(ctx, target, solarProvider, valueStore, response),
	}
	return result, nil
}

// ingestSolar fetches and stores solar information for the civil dates
// response's own ValidInstants confirmed, after a successful atmospheric
// pass. A non-nil outcome.Err never invalidates the atmospheric result it is
// attached to: the caller always returns (result, nil) regardless of this
// outcome (SPEC.md "Solar information"; ADR 0033).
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
	for _, day := range days {
		if err := ctx.Err(); err != nil {
			outcome.Err = fmt.Errorf("store solar days: %w", err)
			return outcome
		}
		if day.Point != target.Point {
			outcome.Err = fmt.Errorf("store solar day: point does not match target")
			return outcome
		}
		if err := valueStore.StoreSolarDay(ctx, target.Revision, day); err != nil {
			outcome.Err = fmt.Errorf("store solar day: %w", err)
			return outcome
		}
		outcome.Days++
	}
	for _, absence := range absences {
		if err := ctx.Err(); err != nil {
			outcome.Err = fmt.Errorf("store solar absences: %w", err)
			return outcome
		}
		if absence.Point != target.Point {
			outcome.Err = fmt.Errorf("store solar absence: point does not match target")
			return outcome
		}
		if err := valueStore.StoreSolarAbsence(ctx, target.Revision, absence); err != nil {
			outcome.Err = fmt.Errorf("store solar absence: %w", err)
			return outcome
		}
		outcome.Absences++
	}
	return outcome
}

// validateNumericForecast checks response before any storage effect. A
// response is valid whenever it carries at least one value, sky condition or
// absence (SPEC.md "Missing data"): a whole-point target_error, which
// produces only an absence, is a legitimate outcome, not a use-case failure.
// response.ModelRun is the zero time.Time exactly when no value or sky
// condition exists to have confirmed one.
func validateNumericForecast(response forecast.NumericForecast, requestedPoint forecast.Point) error {
	if response.Model == "" || response.Grid == "" {
		return fmt.Errorf("normalized response has incomplete run identity")
	}
	if len(response.RawResponse) == 0 {
		return fmt.Errorf("normalized response has empty raw body")
	}
	if len(response.Values) == 0 && len(response.SkyConditions) == 0 && len(response.Absences) == 0 {
		return fmt.Errorf("normalized response has no values")
	}
	if (len(response.Values) > 0 || len(response.SkyConditions) > 0) && response.ModelRun.IsZero() {
		return fmt.Errorf("normalized response has incomplete run identity")
	}
	for _, value := range response.Values {
		if value.Model != response.Model || value.Grid != response.Grid || !value.ModelRun.Equal(response.ModelRun) {
			return fmt.Errorf("numeric value has inconsistent run identity")
		}
		if value.RequestedPoint != requestedPoint {
			return fmt.Errorf("numeric value has inconsistent requested point")
		}
		if err := ValidateNumericValue(value); err != nil {
			return err
		}
	}
	for _, condition := range response.SkyConditions {
		if condition.Model != response.Model || condition.Grid != response.Grid || !condition.ModelRun.Equal(response.ModelRun) {
			return fmt.Errorf("sky condition has inconsistent run identity")
		}
		if condition.RequestedPoint != requestedPoint {
			return fmt.Errorf("sky condition has inconsistent requested point")
		}
		if err := ValidateSkyCondition(condition); err != nil {
			return err
		}
	}
	for _, absence := range response.Absences {
		if absence.RequestedPoint != requestedPoint {
			return fmt.Errorf("absence has inconsistent requested point")
		}
		if err := ValidateNumericAbsence(absence); err != nil {
			return err
		}
	}
	return nil
}
