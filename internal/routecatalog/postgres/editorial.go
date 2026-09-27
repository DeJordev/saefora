package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/drafts"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
)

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

	ptRows, err := s.queries.ListRouteRevisionPoints(ctx, row.ID)
	if err != nil {
		return drafts.Draft{}, fmt.Errorf("list route revision points: %w", err)
	}

	evalPoints := mapRevisionPoints(ptRows, coords)
	return mapRouteRevisionRowToDraft(row, routeID, coords, evalPoints), nil
}

func mapRevisionPoints(ptRows []generated.RouteRevisionPoint, coords []routecatalog.Coordinate) []drafts.EvaluationPoint {
	evalPoints := make([]drafts.EvaluationPoint, len(ptRows))
	for i, pt := range ptRows {
		idx := int(pt.GpxIndex)
		var coord routecatalog.Coordinate
		if idx >= 0 && idx < len(coords) {
			coord = coords[idx]
		}

		alt, prov, altSrc := resolvePointAltitude(pt)
		evalPoints[i] = drafts.EvaluationPoint{
			Ordinal:            int(pt.Ordinal),
			GPXIndex:           idx,
			Coordinate:         coord,
			AltitudeMeters:     alt,
			AltitudeProvenance: prov,
			AltitudeSource:     altSrc,
		}
	}
	return evalPoints
}

func resolvePointAltitude(pt generated.RouteRevisionPoint) (*float64, drafts.AltitudeProvenance, *string) {
	if pt.EditorialAltitudeM.Valid {
		return &pt.EditorialAltitudeM.Float64, drafts.ProvenanceEditorial, pointerFromText(pt.EditorialAltitudeSource)
	}
	if pt.GpxElevationM.Valid {
		return &pt.GpxElevationM.Float64, drafts.ProvenanceGPX, nil
	}
	return nil, drafts.ProvenanceNone, nil
}

func mapRouteRevisionRowToDraft(
	row generated.GetRouteRevisionRow,
	routeID uuid.UUID,
	coords []routecatalog.Coordinate,
	points []drafts.EvaluationPoint,
) drafts.Draft {
	return drafts.Draft{
		RouteID:                 routeID,
		RevisionID:              row.ID,
		RevisionNumber:          int(row.RevisionNumber),
		Source:                  row.Source,
		Track:                   coords,
		DistanceMeters:          row.DistanceM,
		CalculatedAscentMeters:  pointerFromFloat8(row.CalculatedAscentM),
		CreatedAt:               row.CreatedAt.Time,
		NameGL:                  pointerFromText(row.NameGl),
		ShortDescriptionGL:      pointerFromText(row.ShortDescriptionGl),
		NameES:                  pointerFromText(row.NameEs),
		ShortDescriptionES:      pointerFromText(row.ShortDescriptionEs),
		SpanishReviewStatus:     pointerFromText(row.SpanishReviewStatus),
		Author:                  pointerFromText(row.Author),
		RightsBasis:             pointerFromText(row.RightsBasis),
		RightsDescription:       pointerFromText(row.RightsDescription),
		PublicAttribution:       pointerFromText(row.PublicAttribution),
		RightsReviewedAt:        pointerFromTimestamptz(row.RightsReviewedAt),
		RightsReviewStatus:      pointerFromText(row.RightsReviewStatus),
		AccessReviewedAt:        pointerFromTimestamptz(row.AccessReviewedAt),
		AccessReviewStatus:      pointerFromText(row.AccessReviewStatus),
		PermissionExpiresAt:     pointerFromTimestamptz(row.PermissionExpiresAt),
		IntendedDurationMinutes: pointerFromInt4(row.IntendedDurationMinutes),
		EditorialAscentMeters:   pointerFromFloat8(row.EditorialAscentM),
		EditorialAscentSource:   pointerFromText(row.EditorialAscentSource),
		Points:                  points,
	}
}

func getDraftForUpdate(ctx context.Context, qtx *generated.Queries, routeID uuid.UUID, revisionNumber int) (drafts.StoredRevisionForUpdate, error) {
	row, err := qtx.GetRouteRevisionForUpdate(ctx, generated.GetRouteRevisionForUpdateParams{
		RouteID:        pgtype.UUID{Bytes: routeID, Valid: true},
		RevisionNumber: int32(revisionNumber),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return drafts.StoredRevisionForUpdate{}, drafts.ErrNotFound
		}
		return drafts.StoredRevisionForUpdate{}, fmt.Errorf("query route revision for update: %w", err)
	}

	coords, err := WKBToCoordinates(row.TrackWkb)
	if err != nil {
		return drafts.StoredRevisionForUpdate{}, fmt.Errorf("decode track geometry: %w", err)
	}

	ptRows, err := qtx.ListRouteRevisionPoints(ctx, row.ID)
	if err != nil {
		return drafts.StoredRevisionForUpdate{}, fmt.Errorf("list route revision points: %w", err)
	}

	storedPoints := make([]drafts.StoredPoint, len(ptRows))
	for i, pt := range ptRows {
		storedPoints[i] = drafts.StoredPoint{
			Ordinal:                 int(pt.Ordinal),
			GPXIndex:                int(pt.GpxIndex),
			GPXElevationMeters:      pointerFromFloat8(pt.GpxElevationM),
			EditorialAltitudeMeters: pointerFromFloat8(pt.EditorialAltitudeM),
			EditorialAltitudeSource: pointerFromText(pt.EditorialAltitudeSource),
		}
	}

	return mapStoredRevisionForUpdate(row, routeID, coords, storedPoints), nil
}

