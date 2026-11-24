package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// ObserveRoute implements publication.Store.
func (s *Store) ObserveRoute(ctx context.Context, routeID uuid.UUID) (publication.RouteState, error) {
	row, err := generated.New(s.pool).ObserveRoute(ctx, pgtype.UUID{Bytes: routeID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return publication.RouteState{}, publication.ErrNotFound
	}
	if err != nil {
		return publication.RouteState{}, publication.Failure(publication.ErrStorageFailure, fmt.Errorf("observe route: %w", err))
	}
	if row.SyncBlocked {
		return publication.RouteState{}, publication.ErrSyncBlocked
	}
	return publication.RouteState{PublicRevision: int(row.PublicRevisionNumber.Int32), Withdrawn: row.WithdrawnAt.Valid}, nil
}

// ListDueExpiries implements publication.Store.
func (s *Store) ListDueExpiries(ctx context.Context, at time.Time, limit int) ([]staging.RevisionKey, error) {
	rows, err := generated.New(s.pool).ListDueExpiries(ctx, generated.ListDueExpiriesParams{
		At:       pgtype.Timestamptz{Time: at, Valid: true},
		RowLimit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("list due expiries: %w", err)
	}
	keys := make([]staging.RevisionKey, len(rows))
	for i, row := range rows {
		keys[i] = staging.RevisionKey{RouteID: uuid.UUID(row.RouteID.Bytes), RevisionNumber: int(row.RevisionNumber)}
	}
	return keys, nil
}
