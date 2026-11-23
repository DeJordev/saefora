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
	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// stagingSession implements staging.Session on the connection that holds the
// revision's staging lock. Each write is its own committed statement or
// transaction, so confirmed progress survives a later failure.
type stagingSession struct {
	conn       *pgx.Conn
	routeID    uuid.UUID
	revisionID int64
}

const loadStagingRevisionQuery = `
SELECT r.revision_number, r.origin, r.editorial_state, r.resolved_into_revision_id IS NOT NULL,
       COALESCE(ro.current_public_revision_id = r.id, false), r.permission_expires_at,
       ST_AsBinary(r.track)::bytea
FROM route_revisions r
JOIN routes ro ON ro.id = r.route_id
WHERE r.id = $1`

// Load reads the revision, its points and its staging in one read-only
// repeatable-read snapshot.
func (s *stagingSession) Load(ctx context.Context) (staging.Revision, error) {
	tx, err := s.conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return staging.Revision{}, fmt.Errorf("begin staging snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rev := staging.Revision{ID: s.revisionID, RouteID: s.routeID}
	var number int32
	var origin, state string
	var expires pgtype.Timestamptz
	var wkb []byte
	err = tx.QueryRow(ctx, loadStagingRevisionQuery, s.revisionID).
		Scan(&number, &origin, &state, &rev.Consumed, &rev.Published, &expires, &wkb)
	if errors.Is(err, pgx.ErrNoRows) {
		return staging.Revision{}, staging.ErrNotFound
	}
	if err != nil {
		return staging.Revision{}, fmt.Errorf("read staging revision: %w", err)
	}
	rev.Number, rev.State, rev.PermissionExpiresAt = int(number), routecatalog.EditorialState(state), pointerFromTimestamptz(expires)
	if rev.Origin, err = routecatalog.ParseOrigin(origin); err != nil {
		return staging.Revision{}, staging.Failure(staging.ErrCorruptData, err)
	}
	if rev.Track, err = WKBToCoordinates(wkb); err != nil {
		return staging.Revision{}, staging.Failure(staging.ErrCorruptData, fmt.Errorf("decode track geometry: %w", err))
	}
	if rev.Points, err = stagingPoints(ctx, tx, s.revisionID); err != nil {
		return staging.Revision{}, err
	}
	if rev.Staging, err = loadStaging(ctx, tx, s.revisionID); err != nil {
		return staging.Revision{}, err
	}
	return rev, nil
}

func stagingPoints(ctx context.Context, tx pgx.Tx, revisionID int64) ([]staging.StoredPoint, error) {
	rows, err := generated.New(tx).ListRouteRevisionPoints(ctx, revisionID)
	if err != nil {
		return nil, fmt.Errorf("list staging points: %w", err)
	}
	points := make([]staging.StoredPoint, len(rows))
	for i, row := range rows {
		points[i] = staging.StoredPoint{Ordinal: int(row.Ordinal), GPXIndex: int(row.GpxIndex)}
	}
	return points, nil
}

const (
	loadStagingQuery = `
SELECT status, closure_kind, closed_at, closure_recorded_at, cancelled_by, cancellation_reason,
       COALESCE(retirement_status, ''), retirement_attempts
FROM route_target_stagings
WHERE route_revision_id = $1`
	loadReferencesQuery = `
SELECT ordinal, source_reference, latitude, longitude, COALESCE(target_revision_id, 0),
       COALESCE(retirement_outcome, '')
FROM route_target_references
WHERE route_revision_id = $1
ORDER BY ordinal`
)

func loadStaging(ctx context.Context, tx pgx.Tx, revisionID int64) (*staging.Staging, error) {
	st, err := scanStaging(tx.QueryRow(ctx, loadStagingQuery, revisionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read staging: %w", err)
	}
	rows, err := tx.Query(ctx, loadReferencesQuery, revisionID)
	if err != nil {
		return nil, fmt.Errorf("query staging references: %w", err)
	}
	st.References, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (staging.Reference, error) {
		var ref staging.Reference
		var id int64
		var retired string
		err := row.Scan(&ref.Ordinal, &ref.SourceReference, &ref.Point.Latitude, &ref.Point.Longitude, &id, &retired)
		ref.TargetRevision, ref.Retired = forecast.TargetRevisionID(id), staging.RetirementOutcome(retired)
		return ref, err
	})
	if err != nil {
		return nil, fmt.Errorf("read staging references: %w", err)
	}
	return st, nil
}

func scanStaging(row pgx.Row) (*staging.Staging, error) {
	var st staging.Staging
	var status, retirement string
	var kind, actor, reason pgtype.Text
	var closedAt, recordedAt pgtype.Timestamptz
	err := row.Scan(&status, &kind, &closedAt, &recordedAt, &actor, &reason, &retirement, &st.RetirementAttempts)
	if err != nil {
		return nil, err
	}
	st.Status, st.Retirement = staging.Status(status), staging.RetirementStatus(retirement)
	if kind.Valid {
		st.Closure = &staging.Closure{
			Kind: staging.ClosureKind(kind.String), ClosedAt: closedAt.Time, RecordedAt: recordedAt.Time,
			Actor: actor.String, Reason: reason.String,
		}
	}
	return &st, nil
}

const (
	insertStagingQuery = `
INSERT INTO route_target_stagings (route_revision_id, route_id, status, created_at)
VALUES ($1, $2, 'staging', $3)`
	insertReferenceQuery = `
INSERT INTO route_target_references (route_revision_id, ordinal, source_reference, latitude, longitude)
VALUES ($1, $2, $3, $4, $5)`
)

// CreateIntent saves the staging and every expected reference atomically.
func (s *stagingSession) CreateIntent(ctx context.Context, revisionID int64, refs []staging.Reference, at time.Time) error {
	return pgx.BeginFunc(ctx, s.conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, insertStagingQuery, revisionID, pgtype.UUID{Bytes: s.routeID, Valid: true}, at); err != nil {
			return fmt.Errorf("insert staging: %w", err)
		}
		for _, ref := range refs {
			_, err := tx.Exec(ctx, insertReferenceQuery, revisionID, ref.Ordinal, ref.SourceReference, ref.Point.Latitude, ref.Point.Longitude)
			if err != nil {
				return fmt.Errorf("insert staging reference %d: %w", ref.Ordinal, err)
			}
		}
		return nil
	})
}

