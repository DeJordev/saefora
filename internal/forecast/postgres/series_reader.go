package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
	"github.com/DeJordev/saefora/internal/forecast/reads"
)

// SeriesReader implements reads.SeriesReader over the normalized archive,
// the run pointers and the sync pass snapshots.
type SeriesReader struct {
	pool *pgxpool.Pool
}

// NewSeriesReader builds a SeriesReader over pool.
func NewSeriesReader(pool *pgxpool.Pool) *SeriesReader {
	return &SeriesReader{pool: pool}
}

var _ reads.SeriesReader = (*SeriesReader)(nil)

// ReadCurrent implements reads.SeriesReader. The promoted pointer and every
// row are read in one read snapshot, so a promotion committing meanwhile
// yields either the old run or the new one.
func (r *SeriesReader) ReadCurrent(ctx context.Context, model, grid string, revisions []forecast.TargetRevisionID) (reads.Snapshot, error) {
	if err := reads.ValidateCurrentRequest(model, grid, revisions); err != nil {
		return reads.Snapshot{}, err
	}
	tx, err := beginReadSnapshot(ctx, r.pool)
	if err != nil {
		return reads.Snapshot{}, fmt.Errorf("begin current forecast read: %w", err)
	}
	defer releaseReadSnapshot(ctx, tx)

	queries := generated.New(tx)
	row, err := queries.GetPromotedForecastReadRun(ctx, generated.GetPromotedForecastReadRunParams{Model: model, Grid: grid})
	if errors.Is(err, pgx.ErrNoRows) {
		return reads.Snapshot{}, reads.ErrNoPromotedRun
	}
	if err != nil {
		return reads.Snapshot{}, fmt.Errorf("read promoted forecast run: %w", err)
	}

	run := readRun{id: row.ID, model: model, grid: grid, modelRun: fromReadInstant(row.ModelRun)}
	series, err := readRunSeries(ctx, queries, run, revisions)
	if err != nil {
		return reads.Snapshot{}, fmt.Errorf("read current forecast: %w", err)
	}
	return reads.Snapshot{Model: model, Grid: grid, ModelRun: run.modelRun, Series: series}, nil
}

// ReadExact implements reads.SeriesReader. The run must meet the promotion
// rule in the same read snapshot its rows are read from.
func (r *SeriesReader) ReadExact(ctx context.Context, model, grid string, modelRun time.Time, revision forecast.TargetRevisionID) (reads.Series, error) {
	if err := reads.ValidateExactRequest(model, grid, modelRun, revision); err != nil {
		return reads.Series{}, err
	}
	tx, err := beginReadSnapshot(ctx, r.pool)
	if err != nil {
		return reads.Series{}, fmt.Errorf("begin exact forecast read: %w", err)
	}
	defer releaseReadSnapshot(ctx, tx)

	queries := generated.New(tx)
	row, err := queries.GetEligibleForecastReadRun(ctx, generated.GetEligibleForecastReadRunParams{
		Model: model, Grid: grid, ModelRun: toTimestamptz(modelRun),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return reads.Series{}, reads.ErrRunNotFound
	}
	if err != nil {
		return reads.Series{}, fmt.Errorf("read eligible forecast run: %w", err)
	}

	run := readRun{id: row.ID, model: model, grid: grid, modelRun: fromReadInstant(row.ModelRun)}
	series, err := readRunSeries(ctx, queries, run, []forecast.TargetRevisionID{revision})
	if err != nil {
		return reads.Series{}, fmt.Errorf("read exact forecast: %w", err)
	}
	return series[0], nil
}

// readRun is the run identity a read resolved.
type readRun struct {
	id       int64
	model    string
	grid     string
	modelRun time.Time
}

// coverageOf derives a revision's coverage from its recorded attempts for a
// run. A pending attempt is not a recorded one.
func coverageOf(anySucceeded, anyFailed bool) reads.Coverage {
	switch {
	case anySucceeded:
		return reads.CoverageAttempted
	case anyFailed:
		return reads.CoverageAttemptFailed
	default:
		return reads.CoverageNotAttempted
	}
}

// fromReadInstant returns t in UTC, mapping the zero-time sentinel stored
// for an absence without a known instant back to time.Time{}.
func fromReadInstant(t pgtype.Timestamptz) time.Time {
	if t.Time.IsZero() {
		return time.Time{}
	}
	return t.Time.UTC()
}

// fromReadDate is the inverse of toDate: the '0001-01-01' sentinel maps back
// to the zero CivilDate.
func fromReadDate(d pgtype.Date) forecast.CivilDate {
	if d.Time.IsZero() {
		return forecast.CivilDate{}
	}
	return forecast.CivilDate{Year: d.Time.Year(), Month: d.Time.Month(), Day: d.Time.Day()}
}
