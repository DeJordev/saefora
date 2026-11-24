package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog"
	"github.com/DeJordev/saefora/internal/routecatalog/gpx"
	"github.com/DeJordev/saefora/internal/routecatalog/postgres/generated"
	"github.com/DeJordev/saefora/internal/routecatalog/review"
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
	"github.com/DeJordev/saefora/internal/routecatalog/syncedroute"
)

const findSyncedRouteQuery = `
SELECT i.route_id, ro.withdrawn_at IS NOT NULL,
       COALESCE(pub.revision_number, 0), COALESCE(pubs.content_sha256, ''),
       latest.revision_number, latest.content_sha256
FROM route_source_identities i
JOIN routes ro ON ro.id = i.route_id
LEFT JOIN route_revisions pub ON pub.id = ro.current_public_revision_id
LEFT JOIN route_revision_sources pubs ON pubs.route_revision_id = pub.id
CROSS JOIN LATERAL (
	SELECT r.revision_number, s.content_sha256
	FROM route_revisions r
	JOIN route_revision_sources s ON s.route_revision_id = r.id
	WHERE r.route_id = i.route_id
	ORDER BY r.revision_number DESC
	LIMIT 1
) latest
WHERE i.provider = $1 AND i.source_key = $2`

// FindRoute implements syncedroute.Store. One statement reads one coherent
// state of the route.
func (s *Store) FindRoute(ctx context.Context, id syncedroute.Identity) (*syncedroute.KnownRoute, error) {
	var known syncedroute.KnownRoute
	var routeID pgtype.UUID
	err := s.pool.QueryRow(ctx, findSyncedRouteQuery, string(id.Provider), id.Key).Scan(
		&routeID, &known.Withdrawn,
		&known.Public.Number, &known.Public.ContentSHA256,
		&known.Latest.Number, &known.Latest.ContentSHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find synced route: %w", err)
	}
	known.RouteID = routeID.Bytes
	return &known, nil
}

// AdmitRevision implements syncedroute.Store. One repeatable-read transaction
// inserts the admission, assesses its track and records its validation, so an
// omission rolls back every row.
func (s *Store) AdmitRevision(ctx context.Context, rev syncedroute.NewRevision, accept func(syncedroute.Assessment) error) error {
	conn, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig)
	if err != nil {
		return fmt.Errorf("connect synced admission: %w", err)
	}
	defer closeStagingConn(ctx, conn)

	previous, err := lockSyncedPredecessor(ctx, conn, rev.RouteID, rev.Number)
	if err != nil {
		return err
	}
	return admitSyncedRevision(ctx, conn, rev, previous, accept)
}

func admitSyncedRevision(ctx context.Context, conn *pgx.Conn, rev syncedroute.NewRevision, previous int64, accept func(syncedroute.Assessment) error) error {
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return fmt.Errorf("begin synced admission: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	qtx := generated.New(tx)
	revisionID, err := insertSyncedRevision(ctx, tx, qtx, rev)
	if err != nil {
		return err
	}
	if err := insertSyncedPoints(ctx, qtx, revisionID, rev.Record); err != nil {
		return err
	}
	if err := insertSyncedSource(ctx, tx, revisionID, rev); err != nil {
		return err
	}
	if err := validateSynced(ctx, &reviewTx{tx: tx, queries: qtx}, revisionID, rev, accept); err != nil {
		return err
	}
	if err := closeSyncedPredecessor(ctx, tx, rev, previous); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit synced admission: %w", err)
	}
	return nil
}

