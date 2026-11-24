package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publication"
)

// LiftSyncBlock implements publication.Store. It reads the revision watermark
// in a fresh snapshot after taking the route lock, which conflicts with the
// key-share lock acquired by a concurrent revision insert.
func (s *Store) LiftSyncBlock(ctx context.Context, in publication.LiftSyncBlockInput, at time.Time) (publication.LiftSyncBlockResult, error) {
	var result publication.LiftSyncBlockResult
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := generated.New(tx)
		routeID := pgtype.UUID{Bytes: in.RouteID, Valid: true}
		if _, err := q.LockPromotionRoute(ctx, routeID); errors.Is(err, pgx.ErrNoRows) {
			return publication.ErrNoSyncBlock
		} else if err != nil {
			return fmt.Errorf("lock route for sync block lift: %w", err)
		}
		lift, err := q.LiftSyncBlock(ctx, generated.LiftSyncBlockParams{
			RouteID: routeID, RevisionNumber: int32(in.RevisionNumber),
			LiftedAt:   pgtype.Timestamptz{Time: at, Valid: true},
			LiftedBy:   pgtype.Text{String: in.Actor, Valid: true},
			LiftReason: pgtype.Text{String: in.Reason, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return publication.ErrNoSyncBlock
		}
		if err != nil {
			return fmt.Errorf("write or read sync block lift: %w", err)
		}
		result = publication.LiftSyncBlockResult{
			RouteID: in.RouteID, RevisionNumber: in.RevisionNumber, Actor: lift.LiftedBy.String,
			LiftedAt: lift.LiftedAt.Time, ThroughRevision: int(lift.LiftedThroughRevision.Int32),
		}
		return nil
	})
	if err != nil {
		return publication.LiftSyncBlockResult{}, err
	}
	return result, nil
}