const saveResultQuery = `
UPDATE route_target_references r
SET target_revision_id = $3, confirmed_at = $4
FROM route_target_stagings s
WHERE r.route_revision_id = $1 AND r.ordinal = $2 AND r.target_revision_id IS NULL
  AND s.route_revision_id = r.route_revision_id AND s.status = 'staging'`

// SaveResult confirms one unconfirmed reference of an open staging.
func (s *stagingSession) SaveResult(ctx context.Context, revisionID int64, ordinal int, id forecast.TargetRevisionID, at time.Time) error {
	tag, err := s.conn.Exec(ctx, saveResultQuery, revisionID, ordinal, int64(id), at)
	if err != nil {
		return fmt.Errorf("save staging result: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("save staging result: reference %d is not an unconfirmed reference of an open staging", ordinal)
	}
	return nil
}

// markReadyQuery refuses readiness unless every reference is confirmed, so
// the database itself never records a partial staging as ready.
const markReadyQuery = `
UPDATE route_target_stagings s
SET status = 'ready', ready_at = $2
WHERE s.route_revision_id = $1 AND s.status = 'staging'
  AND EXISTS (SELECT 1 FROM route_target_references r WHERE r.route_revision_id = s.route_revision_id)
  AND NOT EXISTS (
	SELECT 1 FROM route_target_references r
	WHERE r.route_revision_id = s.route_revision_id AND r.target_revision_id IS NULL
  )`

// MarkReady records that every reference of an open staging is confirmed.
func (s *stagingSession) MarkReady(ctx context.Context, revisionID int64, at time.Time) error {
	tag, err := s.conn.Exec(ctx, markReadyQuery, revisionID, at)
	if err != nil {
		return fmt.Errorf("mark staging ready: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("mark staging ready: staging is not open or has unconfirmed references")
	}
	return nil
}