// lockSyncedPredecessor waits for staging or promotion before the
// repeatable-read snapshot is taken. The dedicated connection leaves the pool
// available to a staging operation that is still registering targets.
func lockSyncedPredecessor(ctx context.Context, conn *pgx.Conn, routeID uuid.UUID, number int) (int64, error) {
	if number == 1 {
		return 0, nil
	}
	var id int64
	if err := conn.QueryRow(ctx, revisionIDQuery, pgtype.UUID{Bytes: routeID, Valid: true}, number-1).Scan(&id); err != nil {
		return 0, fmt.Errorf("resolve preceding synced revision: %w", err)
	}
	if _, err := conn.Exec(ctx, lockStagingQuery, id); err != nil {
		return 0, fmt.Errorf("lock preceding synced revision: %w", err)
	}
	return id, nil
}

const privateSyncedPredecessorQuery = `
SELECT ro.current_public_revision_id IS DISTINCT FROM r.id AND
       r.resolved_into_revision_id IS NULL AND r.origin = 'synced' AND r.editorial_state = 'validated'
FROM route_revisions r JOIN routes ro ON ro.id = r.route_id
WHERE r.id = $1`

func closeSyncedPredecessor(ctx context.Context, tx pgx.Tx, rev syncedroute.NewRevision, previous int64) error {
	if previous == 0 {
		return nil
	}
	var private bool
	if err := tx.QueryRow(ctx, privateSyncedPredecessorQuery, previous).Scan(&private); err != nil {
		return fmt.Errorf("read preceding synced revision: %w", err)
	}
	if !private {
		return nil
	}
	// An already closed or released staging keeps its first decision.
	_, err := tx.Exec(ctx, closeStagingQuery, previous, pgtype.UUID{Bytes: rev.RouteID, Valid: true},
		string(staging.ClosureCancelled), rev.DecidedAt, rev.DecidedAt, rev.Actor, "superseded by a newer synced revision")
	if err != nil {
		return fmt.Errorf("close superseded synced revision: %w", err)
	}
	return nil
}

const insertSourceIdentityQuery = `
INSERT INTO route_source_identities (route_id, provider, source_key) VALUES ($1, $2, $3)`

const insertSyncedRevisionQuery = `
INSERT INTO route_revisions (
	route_id, revision_number, origin, source, track, distance_m, calculated_ascent_m,
	short_description_gl, intended_duration_minutes
) VALUES ($1, $2, 'synced', $3, ST_SetSRID(ST_GeomFromWKB($4::bytea), 4326), $5, $6, $7, $8)
RETURNING id`

func insertSyncedRevision(ctx context.Context, tx pgx.Tx, qtx *generated.Queries, rev syncedroute.NewRevision) (int64, error) {
	routeID, record := pgtype.UUID{Bytes: rev.RouteID, Valid: true}, rev.Record
	if rev.Number == 1 {
		if err := insertSyncedRoute(ctx, tx, qtx, routeID, record.Identity); err != nil {
			return 0, err
		}
	}
	var id int64
	err := tx.QueryRow(ctx, insertSyncedRevisionQuery, routeID, rev.Number, record.Identity.String(),
		CoordinatesToWKB(record.Track), record.DistanceMeters, record.AscentMeters,
		textFromPointer(record.DescriptionGL), record.DurationMinutes).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert synced revision: %w", err)
	}
	return id, nil
}

// insertSyncedRoute creates the route that will hold identity forever.
func insertSyncedRoute(ctx context.Context, tx pgx.Tx, qtx *generated.Queries, routeID pgtype.UUID, identity syncedroute.Identity) error {
	if _, err := qtx.CreateRoute(ctx, routeID); err != nil {
		return fmt.Errorf("insert synced route: %w", err)
	}
	_, err := tx.Exec(ctx, insertSourceIdentityQuery, routeID, string(identity.Provider), identity.Key)
	if isKnownIdentity(err) {
		return syncedroute.ErrIdentityExists
	}
	if err != nil {
		return fmt.Errorf("insert route source identity: %w", err)
	}
	return nil
}

func isKnownIdentity(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == "route_source_identities_provider_source_key_key"
}

