package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// ValueStore implements ingestion.ValueStore against the FC-14
// forecast_values/forecast_sky_conditions schema.
type ValueStore struct {
	queries *generated.Queries
}

// NewValueStore builds a ValueStore over db, which may be a *pgxpool.Pool or
// any other generated.DBTX.
func NewValueStore(db generated.DBTX) *ValueStore {
	return &ValueStore{queries: generated.New(db)}
}

var _ ingestion.ValueStore = (*ValueStore)(nil)

// StoreValue implements ingestion.ValueStore.
func (s *ValueStore) StoreValue(ctx context.Context, revision forecast.TargetRevisionID, value forecast.NumericValue) (bool, error) {
	if err := ingestion.ValidateTargetRevisionID(revision); err != nil {
		return false, err
	}
	if err := ingestion.ValidateNumericValue(value); err != nil {
		return false, err
	}

	row, err := s.queries.UpsertForecastValue(ctx, generated.UpsertForecastValueParams{
		TargetRevisionID:   int64(revision),
		Model:              value.Model,
		Grid:               value.Grid,
		ModelRun:           toTimestamptz(value.ModelRun),
		ValidInstant:       toTimestamptz(value.ValidInstant),
		Variable:           string(value.Variable),
		Unit:               string(value.Unit),
		Value:              value.Value,
		EffectiveLatitude:  value.EffectivePoint.Latitude,
		EffectiveLongitude: value.EffectivePoint.Longitude,
		SourceField:        value.Provenance.SourceField,
		SourceVersion:      value.Provenance.SourceVersion,
	})
	if err != nil {
		return false, fmt.Errorf("upsert forecast value: %w", err)
	}
	return row.Existed && row.Touched, nil
}

// StoreSkyCondition implements ingestion.ValueStore.
func (s *ValueStore) StoreSkyCondition(ctx context.Context, revision forecast.TargetRevisionID, condition forecast.SkyCondition) (bool, error) {
	if err := ingestion.ValidateTargetRevisionID(revision); err != nil {
		return false, err
	}
	if err := ingestion.ValidateSkyCondition(condition); err != nil {
		return false, err
	}

	row, err := s.queries.UpsertForecastSkyCondition(ctx, generated.UpsertForecastSkyConditionParams{
		TargetRevisionID:   int64(revision),
		Model:              condition.Model,
		Grid:               condition.Grid,
		ModelRun:           toTimestamptz(condition.ModelRun),
		ValidInstant:       toTimestamptz(condition.ValidInstant),
		Code:               condition.Code,
		EffectiveLatitude:  condition.EffectivePoint.Latitude,
		EffectiveLongitude: condition.EffectivePoint.Longitude,
		SourceField:        condition.Provenance.SourceField,
		SourceVersion:      condition.Provenance.SourceVersion,
	})
	if err != nil {
		return false, fmt.Errorf("upsert forecast sky condition: %w", err)
	}
	return row.Existed && row.Touched, nil
}

// StoreAbsence implements ingestion.ValueStore.
func (s *ValueStore) StoreAbsence(ctx context.Context, revision forecast.TargetRevisionID, model, grid string, modelRun time.Time, absence forecast.NumericAbsence) error {
	if err := ingestion.ValidateTargetRevisionID(revision); err != nil {
		return err
	}
	if model == "" {
		return ingestion.ArchiveValidationError{Reason: "model must not be blank"}
	}
	if grid == "" {
		return ingestion.ArchiveValidationError{Reason: "grid must not be blank"}
	}
	if err := ingestion.ValidateNumericAbsence(absence); err != nil {
		return err
	}

	if err := s.queries.UpsertForecastValueAbsence(ctx, generated.UpsertForecastValueAbsenceParams{
		TargetRevisionID: int64(revision),
		Model:            model,
		Grid:             grid,
		ModelRun:         toTimestamptz(modelRun),
		ValidInstant:     toTimestamptz(absence.ValidInstant),
		SourceField:      absence.SourceField,
		Cause:            string(absence.Cause),
		Detail:           absence.Detail,
	}); err != nil {
		return fmt.Errorf("upsert forecast value absence: %w", err)
	}
	return nil
}
