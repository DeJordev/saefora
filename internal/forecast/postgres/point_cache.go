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

// NewPointCacheStore builds a point-cache adapter over a pool or transaction.
func NewPointCacheStore(db generated.DBTX) *PointCacheStore {
	return &PointCacheStore{db: db}
}

type pointCacheBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

func beginPointCacheTx(ctx context.Context, db generated.DBTX) (pgx.Tx, error) {
	beginner, ok := db.(pointCacheBeginner)
	if !ok {
		return nil, pointCacheStorageError{cause: errors.New("database handle cannot begin a transaction")}
	}
	tx, err := beginner.Begin(ctx)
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

	run, err := queries.LockCurrentObservedForecastRun(ctx, int64(generation.RunID))
	if errors.Is(err, pgx.ErrNoRows) || err == nil && run.CurrentRunID != int64(generation.RunID) {
		return forecast.PointGeneration{}, forecast.ErrStalePointGeneration
	}
	if err != nil {
		return forecast.PointGeneration{}, pointCacheStorageError{cause: err}
	}
	if err := validateGenerationRun(normalized, run.Model, run.Grid, run.ModelRun.Time); err != nil {
		return forecast.PointGeneration{}, err
	}

	inserted, err := queries.InsertForecastPointGeneration(ctx, generated.InsertForecastPointGenerationParams{
		RunID: int64(generation.RunID), EastingIndex: generation.Cell.EastingIndex, NorthingIndex: generation.Cell.NorthingIndex,
	})
	if err != nil {
		return forecast.PointGeneration{}, pointCacheStorageError{cause: err}
	}
	if inserted == 0 {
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

	header, err := queries.GetForecastPointGeneration(ctx, generated.GetForecastPointGenerationParams{
		RunID: int64(generation.RunID), EastingIndex: generation.Cell.EastingIndex, NorthingIndex: generation.Cell.NorthingIndex,
	})
	if err != nil {
		return forecast.PointGeneration{}, pointCacheStorageError{cause: err}
	}
	if err := storePointGenerationChildren(ctx, queries, header.ID, normalized); err != nil {
		return forecast.PointGeneration{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return forecast.PointGeneration{}, pointCacheStorageError{cause: err}
	}
	return normalized, nil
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

func normalizePointGeneration(g forecast.PointGeneration) (forecast.PointGeneration, error) {
	if g.RunID <= 0 {
		return forecast.PointGeneration{}, forecast.ErrStalePointGeneration
	}
	if err := forecast.ValidatePointInput(g.Cell.Center); err != nil {
		return forecast.PointGeneration{}, err
	}
	g.Values = append([]forecast.NumericValue(nil), g.Values...)
	for i := range g.Values {
		g.Values[i].RequestedPoint = g.Cell.Center
		if err := ingestion.ValidateNumericValue(g.Values[i]); err != nil {
			return forecast.PointGeneration{}, err
		}
	}
	g.Absences = append([]forecast.NumericAbsence(nil), g.Absences...)
	for i := range g.Absences {
		g.Absences[i].RequestedPoint = g.Cell.Center
		if err := ingestion.ValidateNumericAbsence(g.Absences[i]); err != nil {
			return forecast.PointGeneration{}, err
		}
	}
	g.SolarDays = append([]forecast.SolarDay(nil), g.SolarDays...)
	for i := range g.SolarDays {
		g.SolarDays[i].Point = g.Cell.Center
		if err := ingestion.ValidateSolarDay(g.SolarDays[i]); err != nil {
			return forecast.PointGeneration{}, err
		}
	}
	g.SolarAbsences = append([]forecast.SolarAbsence(nil), g.SolarAbsences...)
	for i := range g.SolarAbsences {
		g.SolarAbsences[i].Point = g.Cell.Center
		if err := ingestion.ValidateSolarAbsence(g.SolarAbsences[i]); err != nil {
			return forecast.PointGeneration{}, err
		}
	}
	g.RawResponses = append([]forecast.PointRawResponse(nil), g.RawResponses...)
	for i, response := range g.RawResponses {
		if response.RetrievedAt.IsZero() || len(response.Response) == 0 {
			return forecast.PointGeneration{}, fmt.Errorf("invalid point raw response at index %d", i)
		}
		g.RawResponses[i].Response = append([]byte(nil), response.Response...)
	}
	return g, nil
}

func validateGenerationRun(g forecast.PointGeneration, model, grid string, modelRun time.Time) error {
	for _, value := range g.Values {
		if value.Model != model || value.Grid != grid || !value.ModelRun.Equal(modelRun) {
			return fmt.Errorf("point generation value does not match its run")
		}
	}
	return nil
}
