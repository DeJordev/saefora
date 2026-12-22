package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/forecast"
	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// ReadEvaluationInput implements publicroute.EvaluationReader. The revision,
// its points and its staged references come from one read-only
// repeatable-read snapshot that ends before returning, so a concurrent
// replacement yields a wholly old or wholly new record, never a mix.
func (s *Store) ReadEvaluationInput(ctx context.Context, routeID uuid.UUID, at time.Time) (publicroute.EvaluationRecord, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return publicroute.EvaluationRecord{}, fmt.Errorf("begin evaluation input snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	row, err := qtx.GetEligiblePublicRevision(ctx, generated.GetEligiblePublicRevisionParams{
		RouteID: pgtype.UUID{Bytes: routeID, Valid: true},
		At:      pgtype.Timestamptz{Time: at, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return publicroute.EvaluationRecord{}, publicroute.ErrNotFound
	}
	if err != nil {
		return publicroute.EvaluationRecord{}, fmt.Errorf("query eligible public revision: %w", err)
	}
	pointRows, err := qtx.ListRouteRevisionPoints(ctx, row.ID)
	if err != nil {
		return publicroute.EvaluationRecord{}, fmt.Errorf("list public revision points: %w", err)
	}
	targets, municipalities, err := readEvaluationContext(ctx, qtx, row.ID)
	if err != nil {
		return publicroute.EvaluationRecord{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return publicroute.EvaluationRecord{}, fmt.Errorf("end evaluation input snapshot: %w", err)
	}
	record, err := publicRecord(routeID, row, pointRows)
	if err != nil {
		return publicroute.EvaluationRecord{}, err
	}
	record.Municipalities = municipalities
	return publicroute.EvaluationRecord{
		Record:     record,
		RevisionID: publicroute.RevisionID(row.ID),
		Targets:    targets,
	}, nil
}

// readEvaluationContext reads what an evaluation adds to a revision's points,
// in the caller's snapshot: its staged targets and its concellos.
func readEvaluationContext(ctx context.Context, q *generated.Queries, revisionID int64) ([]publicroute.RecordTarget, []publicroute.Municipality, error) {
	targetRows, err := q.ListEvaluationTargets(ctx, revisionID)
	if err != nil {
		return nil, nil, fmt.Errorf("list public revision targets: %w", err)
	}
	municipalities, err := readMunicipalities(ctx, q, revisionID)
	if err != nil {
		return nil, nil, err
	}
	return evaluationTargets(targetRows), municipalities, nil
}

func evaluationTargets(rows []generated.ListEvaluationTargetsRow) []publicroute.RecordTarget {
	targets := make([]publicroute.RecordTarget, len(rows))
	for i, r := range rows {
		targets[i] = publicroute.RecordTarget{
			Ordinal:    int(r.Ordinal),
			Coordinate: routecatalog.Coordinate{Latitude: r.Latitude, Longitude: r.Longitude},
			Retired:    r.Retired,
		}
		if r.TargetRevisionID.Valid {
			id := forecast.TargetRevisionID(r.TargetRevisionID.Int64)
			targets[i].TargetRevisionID = &id
		}
	}
	return targets
}

// ReadPublicRevisionID implements publicroute.EvaluationReader with one
// committed statement outside any snapshot and without publication locks.
func (s *Store) ReadPublicRevisionID(ctx context.Context, routeID uuid.UUID, at time.Time) (publicroute.RevisionID, error) {
	id, err := s.queries.GetEligiblePublicRevisionID(ctx, generated.GetEligiblePublicRevisionIDParams{
		RouteID: pgtype.UUID{Bytes: routeID, Valid: true},
		At:      pgtype.Timestamptz{Time: at, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, publicroute.ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("query eligible public revision id: %w", err)
	}
	return publicroute.RevisionID(id), nil
}
