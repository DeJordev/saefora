package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/staging"
)

// closeStagingQuery records the one terminal closure, creating the staging
// when cancellation precedes any registration. A closed staging never changes,
// and a staging released from publication is never closed.
const closeStagingQuery = `
INSERT INTO route_target_stagings (
	route_revision_id, route_id, status, created_at, closure_kind, closed_at,
	closure_recorded_at, cancelled_by, cancellation_reason, retirement_status
)
VALUES ($1, $2, 'closed', $5, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), 'pending')
ON CONFLICT (route_revision_id) DO UPDATE SET
	status = 'closed', closure_kind = EXCLUDED.closure_kind, closed_at = EXCLUDED.closed_at,
	closure_recorded_at = EXCLUDED.closure_recorded_at, cancelled_by = EXCLUDED.cancelled_by,
	cancellation_reason = EXCLUDED.cancellation_reason, retirement_status = 'pending'
WHERE route_target_stagings.status <> 'closed' AND route_target_stagings.retirement_status IS NULL`

// Close records the staging's terminal closure with pending retirement.
func (s *stagingSession) Close(ctx context.Context, revisionID int64, closure staging.Closure) error {
	tag, err := s.conn.Exec(ctx, closeStagingQuery, revisionID, pgtype.UUID{Bytes: s.routeID, Valid: true},
		string(closure.Kind), closure.ClosedAt, closure.RecordedAt, closure.Actor, closure.Reason)
	if err != nil {
		return fmt.Errorf("close staging: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("close staging: staging is already closed or released")
	}
	return nil
}

const saveRetirementQuery = `
UPDATE route_target_references r
SET retirement_outcome = $3, retired_at = $4
FROM route_target_stagings s
WHERE r.route_revision_id = $1 AND r.ordinal = $2 AND r.retirement_outcome IS NULL
  AND s.route_revision_id = r.route_revision_id AND s.retirement_status = 'pending'`

// SaveRetirement records one reference's outcome in a staging pending retirement.
func (s *stagingSession) SaveRetirement(ctx context.Context, revisionID int64, ordinal int, outcome staging.RetirementOutcome, at time.Time) error {
	tag, err := s.conn.Exec(ctx, saveRetirementQuery, revisionID, ordinal, string(outcome), at)
	if err != nil {
		return fmt.Errorf("save retirement outcome: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("save retirement outcome: reference %d is not pending in a staging pending retirement", ordinal)
	}
	return nil
}

// recordRetirementAttemptQuery counts an attempt and completes retirement only
// when every reference has an outcome, so the database never records a
// partial retirement as retired.
const recordRetirementAttemptQuery = `
UPDATE route_target_stagings s
SET retirement_attempts = s.retirement_attempts + 1,
	last_retirement_attempt_at = $2,
	retirement_status = CASE WHEN $3 THEN 'retired' ELSE s.retirement_status END,
	retired_at = CASE WHEN $3 THEN $2 ELSE s.retired_at END
WHERE s.route_revision_id = $1 AND s.retirement_status = 'pending'
  AND (NOT $3 OR NOT EXISTS (
	SELECT 1 FROM route_target_references r
	WHERE r.route_revision_id = s.route_revision_id AND r.retirement_outcome IS NULL
  ))`

// RecordRetirementAttempt counts one attempt and, when complete, retires the
// closed or released staging.
func (s *stagingSession) RecordRetirementAttempt(ctx context.Context, revisionID int64, at time.Time, complete bool) error {
	tag, err := s.conn.Exec(ctx, recordRetirementAttemptQuery, revisionID, at, complete)
	if err != nil {
		return fmt.Errorf("record retirement attempt: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return errors.New("record retirement attempt: staging is not pending retirement or has references without outcome")
	}
	return nil
}
