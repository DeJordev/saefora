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
	municipalities, err := readMunicipalities(ctx, qtx, row.ID)
	if err != nil {
		return publicroute.Record{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return publicroute.Record{}, fmt.Errorf("end public route snapshot: %w", err)
	}
	record, err := publicRecord(routeID, row, pointRows)
	if err != nil {
		return publicroute.Record{}, err
	}
	record.Municipalities = municipalities
	return record, nil
}

func publicRecord(routeID uuid.UUID, row generated.GetEligiblePublicRevisionRow, pointRows []generated.RouteRevisionPoint) (publicroute.Record, error) {
	synced := syncedContent(row)
	if synced == nil && !hasManualContent(row) {
		return publicroute.Record{}, fmt.Errorf("%w: public revision lacks required data", publicroute.ErrCorruptData)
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
		Synced:                  synced,
		Points:                  points,
		Track:                   track,
	}, nil
}

// hasManualContent reports whether row has everything a public manual
// revision must have.
func hasManualContent(row generated.GetEligiblePublicRevisionRow) bool {
	return row.NameGl.Valid && row.ShortDescriptionGl.Valid && row.Author.Valid && row.RightsBasis.Valid &&
		row.PublicAttribution.Valid && row.AccessReviewedOn.Valid && row.IntendedDurationMinutes.Valid
}

// syncedContent returns the content of a revision with provenance, which only
// a synced revision can have, or nil. The schema makes the name mandatory
// in that row and forbids manual content in a synced revision, so one without
// provenance has neither and is corrupt. Only the extraction dates a source
// without an update date.
func syncedContent(row generated.GetEligiblePublicRevisionRow) *publicroute.SyncedContent {
	if !row.NameText.Valid {
		return nil
	}
	updatedOn := row.SourceUpdatedOn
	if !updatedOn.Valid {
		updatedOn = row.ExtractedOn
	}
	return &publicroute.SyncedContent{
		SyncedText: publicroute.NewSyncedText(
			publicroute.SourceName{Text: row.NameText.String, Lang: row.NameLang.String},
			row.Provider.String, row.SourceKey.String, pointerFromText(row.ShortDescriptionGl),
		),
		Source: publicroute.Source{
			Provider:       row.Provider.String,
			URL:            row.SourceUrl.String,
			License:        row.License.String,
			LicenseURL:     row.LicenseUrl.String,
			Attribution:    row.Attribution.String,
			AttributionURL: row.AttributionUrl.String,
			Author:         row.SourceAuthor.String,
			ExtractedOn:    row.ExtractedOn.Time,
			UpdatedOn:      updatedOn.Time,
			UpdatedOnKind:  row.UpdatedOnKind.String,
			DurationKind:   row.DurationKind.String,
			Character:      row.RouteCharacter.String,
			Elevation: publicroute.ElevationSource{
				Model:       row.ElevationModel.String,
				License:     row.ElevationLicense.String,
				LicenseURL:  row.ElevationLicenseUrl.String,
				Attribution: row.ElevationAttribution.String,
			},
		},
	}
}
