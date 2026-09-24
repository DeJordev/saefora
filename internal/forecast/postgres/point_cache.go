package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/forecast/ingestion"
	"github.com/DeJordev/saefora/internal/forecast/postgres/generated"
)

// ErrPointCacheStorage identifies an internal point-cache persistence failure.
var ErrPointCacheStorage = errors.New("forecast: point cache storage failed")

type pointCacheStorageError struct{ cause error }

func (e pointCacheStorageError) Error() string        { return ErrPointCacheStorage.Error() }
func (e pointCacheStorageError) Unwrap() error        { return e.cause }
func (e pointCacheStorageError) Is(target error) bool { return target == ErrPointCacheStorage }

// PointCacheStore persists immutable point-query generations independently of
// the monitored forecast archive.
type PointCacheStore struct {
	db generated.DBTX
}

// CurrentObservedRun returns the current model/grid run, if one has been
// observed. It does not acquire a lock or keep a transaction open.
func (s *PointCacheStore) CurrentObservedRun(ctx context.Context, model, grid string) (forecast.ObservedRunIdentity, bool, error) {
	if model == "" || grid == "" {
		return forecast.ObservedRunIdentity{}, false, fmt.Errorf("read observed forecast run: model and grid must not be blank")
	}
	row, err := generated.New(s.db).GetObservedForecastRunIdentity(ctx, generated.GetObservedForecastRunIdentityParams{Model: model, Grid: grid})
	if errors.Is(err, pgx.ErrNoRows) {
		return forecast.ObservedRunIdentity{}, false, nil
	}
	if err != nil {
		return forecast.ObservedRunIdentity{}, false, pointCacheStorageError{cause: err}
	}
	return forecast.ObservedRunIdentity{ID: forecast.RunID(row.ID), ModelRun: row.ModelRun.Time}, true, nil
}

// NewPointCacheStore builds a point-cache adapter over a pool or transaction.
func NewPointCacheStore(db generated.DBTX) *PointCacheStore {
	return &PointCacheStore{db: db}
}

func beginPointCacheTx(ctx context.Context, db generated.DBTX) (pgx.Tx, error) {
	tx, err := beginForecastTx(ctx, db)
	if err != nil {
		return nil, pointCacheStorageError{cause: err}
	}
	return tx, nil
}

// Fill writes a complete immutable generation in one transaction. A caller
// that loses the unique-key race receives the committed winning generation.
func (s *PointCacheStore) Fill(ctx context.Context, generation forecast.PointGeneration) (forecast.PointGeneration, error) {
	normalized, err := normalizePointGeneration(generation)
	if err != nil {
		return forecast.PointGeneration{}, err
	}
	tx, err := beginPointCacheTx(ctx, s.db)
	if err != nil {
		return forecast.PointGeneration{}, err
	}
	defer tx.Rollback(ctx)
	queries := generated.New(tx)

	if err := lockGenerationRun(ctx, queries, normalized); err != nil {
		return forecast.PointGeneration{}, err
	}
	inserted, err := queries.InsertForecastPointGeneration(ctx, generated.InsertForecastPointGenerationParams{
		RunID: int64(normalized.RunID), EastingIndex: normalized.Cell.EastingIndex, NorthingIndex: normalized.Cell.NorthingIndex,
	})
	if err != nil {
		return forecast.PointGeneration{}, pointCacheStorageError{cause: err}
	}
	if inserted == 0 {
		return s.raceWinner(ctx, tx, normalized)
	}
	if err := storePointGeneration(ctx, queries, normalized); err != nil {
		return forecast.PointGeneration{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return forecast.PointGeneration{}, pointCacheStorageError{cause: err}
	}
	return normalized, nil
}

// lockGenerationRun holds the observed-run row for generation's run and
// rejects a run that is no longer current or that its values do not match.
func lockGenerationRun(ctx context.Context, queries *generated.Queries, generation forecast.PointGeneration) error {
	run, err := queries.LockCurrentObservedForecastRun(ctx, int64(generation.RunID))
	if errors.Is(err, pgx.ErrNoRows) {
		return forecast.ErrStalePointGeneration
	}
	if err != nil {
		return pointCacheStorageError{cause: err}
	}
	if run.CurrentRunID != int64(generation.RunID) {
		return forecast.ErrStalePointGeneration
	}
	return validateGenerationRun(generation, run.Model, run.Grid, run.ModelRun.Time)
}

// raceWinner abandons tx after another caller committed generation's cell
// first, and returns that committed generation.
func (s *PointCacheStore) raceWinner(ctx context.Context, tx pgx.Tx, generation forecast.PointGeneration) (forecast.PointGeneration, error) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return forecast.PointGeneration{}, pointCacheStorageError{cause: err}
	}
	winner, hit, err := s.Get(ctx, generation.RunID, generation.Cell)
	if err != nil {
		return forecast.PointGeneration{}, err
	}
	if !hit {
		return forecast.PointGeneration{}, forecast.ErrStalePointGeneration
	}
	return winner, nil
}

