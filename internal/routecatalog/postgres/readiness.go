package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/geography"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/readiness"
)

// GetRevisionSnapshot reads an atomic, read-only snapshot of a route revision
// and its selected evaluation points for readiness assessment.
func (s *Store) GetRevisionSnapshot(ctx context.Context, routeID uuid.UUID, revisionNumber int) (readiness.RevisionSnapshot, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return readiness.RevisionSnapshot{}, fmt.Errorf("begin snapshot transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	return revisionSnapshot(ctx, s.queries.WithTx(tx), routeID, revisionNumber)
}

// revisionSnapshot reads one revision and its points through qtx, so callers
// choose the transaction that makes the snapshot coherent.
func revisionSnapshot(ctx context.Context, qtx *generated.Queries, routeID uuid.UUID, revisionNumber int) (readiness.RevisionSnapshot, error) {
	row, err := qtx.GetRouteRevision(ctx, generated.GetRouteRevisionParams{
		RouteID:        pgtype.UUID{Bytes: routeID, Valid: true},
		RevisionNumber: int32(revisionNumber),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return readiness.RevisionSnapshot{}, readiness.ErrNotFound
		}
		return readiness.RevisionSnapshot{}, fmt.Errorf("query route revision: %w", err)
	}

	coords, err := WKBToCoordinates(row.TrackWkb)
	if err != nil {
		return readiness.RevisionSnapshot{}, fmt.Errorf("%w: decode track geometry: %w", readiness.ErrCorruptData, err)
	}

	ptRows, err := qtx.ListRouteRevisionPoints(ctx, row.ID)
	if err != nil {
		return readiness.RevisionSnapshot{}, fmt.Errorf("list route revision points: %w", err)
	}

	points := mapReadinessStoredPoints(ptRows)
	return mapRevisionSnapshotRow(row, routeID, coords, points), nil
}

// Evaluate implements readiness.GeographicEvaluator using PostGIS and the pinned official boundary.
func (s *Store) Evaluate(ctx context.Context, track gpx.Track, pointIndices []int, manual *geography.ManualFinding) (geography.Result, error) {
	return geography.Evaluate(ctx, s.pool, track, pointIndices, manual)
}

func mapReadinessStoredPoints(ptRows []generated.RouteRevisionPoint) []readiness.StoredPoint {
	points := make([]readiness.StoredPoint, len(ptRows))
	for i, pt := range ptRows {
		points[i] = readiness.StoredPoint{
			Ordinal:                 int(pt.Ordinal),
			GPXIndex:                int(pt.GpxIndex),
			GPXElevationMeters:      pointerFromFloat8(pt.GpxElevationM),
			EditorialAltitudeMeters: pointerFromFloat8(pt.EditorialAltitudeM),
			EditorialAltitudeSource: pointerFromText(pt.EditorialAltitudeSource),
		}
	}
	return points
}

func mapRevisionSnapshotRow(
	row generated.GetRouteRevisionRow,
	routeID uuid.UUID,
	coords []routecatalog.Coordinate,
	points []readiness.StoredPoint,
) readiness.RevisionSnapshot {
	return readiness.RevisionSnapshot{
		RouteID:                     routeID,
		RevisionNumber:              int(row.RevisionNumber),
		Source:                      row.Source,
		RawGPX:                      row.RawGpx,
		Track:                       coords,
		DistanceMeters:              row.DistanceM,
		CalculatedAscentMeters:      pointerFromFloat8(row.CalculatedAscentM),
		NameGL:                      pointerFromText(row.NameGl),
		ShortDescriptionGL:          pointerFromText(row.ShortDescriptionGl),
		NameES:                      pointerFromText(row.NameEs),
		ShortDescriptionES:          pointerFromText(row.ShortDescriptionEs),
		SpanishReviewStatus:         pointerFromText(row.SpanishReviewStatus),
		Author:                      pointerFromText(row.Author),
		RightsBasis:                 pointerFromText(row.RightsBasis),
		RightsDescription:           pointerFromText(row.RightsDescription),
		PublicAttribution:           pointerFromText(row.PublicAttribution),
		PermissionEvidenceReference: pointerFromText(row.PermissionEvidenceReference),
		RightsReviewedAt:            pointerFromTimestamptz(row.RightsReviewedAt),
		RightsReviewStatus:          pointerFromText(row.RightsReviewStatus),
		AccessReviewedAt:            pointerFromTimestamptz(row.AccessReviewedAt),
		AccessReviewStatus:          pointerFromText(row.AccessReviewStatus),
		PermissionExpiresAt:         pointerFromTimestamptz(row.PermissionExpiresAt),
		IntendedDurationMinutes:     pointerFromInt4(row.IntendedDurationMinutes),
		EditorialAscentMeters:       pointerFromFloat8(row.EditorialAscentM),
		EditorialAscentSource:       pointerFromText(row.EditorialAscentSource),
		Points:                      points,
	}
}
