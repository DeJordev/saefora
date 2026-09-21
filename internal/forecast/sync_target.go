package forecast

import (
	"context"
	"fmt"
)

// IngestTarget fetches, normalizes and archives one active target's numeric
// forecast. Raw response retention is diagnostic-only; normalized values are
// written through the existing ValueStore contract and may be replayed
// idempotently by its database implementation.
func IngestTarget(
	ctx context.Context,
	target TargetReference,
	provider NumericProvider,
	rawStore RawResponseStore,
	valueStore ValueStore,
	clock Clock,
) (IngestTargetResult, error) {
	if ctx == nil {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: context must not be nil")
	}
	if !target.Active() {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: target reference is inactive")
	}
	if err := ValidateTargetInput("forecast-core", "ingest", target.Point); err != nil {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: invalid target: %w", err)
	}
	if target.Revision <= 0 {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: target revision must be positive")
	}
	if provider == nil || rawStore == nil || valueStore == nil || clock == nil {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: dependencies must not be nil")
	}

	response, err := provider.FetchNumeric(ctx, target.Point)
	if err != nil {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: fetch numeric forecast: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: fetch numeric forecast: %w", err)
	}
	if err := validateNumericForecast(response, target.Point); err != nil {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: validate numeric forecast: %w", err)
	}

	artifact := RawResponseArtifact{
		Model:       response.Model,
		Grid:        response.Grid,
		ModelRun:    response.ModelRun,
		RetrievedAt: clock(),
		Response:    response.RawResponse,
	}
	if _, err := rawStore.Store(ctx, artifact); err != nil {
		return IngestTargetResult{}, fmt.Errorf("ingest forecast target: store raw response: %w", err)
	}

	corrections := 0
	for _, value := range response.Values {
		if err := ctx.Err(); err != nil {
			return IngestTargetResult{}, fmt.Errorf("ingest forecast target: store numeric values: %w", err)
		}
		corrected, err := valueStore.StoreValue(ctx, target.Revision, value)
		if err != nil {
			return IngestTargetResult{}, fmt.Errorf("ingest forecast target: store numeric value: %w", err)
		}
		if corrected {
			corrections++
		}
	}
	for _, condition := range response.SkyConditions {
		if err := ctx.Err(); err != nil {
			return IngestTargetResult{}, fmt.Errorf("ingest forecast target: store sky conditions: %w", err)
		}
		corrected, err := valueStore.StoreSkyCondition(ctx, target.Revision, condition)
		if err != nil {
			return IngestTargetResult{}, fmt.Errorf("ingest forecast target: store sky condition: %w", err)
		}
		if corrected {
			corrections++
		}
	}
	for _, absence := range response.Absences {
		if err := ctx.Err(); err != nil {
			return IngestTargetResult{}, fmt.Errorf("ingest forecast target: store absences: %w", err)
		}
		if err := valueStore.StoreAbsence(ctx, target.Revision, response.Model, response.Grid, response.ModelRun, absence); err != nil {
			return IngestTargetResult{}, fmt.Errorf("ingest forecast target: store absence: %w", err)
		}
	}

	return IngestTargetResult{
		TargetRevision: target.Revision,
		BatchesFetched: 1,
		RawArtifacts:   1,
		NumericValues:  len(response.Values),
		SkyConditions:  len(response.SkyConditions),
		Corrections:    corrections,
		Absences:       len(response.Absences),
	}, nil
}

// validateNumericForecast checks response before any storage effect. A
// response is valid whenever it carries at least one value, sky condition or
// absence (SPEC.md "Missing data"): a whole-point target_error, which
// produces only an absence, is a legitimate outcome, not a use-case failure.
// response.ModelRun is the zero time.Time exactly when no value or sky
// condition exists to have confirmed one.
func validateNumericForecast(response NumericForecast, requestedPoint Point) error {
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
