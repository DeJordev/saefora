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
	"github.com/DeJordev/saefora/internal/routecatalog/publicroute"
)

// ReadPublicRoute implements publicroute.Reader. The revision and its points
// come from one read-only repeatable-read snapshot, so a concurrent
// replacement never mixes two revisions in one result.
func (s *Store) ReadPublicRoute(ctx context.Context, routeID uuid.UUID, at time.Time) (publicroute.Record, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return publicroute.Record{}, fmt.Errorf("begin public route snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	row, err := qtx.GetEligiblePublicRevision(ctx, generated.GetEligiblePublicRevisionParams{
		RouteID: pgtype.UUID{Bytes: routeID, Valid: true},
		At:      pgtype.Timestamptz{Time: at, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return publicroute.Record{}, publicroute.ErrNotFound
	}
	if err != nil {
		return publicroute.Record{}, fmt.Errorf("query eligible public revision: %w", err)
	}
	pointRows, err := qtx.ListRouteRevisionPoints(ctx, row.ID)
	if err != nil {
		return publicroute.Record{}, fmt.Errorf("list public revision points: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return publicroute.Record{}, fmt.Errorf("end public route snapshot: %w", err)
	}
	return publicRecord(routeID, row, pointRows)
}

func publicRecord(routeID uuid.UUID, row generated.GetEligiblePublicRevisionRow, pointRows []generated.RouteRevisionPoint) (publicroute.Record, error) {
	if !row.NameGl.Valid || !row.ShortDescriptionGl.Valid || !row.Author.Valid || !row.RightsBasis.Valid ||
		!row.PublicAttribution.Valid || !row.AccessReviewedOn.Valid || !row.IntendedDurationMinutes.Valid {
		return publicroute.Record{}, fmt.Errorf("%w: public revision lacks required editorial data", publicroute.ErrCorruptData)
	}
	track, err := WKBToCoordinates(row.TrackWkb)
	if err != nil {
		return publicroute.Record{}, fmt.Errorf("%w: decode public track: %w", publicroute.ErrCorruptData, err)
	}
	points := make([]publicroute.RecordPoint, len(pointRows))
	for i, p := range pointRows {
		points[i] = publicroute.RecordPoint{
			Ordinal:                 int(p.Ordinal),
			GPXIndex:                int(p.GpxIndex),
			GPXElevationMeters:      pointerFromFloat8(p.GpxElevationM),
			EditorialAltitudeMeters: pointerFromFloat8(p.EditorialAltitudeM),
		}
	}
	return publicroute.Record{
		RouteID:                 routeID,
		NameGL:                  row.NameGl.String,
		ShortDescriptionGL:      row.ShortDescriptionGl.String,
		NameES:                  pointerFromText(row.NameEs),
		ShortDescriptionES:      pointerFromText(row.ShortDescriptionEs),
		SpanishReviewStatus:     pointerFromText(row.SpanishReviewStatus),
		DistanceMeters:          row.DistanceM,
		CalculatedAscentMeters:  pointerFromFloat8(row.CalculatedAscentM),
		EditorialAscentMeters:   pointerFromFloat8(row.EditorialAscentM),
		IntendedDurationMinutes: int(row.IntendedDurationMinutes.Int32),
		Author:                  row.Author.String,
		Source:                  row.Source,
		RightsBasis:             row.RightsBasis.String,
		PublicAttribution:       row.PublicAttribution.String,
		AccessReviewedOn:        row.AccessReviewedOn.Time,
		Points:                  points,
		Track:                   track,
	}, nil
}
