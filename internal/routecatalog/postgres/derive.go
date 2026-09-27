package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// deriveRevisionQuery copies a revision's private content into the next
// revision number of the same route as a new draft. The copy records its
// source and keeps the source's duplicate resolution link, whose candidate
// sets are rechecked at every later decision; it inherits no editorial
// decision, consumption or publication.
const deriveRevisionQuery = `
INSERT INTO route_revisions (
	route_id, revision_number, source, raw_gpx, track, distance_m, calculated_ascent_m,
	name_gl, short_description_gl, name_es, short_description_es, spanish_review_status,
	author, rights_basis, rights_description, public_attribution,
	permission_evidence_reference, rights_reviewed_at, rights_review_status,
	access_reviewed_at, access_review_status, permission_expires_at,
	intended_duration_minutes, editorial_ascent_m, editorial_ascent_source,
	derived_from_revision_id, duplicate_resolution_id
)
SELECT
	src.route_id,
	(SELECT max(revision_number) + 1 FROM route_revisions WHERE route_id = src.route_id),
	src.source, src.raw_gpx, src.track, src.distance_m, src.calculated_ascent_m,
	src.name_gl, src.short_description_gl, src.name_es, src.short_description_es, src.spanish_review_status,
	src.author, src.rights_basis, src.rights_description, src.public_attribution,
	src.permission_evidence_reference, src.rights_reviewed_at, src.rights_review_status,
	src.access_reviewed_at, src.access_review_status, src.permission_expires_at,
	src.intended_duration_minutes, src.editorial_ascent_m, src.editorial_ascent_source,
	src.id, src.duplicate_resolution_id
FROM route_revisions src
WHERE src.id = $1
RETURNING id, revision_number`

const deriveRevisionPointsQuery = `
INSERT INTO route_revision_points (
	route_revision_id, ordinal, gpx_index, gpx_elevation_m, editorial_altitude_m, editorial_altitude_source
)
SELECT $1, ordinal, gpx_index, gpx_elevation_m, editorial_altitude_m, editorial_altitude_source
FROM route_revision_points
WHERE route_revision_id = $2`

// deriveRevision creates the linked draft inside tx. The caller must hold the
// route row lock so that the next revision number is not taken concurrently.
func deriveRevision(ctx context.Context, tx pgx.Tx, sourceRevisionID int64) (int64, int, error) {
	var id int64
	var number int32
	if err := tx.QueryRow(ctx, deriveRevisionQuery, sourceRevisionID).Scan(&id, &number); err != nil {
		return 0, 0, fmt.Errorf("insert derived revision: %w", err)
	}
	if _, err := tx.Exec(ctx, deriveRevisionPointsQuery, id, sourceRevisionID); err != nil {
		return 0, 0, fmt.Errorf("copy derived revision points: %w", err)
	}
	return id, int(number), nil
}
