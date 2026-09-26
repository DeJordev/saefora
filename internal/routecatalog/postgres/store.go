package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeJordev/saefora/internal/routecatalog"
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

	ptRows, err := s.queries.ListRouteRevisionPoints(ctx, row.ID)
	if err != nil {
		return drafts.Draft{}, fmt.Errorf("list route revision points: %w", err)
	}

	evalPoints := make([]drafts.EvaluationPoint, len(ptRows))
	for i, pt := range ptRows {
		idx := int(pt.GpxIndex)
		var coord routecatalog.Coordinate
		if idx >= 0 && idx < len(coords) {
			coord = coords[idx]
		}

		var alt *float64
		var prov drafts.AltitudeProvenance
		var altSrc *string

		if pt.EditorialAltitudeM.Valid {
			alt = &pt.EditorialAltitudeM.Float64
			prov = drafts.ProvenanceEditorial
			altSrc = pointerFromText(pt.EditorialAltitudeSource)
		} else if pt.GpxElevationM.Valid {
			alt = &pt.GpxElevationM.Float64
			prov = drafts.ProvenanceGPX
		} else {
			prov = drafts.ProvenanceNone
		}

		evalPoints[i] = drafts.EvaluationPoint{
			Ordinal:            int(pt.Ordinal),
			GPXIndex:           idx,
			Coordinate:         coord,
			AltitudeMeters:     alt,
			AltitudeProvenance: prov,
			AltitudeSource:     altSrc,
		}
	}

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
		Points:                  evalPoints,
	}, nil
}

// GetDraftForUpdate retrieves the draft row and locks it for editorial updates.
func (s *Store) GetDraftForUpdate(ctx context.Context, routeID uuid.UUID, revisionNumber int) (drafts.StoredRevisionForUpdate, error) {
	row, err := s.queries.GetRouteRevisionForUpdate(ctx, generated.GetRouteRevisionForUpdateParams{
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

	ptRows, err := s.queries.ListRouteRevisionPoints(ctx, row.ID)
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
		Points:                      storedPoints,
	}, nil
}

// UpdateEditorial updates editorial fields and replaces evaluation points atomically.
func (s *Store) UpdateEditorial(ctx context.Context, params drafts.UpdateEditorialParams) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin editorial transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := s.queries.WithTx(tx)

	_, err = qtx.UpdateRouteRevisionEditorial(ctx, generated.UpdateRouteRevisionEditorialParams{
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

	if params.ReplacePoints {
		if err := qtx.DeleteRouteRevisionPoints(ctx, params.RevisionID); err != nil {
			return fmt.Errorf("delete route revision points: %w", err)
		}

		for _, pt := range params.Points {
			_, err := qtx.CreateRouteRevisionPoint(ctx, generated.CreateRouteRevisionPointParams{
				RouteRevisionID:         params.RevisionID,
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
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit editorial transaction: %w", err)
	}

	return nil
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
	return &v.Float64
}

func textFromPointer(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func pointerFromText(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func int4FromPointer(v *int) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*v), Valid: true}
}

func pointerFromInt4(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	val := int(v.Int32)
	return &val
}

func pointerFromInt8(v pgtype.Int8) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

func timestamptzFromPointer(v *time.Time) pgtype.Timestamptz {
	if v == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *v, Valid: true}
}

func pointerFromTimestamptz(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	return &v.Time
}