// storePointGeneration writes the children of generation's just-inserted
// header.
func storePointGeneration(ctx context.Context, queries *generated.Queries, generation forecast.PointGeneration) error {
	header, err := queries.GetForecastPointGeneration(ctx, generated.GetForecastPointGenerationParams{
		RunID: int64(generation.RunID), EastingIndex: generation.Cell.EastingIndex, NorthingIndex: generation.Cell.NorthingIndex,
	})
	if err != nil {
		return pointCacheStorageError{cause: err}
	}
	return storePointGenerationChildren(ctx, queries, header.ID, generation)
}

// Get returns a cache hit only while run is the current observed run. The
// shared observed-row lock keeps the header and all immutable children coherent.
func (s *PointCacheStore) Get(ctx context.Context, runID forecast.RunID, cell forecast.PointGridCell) (forecast.PointGeneration, bool, error) {
	if runID <= 0 {
		return forecast.PointGeneration{}, false, forecast.ErrStalePointGeneration
	}
	if err := forecast.ValidatePointInput(cell.Center); err != nil {
		return forecast.PointGeneration{}, false, err
	}
	tx, err := beginPointCacheTx(ctx, s.db)
	if err != nil {
		return forecast.PointGeneration{}, false, err
	}
	defer tx.Rollback(ctx)
	queries := generated.New(tx)
	header, err := queries.GetForecastPointGeneration(ctx, generated.GetForecastPointGenerationParams{
		RunID: int64(runID), EastingIndex: cell.EastingIndex, NorthingIndex: cell.NorthingIndex,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return forecast.PointGeneration{}, false, nil
	}
	if err != nil {
		return forecast.PointGeneration{}, false, pointCacheStorageError{cause: err}
	}
	generation, err := readPointGenerationChildren(ctx, queries, header, cell)
	if err != nil {
		return forecast.PointGeneration{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return forecast.PointGeneration{}, false, pointCacheStorageError{cause: err}
	}
	return generation, true, nil
}

// normalizePointGeneration validates g and returns a copy whose items all
// name the cell centre, sharing no slice or byte buffer with g.
func normalizePointGeneration(g forecast.PointGeneration) (forecast.PointGeneration, error) {
	if g.RunID <= 0 {
		return forecast.PointGeneration{}, forecast.ErrStalePointGeneration
	}
	if err := forecast.ValidatePointInput(g.Cell.Center); err != nil {
		return forecast.PointGeneration{}, err
	}
	if err := pinNumericItems(&g); err != nil {
		return forecast.PointGeneration{}, err
	}
	if err := pinSolarItems(&g); err != nil {
		return forecast.PointGeneration{}, err
	}
	if err := copyRawResponses(&g); err != nil {
		return forecast.PointGeneration{}, err
	}
	return g, nil
}

func pinNumericItems(g *forecast.PointGeneration) error {
	g.Values = append([]forecast.NumericValue(nil), g.Values...)
	for i := range g.Values {
		g.Values[i].RequestedPoint = g.Cell.Center
		if err := ingestion.ValidateNumericValue(g.Values[i]); err != nil {
			return err
		}
	}
	g.Absences = append([]forecast.NumericAbsence(nil), g.Absences...)
	for i := range g.Absences {
		g.Absences[i].RequestedPoint = g.Cell.Center
		if err := ingestion.ValidateNumericAbsence(g.Absences[i]); err != nil {
			return err
		}
	}
	return nil
}

func pinSolarItems(g *forecast.PointGeneration) error {
	g.SolarDays = append([]forecast.SolarDay(nil), g.SolarDays...)
	for i := range g.SolarDays {
		g.SolarDays[i].Point = g.Cell.Center
		if err := ingestion.ValidateSolarDay(g.SolarDays[i]); err != nil {
			return err
		}
	}
	g.SolarAbsences = append([]forecast.SolarAbsence(nil), g.SolarAbsences...)
	for i := range g.SolarAbsences {
		g.SolarAbsences[i].Point = g.Cell.Center
		if err := ingestion.ValidateSolarAbsence(g.SolarAbsences[i]); err != nil {
			return err
		}
	}
	return nil
}

func copyRawResponses(g *forecast.PointGeneration) error {
	g.RawResponses = append([]forecast.PointRawResponse(nil), g.RawResponses...)
	for i, response := range g.RawResponses {
		if response.RetrievedAt.IsZero() || len(response.Response) == 0 {
			return fmt.Errorf("invalid point raw response at index %d", i)
		}
		g.RawResponses[i].Response = append([]byte(nil), response.Response...)
	}
	return nil
}

func validateGenerationRun(g forecast.PointGeneration, model, grid string, modelRun time.Time) error {
	for _, value := range g.Values {
		if value.Model != model || value.Grid != grid || !value.ModelRun.Equal(modelRun) {
			return fmt.Errorf("point generation value does not match its run")
		}
	}
	return nil
}