func insertSyncedPoints(ctx context.Context, qtx *generated.Queries, revisionID int64, record syncedroute.Record) error {
	for ordinal, point := range record.Points {
		_, err := qtx.CreateRouteRevisionPoint(ctx, generated.CreateRouteRevisionPointParams{
			RouteRevisionID:         revisionID,
			Ordinal:                 int32(ordinal),
			GpxIndex:                int32(point.TrackIndex),
			EditorialAltitudeM:      pgtype.Float8{Float64: point.AltitudeMeters, Valid: true},
			EditorialAltitudeSource: nullText(record.Elevation.Model),
		})
		if err != nil {
			return fmt.Errorf("insert synced point %d: %w", ordinal, err)
		}
	}
	return nil
}

const insertRevisionSourceQuery = `
INSERT INTO route_revision_sources (
	route_revision_id, route_id, name_text, name_lang, source_url, license, license_url,
	attribution, attribution_url, author, extracted_at, source_updated_on, updated_on_kind,
	portal_updated_on, source_version, content_sha256, route_character, duration_kind,
	elevation_model, elevation_license, elevation_license_url, elevation_attribution, elevation_input_sha256
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23)`

func insertSyncedSource(ctx context.Context, tx pgx.Tx, revisionID int64, rev syncedroute.NewRevision) error {
	record := rev.Record
	source, elevation := record.Source, record.Elevation
	_, err := tx.Exec(ctx, insertRevisionSourceQuery,
		revisionID, pgtype.UUID{Bytes: rev.RouteID, Valid: true}, record.Name.Text, record.Name.Language,
		source.URL, source.License, source.LicenseURL, source.Attribution, source.AttributionURL, source.Author,
		source.ExtractedAt, dateFromPointer(source.UpdatedOn), source.UpdatedOnKind, dateFromPointer(source.PortalUpdatedOn),
		source.Version, source.ContentSHA256, nullText(record.Character), record.DurationKind,
		elevation.Model, elevation.License, elevation.LicenseURL, elevation.Attribution, elevation.InputSHA256)
	if err != nil {
		return fmt.Errorf("insert route revision source: %w", err)
	}
	return nil
}

// validateSynced assesses the inserted track and, when accept allows it,
// records the source's validation decision over the normalized content.
func validateSynced(ctx context.Context, t *reviewTx, revisionID int64, rev syncedroute.NewRevision, accept func(syncedroute.Assessment) error) error {
	var found syncedroute.Assessment
	var err error
	track, indices := syncedGeometry(rev.Record)
	if found.Geography, err = t.Evaluate(ctx, track, indices, nil); err != nil {
		return fmt.Errorf("assess synced track: %w", err)
	}
	if found.Duplicates, err = t.FindCandidates(ctx, rev.RouteID, rev.Number); err != nil {
		return fmt.Errorf("search synced track duplicates: %w", err)
	}
	if err := accept(found); err != nil {
		return err
	}
	_, err = t.RecordDecision(ctx, review.NewDecision{
		RevisionID: revisionID, RouteID: rev.RouteID, Kind: review.DecisionValidate, Actor: rev.Actor, DecidedAt: rev.DecidedAt,
		Previous: routecatalog.StateDraft, Resulting: routecatalog.StateValidated,
		ContentDigest: rev.Record.Source.ContentSHA256, Geography: &found.Geography,
	})
	if err != nil {
		return fmt.Errorf("record synced validation: %w", err)
	}
	return nil
}

func syncedGeometry(record syncedroute.Record) (gpx.Track, []int) {
	track := gpx.Track{Points: make([]gpx.Point, len(record.Track))}
	for i, c := range record.Track {
		track.Points[i] = gpx.Point{Latitude: c.Latitude, Longitude: c.Longitude}
	}
	indices := make([]int, len(record.Points))
	for i, p := range record.Points {
		indices[i] = p.TrackIndex
	}
	return track, indices
}

func dateFromPointer(day *time.Time) pgtype.Date {
	if day == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *day, Valid: true}
}
