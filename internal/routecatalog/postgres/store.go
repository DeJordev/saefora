package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
)

// Store implements drafts.Store using PostgreSQL and PostGIS.
type Store struct {
	pool    *pgxpool.Pool
	queries *generated.Queries
}

// NewStore constructs a Store backed by the provided PostgreSQL pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool:    pool,
		queries: generated.New(pool),
	}
}

// CreateDraft creates a new route and its initial revision atomically in
// one database transaction.
func (s *Store) CreateDraft(ctx context.Context, params drafts.CreateParams) (drafts.ImportResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return drafts.ImportResult{}, fmt.Errorf("begin draft transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	routeID := pgtype.UUID{Bytes: params.RouteID, Valid: true}
	if _, err := qtx.CreateRoute(ctx, routeID); err != nil {
		return drafts.ImportResult{}, fmt.Errorf("insert route: %w", err)
	}

	wkb := CoordinatesToWKB(params.Coordinates)
	revRow, err := qtx.CreateRouteRevision(ctx, generated.CreateRouteRevisionParams{
		RouteID:           routeID,
		RevisionNumber:    1,
		Source:            params.Source,
		RawGpx:            params.RawGPX,
		TrackWkb:          wkb,
		DistanceM:         params.DistanceMeters,
		CalculatedAscentM: float8FromPointer(params.CalculatedAscentMeters),
	})
	if err != nil {
		return drafts.ImportResult{}, fmt.Errorf("insert route revision: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return drafts.ImportResult{}, fmt.Errorf("commit route draft transaction: %w", err)
	}

	return drafts.ImportResult{
		RouteID:        params.RouteID,
		RevisionID:     revRow.ID,
		RevisionNumber: int(revRow.RevisionNumber),
	}, nil
}

// GetDraft reads an existing route revision by its route UUID and revision number.
func (s *Store) GetDraft(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.Draft, error) {
	row, err := s.queries.GetRouteRevision(ctx, generated.GetRouteRevisionParams{
		RouteID:        pgtype.UUID{Bytes: routeID, Valid: true},
		RevisionNumber: int32(revisionNumber),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return drafts.Draft{}, drafts.ErrNotFound
		}
		return drafts.Draft{}, fmt.Errorf("query route revision: %w", err)
	}

	coords, err := WKBToCoordinates(row.TrackWkb)
	if err != nil {
		return drafts.Draft{}, fmt.Errorf("decode track geometry: %w", err)
	}

	return drafts.Draft{
		RouteID:                routeID,
		RevisionID:             row.ID,
		RevisionNumber:         int(row.RevisionNumber),
		Source:                 row.Source,
		Track:                  coords,
		DistanceMeters:         row.DistanceM,
		CalculatedAscentMeters: pointerFromFloat8(row.CalculatedAscentM),
		CreatedAt:              row.CreatedAt.Time,
	}, nil
}

// GetRawGPX reads the exact stored GPX bytes for a revision, intended only
// for focused verification and administration proofs.
func (s *Store) GetRawGPX(ctx context.Context, revisionID int64) ([]byte, error) {
	raw, err := s.queries.GetRouteRevisionRawGPX(ctx, revisionID)
	if err != nil {
		return nil, fmt.Errorf("query raw gpx: %w", err)
	}
	return raw, nil
}

func float8FromPointer(v *float64) pgtype.Float8 {
	if v == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *v, Valid: true}
}

func pointerFromFloat8(v pgtype.Float8) *float64 {
	if !v.Valid {
		return nil
	}
	val := v.Float64
	return &val
}