func mapStoredRevisionForUpdate(
	row generated.GetRouteRevisionForUpdateRow,
	routeID uuid.UUID,
	coords []routecatalog.Coordinate,
	storedPoints []drafts.StoredPoint,
) drafts.StoredRevisionForUpdate {
	return drafts.StoredRevisionForUpdate{
		RevisionID:                  row.ID,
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
		CurrentPublicRevisionID:     pointerFromInt8(row.CurrentPublicRevisionID),
		EditorialState:              routecatalog.EditorialState(row.EditorialState),
		Points:                      storedPoints,
	}
}

// EditDraft locks a route and revision while resolving and applying one edit.
// When the resolved edit derives a new revision, the copy and the edit commit
// together, so a failure leaves neither a partial revision nor a changed source.
func (s *Store) EditDraft(ctx context.Context, routeID uuid.UUID, revisionNumber int, resolve func(drafts.StoredRevisionForUpdate) (drafts.UpdateEditorialParams, error)) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin editorial transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)
	stored, err := getDraftForUpdate(ctx, qtx, routeID, revisionNumber)
	if err != nil {
		return 0, err
	}
	params, err := resolve(stored)
	if err != nil {
		return 0, err
	}
	edited := stored.RevisionNumber
	if params.DeriveRevision {
		if params.RevisionID, edited, err = deriveRevision(ctx, tx, stored.RevisionID); err != nil {
			return 0, err
		}
	}

	if err := s.updateEditorialRow(ctx, qtx, params); err != nil {
		return 0, err
	}

	if params.ReplacePoints {
		if err := s.replacePoints(ctx, qtx, params.RevisionID, params.Points); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit editorial transaction: %w", err)
	}

	return edited, nil
}

func (s *Store) updateEditorialRow(ctx context.Context, qtx *generated.Queries, params drafts.UpdateEditorialParams) error {
	_, err := qtx.UpdateRouteRevisionEditorial(ctx, generated.UpdateRouteRevisionEditorialParams{
		ID:                          params.RevisionID,
		Source:                      params.Source,
		NameGl:                      textFromPointer(params.NameGL),
		ShortDescriptionGl:          textFromPointer(params.ShortDescriptionGL),
		NameEs:                      textFromPointer(params.NameES),
		ShortDescriptionEs:          textFromPointer(params.ShortDescriptionES),
		SpanishReviewStatus:         textFromPointer(params.SpanishReviewStatus),
		Author:                      textFromPointer(params.Author),
		RightsBasis:                 textFromPointer(params.RightsBasis),
		RightsDescription:           textFromPointer(params.RightsDescription),
		PublicAttribution:           textFromPointer(params.PublicAttribution),
		PermissionEvidenceReference: textFromPointer(params.PermissionEvidenceReference),
		RightsReviewedAt:            timestamptzFromPointer(params.RightsReviewedAt),
		RightsReviewStatus:          textFromPointer(params.RightsReviewStatus),
		AccessReviewedAt:            timestamptzFromPointer(params.AccessReviewedAt),
		AccessReviewStatus:          textFromPointer(params.AccessReviewStatus),
		PermissionExpiresAt:         timestamptzFromPointer(params.PermissionExpiresAt),
		IntendedDurationMinutes:     int4FromPointer(params.IntendedDurationMinutes),
		EditorialAscentM:            float8FromPointer(params.EditorialAscentMeters),
		EditorialAscentSource:       textFromPointer(params.EditorialAscentSource),
	})
	if err != nil {
		return fmt.Errorf("update route revision editorial: %w", err)
	}
	return nil
}

func (s *Store) replacePoints(ctx context.Context, qtx *generated.Queries, revID int64, points []drafts.StoredPoint) error {
	if err := qtx.DeleteRouteRevisionPoints(ctx, revID); err != nil {
		return fmt.Errorf("delete route revision points: %w", err)
	}

	for _, pt := range points {
		_, err := qtx.CreateRouteRevisionPoint(ctx, generated.CreateRouteRevisionPointParams{
			RouteRevisionID:         revID,
			Ordinal:                 int32(pt.Ordinal),
			GpxIndex:                int32(pt.GPXIndex),
			GpxElevationM:           float8FromPointer(pt.GPXElevationMeters),
			EditorialAltitudeM:      float8FromPointer(pt.EditorialAltitudeMeters),
			EditorialAltitudeSource: textFromPointer(pt.EditorialAltitudeSource),
		})
		if err != nil {
			return fmt.Errorf("create route revision point: %w", err)
		}
	}
	return nil
}
