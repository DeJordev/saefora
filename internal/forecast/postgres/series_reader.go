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

// PromotedRunTime reads the model reference time with a single local query.
func (r *SeriesReader) PromotedRunTime(ctx context.Context, model, grid string) (*time.Time, error) {
	row, err := generated.New(r.pool).GetPromotedForecastReadRun(ctx, generated.GetPromotedForecastReadRunParams{
		Model: model, Grid: grid,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read promoted forecast run time: %w", err)
	}
	referenceTime := fromReadInstant(row.ModelRun)
	return &referenceTime, nil
}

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

	run := readRun{id: row.ID, modelRun: fromReadInstant(row.ModelRun)}
	series, err := readRunSeries(ctx, queries, model, grid, []readRun{run}, revisions)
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

	run := readRun{id: row.ID, modelRun: fromReadInstant(row.ModelRun)}
	series, err := readRunSeries(ctx, queries, model, grid, []readRun{run}, []forecast.TargetRevisionID{revision})
	if err != nil {
		return reads.Series{}, fmt.Errorf("read exact forecast: %w", err)
	}
	return series[0], nil
}

// ReadRange implements reads.SeriesReader. The page's run identities and
// rows are read in one read snapshot.
func (r *SeriesReader) ReadRange(ctx context.Context, query reads.RunRange) (reads.RunPage, error) {
	if err := reads.ValidateRangeRequest(query); err != nil {
		return reads.RunPage{}, err
	}
	tx, err := beginReadSnapshot(ctx, r.pool)
	if err != nil {
		return reads.RunPage{}, fmt.Errorf("begin range forecast read: %w", err)
	}
	defer releaseReadSnapshot(ctx, tx)

	queries := generated.New(tx)
	if err := checkRangeSubjects(ctx, queries, query); err != nil {
		return reads.RunPage{}, err
	}
	runs, next, err := listRangeRuns(ctx, queries, query)
	if err != nil {
		return reads.RunPage{}, err
	}
	if len(runs) == 0 {
		return reads.RunPage{}, nil
	}
	series, err := readRunSeries(ctx, queries, query.Model, query.Grid, runs, []forecast.TargetRevisionID{query.Revision})
	if err != nil {
		return reads.RunPage{}, fmt.Errorf("read forecast run range: %w", err)
	}
	return reads.RunPage{Series: series, Next: next}, nil
}

// checkRangeSubjects tells an unknown model/grid or revision apart from a
// range that merely has no eligible run.
func checkRangeSubjects(ctx context.Context, queries *generated.Queries, query reads.RunRange) error {
	_, err := queries.GetPromotedForecastReadRun(ctx, generated.GetPromotedForecastReadRunParams{Model: query.Model, Grid: query.Grid})
	if errors.Is(err, pgx.ErrNoRows) {
		return reads.ErrNoPromotedRun
	}
	if err != nil {
		return fmt.Errorf("read promoted forecast run: %w", err)
	}
	exists, err := queries.ForecastReadRevisionExists(ctx, int64(query.Revision))
	if err != nil {
		return fmt.Errorf("check forecast target revision: %w", err)
	}
	if !exists {
		return reads.ErrUnknownTargetRevision
	}
	return nil
}

// listRangeRuns returns up to query.Limit eligible runs older than the
// query's cursor (when set) and the cursor for the next page. It lists one
// extra run to know whether a next page exists, so the last page never
// points to an empty one.
func listRangeRuns(ctx context.Context, queries *generated.Queries, query reads.RunRange) ([]readRun, reads.RunCursor, error) {
	after, err := reads.DecodeRunCursor(query.After)
	if err != nil {
		return nil, "", err
	}
	before := pgtype.Timestamptz{}
	if query.After != "" {
		before = toTimestamptz(after)
	}
	rows, err := queries.ListEligibleForecastReadRuns(ctx, generated.ListEligibleForecastReadRunsParams{
		Model:     query.Model,
		Grid:      query.Grid,
		FromRun:   toTimestamptz(query.From),
		ToRun:     toTimestamptz(query.To),
		BeforeRun: before,
		RunLimit:  int32(query.Limit + 1),
	})
	if err != nil {
		return nil, "", fmt.Errorf("list eligible forecast runs: %w", err)
	}
	var next reads.RunCursor
	if len(rows) > query.Limit {
		rows = rows[:query.Limit]
		next = reads.EncodeRunCursor(fromReadInstant(rows[len(rows)-1].ModelRun))
	}
	runs := make([]readRun, len(rows))
	for i, row := range rows {
		runs[i] = readRun{id: row.ID, modelRun: fromReadInstant(row.ModelRun)}
	}
	return runs, next, nil
}

// readRun is a run of the read's model and grid that the read resolved.
type readRun struct {
	id       int64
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
