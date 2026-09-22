package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// StoreSolarDay implements forecast.ValueStore.
func (s *ValueStore) StoreSolarDay(ctx context.Context, revision forecast.TargetRevisionID, day forecast.SolarDay) error {
	if err := ingestion.ValidateTargetRevisionID(revision); err != nil {
		return err
	}
	if err := ingestion.ValidateSolarDay(day); err != nil {
		return err
	}

	if err := s.queries.UpsertForecastSolarDay(ctx, generated.UpsertForecastSolarDayParams{
		TargetRevisionID: int64(revision),
		CivilDate:        toDate(day.Date),
		Sunrise:          toTimestamptz(day.Sunrise),
		SolarNoon:        toTimestamptz(day.SolarNoon),
		Sunset:           toTimestamptz(day.Sunset),
		DurationSeconds:  int32(day.Duration / time.Second),
		SourceField:      day.Provenance.SourceField,
		SourceVersion:    day.Provenance.SourceVersion,
	}); err != nil {
		return fmt.Errorf("upsert forecast solar day: %w", err)
	}
	return nil
}

// StoreSolarAbsence implements forecast.ValueStore.
func (s *ValueStore) StoreSolarAbsence(ctx context.Context, revision forecast.TargetRevisionID, absence forecast.SolarAbsence) error {
	if err := ingestion.ValidateTargetRevisionID(revision); err != nil {
		return err
	}
	if err := ingestion.ValidateSolarAbsence(absence); err != nil {
		return err
	}

	if err := s.queries.UpsertForecastSolarAbsence(ctx, generated.UpsertForecastSolarAbsenceParams{
		TargetRevisionID: int64(revision),
		CivilDate:        toDate(absence.Date),
		Cause:            string(absence.Cause),
		Detail:           absence.Detail,
	}); err != nil {
		return fmt.Errorf("upsert forecast solar absence: %w", err)
	}
	return nil
}

// toDate converts a civil date to its UTC-midnight pgtype.Date
// representation. The zero CivilDate (the CauseTargetError sentinel) maps
// to Go's zero time.Time ('0001-01-01'), matching the migration's
// documented sentinel — time.Date(0, 0, 0, ...) would otherwise normalize
// to '-0001-11-30', a different value.
func toDate(d forecast.CivilDate) pgtype.Date {
	if d == (forecast.CivilDate{}) {
		return pgtype.Date{Time: time.Time{}, Valid: true}
	}
	return pgtype.Date{Time: time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC), Valid: true}
}
