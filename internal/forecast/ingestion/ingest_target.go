package ingestion

import (
	"context"
	"fmt"
	"time"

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
	if err := validateIngestInput(ctx, target, provider, solarProvider, rawStore, valueStore, clock); err != nil {
		return forecast.IngestTargetResult{}, err
	}
	response, err := fetchNumericForecast(ctx, provider, target.Point)
	if err != nil {
		return forecast.IngestTargetResult{}, err
	}
	if err := storeRawResponse(ctx, rawStore, response, clock()); err != nil {
		return forecast.IngestTargetResult{}, err
	}
	corrections, err := archiveValues(ctx, valueStore, target.Revision, response)
	if err != nil {
		return forecast.IngestTargetResult{}, err
	}
	rejected, err := archiveAbsences(ctx, valueStore, target.Revision, response)
	if err != nil {
		return forecast.IngestTargetResult{}, err
	}

	result := archivedResult(target.Revision, response, corrections, rejected)
	result.Solar = ingestSolar(ctx, target, solarProvider, valueStore, response)
	return result, nil
}

// archivedResult reports one fully archived numeric response: a single
// fetched batch and raw artifact.
func archivedResult(revision forecast.TargetRevisionID, response forecast.NumericForecast, corrections, rejected int) forecast.IngestTargetResult {
	return forecast.IngestTargetResult{
		TargetRevision: revision,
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
	}
}

func validateIngestInput(
	ctx context.Context,
	target forecast.TargetReference,
	provider forecast.NumericProvider,
	solarProvider forecast.SolarProvider,
	rawStore RawResponseStore,
	valueStore ValueStore,
	clock forecast.Clock,
) error {
	if ctx == nil {
		return fmt.Errorf("ingest forecast target: context must not be nil")
	}
	if !target.Active() {
		return fmt.Errorf("ingest forecast target: target reference is inactive")
	}
	if err := forecast.ValidateTargetInput("forecast-core", "ingest", target.Point); err != nil {
		return fmt.Errorf("ingest forecast target: invalid target: %w", err)
	}
	if target.Revision <= 0 {
		return fmt.Errorf("ingest forecast target: target revision must be positive")
	}
	if provider == nil || solarProvider == nil || rawStore == nil || valueStore == nil || clock == nil {
		return fmt.Errorf("ingest forecast target: dependencies must not be nil")
	}
	return nil
}

// fetchNumericForecast fetches point's forecast and validates it before any
// storage effect.
func fetchNumericForecast(ctx context.Context, provider forecast.NumericProvider, point forecast.Point) (forecast.NumericForecast, error) {
	response, err := provider.FetchNumeric(ctx, point)
	if err != nil {
		return forecast.NumericForecast{}, fmt.Errorf("ingest forecast target: fetch numeric forecast: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return forecast.NumericForecast{}, fmt.Errorf("ingest forecast target: fetch numeric forecast: %w", err)
	}
	if err := validateNumericForecast(response, point); err != nil {
		return forecast.NumericForecast{}, fmt.Errorf("ingest forecast target: validate numeric forecast: %w", err)
	}
	return response, nil
}

func storeRawResponse(ctx context.Context, rawStore RawResponseStore, response forecast.NumericForecast, retrievedAt time.Time) error {
	artifact := RawResponseArtifact{
		Model:       response.Model,
		Grid:        response.Grid,
		ModelRun:    response.ModelRun,
		RetrievedAt: retrievedAt,
		Response:    response.RawResponse,
	}
	if _, err := rawStore.Store(ctx, artifact); err != nil {
		return fmt.Errorf("ingest forecast target: store raw response: %w: %w", operations.ErrPersistence, err)
	}
	return nil
}

// archiveValues stores response's numeric values and sky conditions in
// order and returns how many corrected a previously stored one.
func archiveValues(ctx context.Context, valueStore ValueStore, revision forecast.TargetRevisionID, response forecast.NumericForecast) (int, error) {
	corrections := 0
	for _, value := range response.Values {
		if err := ctx.Err(); err != nil {
			return 0, fmt.Errorf("ingest forecast target: store numeric values: %w", err)
		}
		corrected, err := valueStore.StoreValue(ctx, revision, value)
		if err != nil {
			return 0, fmt.Errorf("ingest forecast target: store numeric value: %w: %w", operations.ErrPersistence, err)
		}
		if corrected {
			corrections++
		}
	}
	for _, condition := range response.SkyConditions {
		if err := ctx.Err(); err != nil {
			return 0, fmt.Errorf("ingest forecast target: store sky conditions: %w", err)
		}
		corrected, err := valueStore.StoreSkyCondition(ctx, revision, condition)
		if err != nil {
			return 0, fmt.Errorf("ingest forecast target: store sky condition: %w: %w", operations.ErrPersistence, err)
		}
		if corrected {
			corrections++
		}
	}
	return corrections, nil
}

// archiveAbsences stores response's absences under its run identity and
// returns how many the normalizer rejected.
func archiveAbsences(ctx context.Context, valueStore ValueStore, revision forecast.TargetRevisionID, response forecast.NumericForecast) (int, error) {
	rejected := 0
	for _, absence := range response.Absences {
		if err := ctx.Err(); err != nil {
			return 0, fmt.Errorf("ingest forecast target: store absences: %w", err)
		}
		if err := valueStore.StoreAbsence(ctx, revision, response.Model, response.Grid, response.ModelRun, absence); err != nil {
			return 0, fmt.Errorf("ingest forecast target: store absence: %w: %w", operations.ErrPersistence, err)
		}
		if absence.Cause == forecast.CauseNormalizationRejected {
			rejected++
		}
	}
	return rejected, nil
}

// validateNumericForecast checks response before any storage effect. A
// response is valid whenever it carries at least one value, sky condition or
// absence: a whole-point target_error, which
// produces only an absence, is a legitimate outcome, not a use-case failure.
// response.ModelRun is the zero time.Time exactly when no value or sky
// condition exists to have confirmed one.
func validateNumericForecast(response forecast.NumericForecast, requestedPoint forecast.Point) error {
	if err := validateForecastEnvelope(response); err != nil {
		return err
	}
	for _, value := range response.Values {
		if err := validateForecastValue(response, requestedPoint, value); err != nil {
			return err
		}
	}
	for _, condition := range response.SkyConditions {
		if err := validateForecastSkyCondition(response, requestedPoint, condition); err != nil {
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

// validateForecastEnvelope checks the response's own run identity, raw body
// and that it carries something to archive.
func validateForecastEnvelope(response forecast.NumericForecast) error {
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
	return nil
}

func validateForecastValue(response forecast.NumericForecast, requestedPoint forecast.Point, value forecast.NumericValue) error {
	if value.Model != response.Model || value.Grid != response.Grid || !value.ModelRun.Equal(response.ModelRun) {
		return fmt.Errorf("numeric value has inconsistent run identity")
	}
	if value.RequestedPoint != requestedPoint {
		return fmt.Errorf("numeric value has inconsistent requested point")
	}
	return ValidateNumericValue(value)
}

func validateForecastSkyCondition(response forecast.NumericForecast, requestedPoint forecast.Point, condition forecast.SkyCondition) error {
	if condition.Model != response.Model || condition.Grid != response.Grid || !condition.ModelRun.Equal(response.ModelRun) {
		return fmt.Errorf("sky condition has inconsistent run identity")
	}
	if condition.RequestedPoint != requestedPoint {
		return fmt.Errorf("sky condition has inconsistent requested point")
	}
	return ValidateSkyCondition(condition)
}
