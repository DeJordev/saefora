package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DeJordev/saefora/internal/routecatalog/duplicates"
)

const maxCandidateLimit = 100

const checkSubjectExistsQuery = `
SELECT 1 FROM route_revisions WHERE route_id = $1 AND revision_number = $2;
`

// nearbyRevisionIDsQuery preselects every revision that can still be an exact
// or likely duplicate: within 100 m and with a length difference of at most
// 15 %, conditions both match kinds require. Unrelated revisions of a dense
// area therefore do not count against the search bound.
//
// With a publication instant ($4), two kinds of revision are left out because
// they can no longer become public: a closed synced revision that was never
// published, and a revision covered by the current source withdrawal of its
// route while no republication block is active. A revision admitted after
// that withdrawal still counts.
const nearbyRevisionIDsQuery = `
WITH subject AS (
    SELECT route_id, track, ST_Transform(track, 25829) AS track_m,
           ST_Length(ST_Transform(track, 25829)) AS length_m
    FROM route_revisions
    WHERE route_id = $1 AND revision_number = $2
),
source_withdrawn AS (
    SELECT w.route_id, w.source_withdrawn_through_revision AS through_revision
    FROM routes ro
    JOIN route_withdrawal_decisions w ON w.route_revision_id = ro.current_public_revision_id
    WHERE ro.withdrawn_at IS NOT NULL
      AND w.source_withdrawn_through_revision IS NOT NULL
      AND NOT EXISTS (SELECT 1 FROM route_sync_blocks b WHERE b.route_id = ro.id AND b.lifted_at IS NULL)
)
SELECT r.id FROM route_revisions r CROSS JOIN subject s
WHERE r.route_id != s.route_id
  AND r.track && ST_Expand(s.track, 0.005)
  AND ST_DWithin(ST_Transform(r.track, 25829), s.track_m, 100.0)
  AND abs(ST_Length(ST_Transform(r.track, 25829)) - s.length_m)
      / GREATEST(ST_Length(ST_Transform(r.track, 25829)), s.length_m) <= 0.15
  AND NOT ($4::timestamptz IS NOT NULL AND r.origin = 'synced'
       AND EXISTS (SELECT 1 FROM route_target_stagings st WHERE st.route_revision_id = r.id AND st.status = 'closed')
       AND NOT EXISTS (SELECT 1 FROM route_publication_decisions d WHERE d.route_revision_id = r.id))
  AND NOT ($4::timestamptz IS NOT NULL AND EXISTS (
       SELECT 1 FROM source_withdrawn sw
       WHERE sw.route_id = r.route_id AND r.revision_number <= sw.through_revision))
LIMIT $3;
`

const findDuplicateCandidatesQuery = `
WITH subject AS (
    SELECT
        r.id AS revision_id,
        r.route_id,
        r.revision_number,
        r.track,
        ST_Transform(r.track, 25829) AS track_m,
        ST_Length(ST_Transform(r.track, 25829)) AS length_m,
        ST_StartPoint(ST_Transform(r.track, 25829)) AS start_pt,
        ST_EndPoint(ST_Transform(r.track, 25829)) AS end_pt,
        (ST_Distance(
            ST_StartPoint(ST_Transform(r.track, 25829)),
            ST_EndPoint(ST_Transform(r.track, 25829))
        ) <= 30.0) AS is_loop
    FROM route_revisions r
    WHERE r.route_id = $1 AND r.revision_number = $2
),
candidate_revisions AS (
    SELECT
        r.id AS revision_id,
        r.route_id,
        r.revision_number,
        ro.current_public_revision_id,
        ($5::timestamptz IS NOT NULL AND r.id IS NOT DISTINCT FROM ro.current_public_revision_id
            AND ro.withdrawn_at IS NULL
            AND (r.permission_expires_at IS NULL OR r.permission_expires_at > $5)) AS is_current_public,
        COALESCE(public_rev.name_gl, '') AS title,
        (
            ST_OrderingEquals(r.track, s.track) OR
            ST_OrderingEquals(r.track, ST_Reverse(s.track))
        ) AS is_exact,
        ST_Transform(r.track, 25829) AS cand_track_m,
        ST_Length(ST_Transform(r.track, 25829)) AS cand_length_m,
        ST_StartPoint(ST_Transform(r.track, 25829)) AS cand_start_pt,
        ST_EndPoint(ST_Transform(r.track, 25829)) AS cand_end_pt,
        (ST_Distance(
            ST_StartPoint(ST_Transform(r.track, 25829)),
            ST_EndPoint(ST_Transform(r.track, 25829))
        ) <= 30.0) AS cand_is_loop,
        s.track_m AS subj_track_m,
        s.length_m AS subj_length_m,
        s.start_pt AS subj_start_pt,
        s.end_pt AS subj_end_pt,
        s.is_loop AS subj_is_loop
    FROM route_revisions r
    JOIN routes ro ON r.route_id = ro.id
    LEFT JOIN route_revisions public_rev ON public_rev.id = ro.current_public_revision_id
    CROSS JOIN subject s
    WHERE r.route_id != s.route_id
      AND r.id = ANY($4::bigint[])
      AND r.track && ST_Expand(s.track, 0.005)
      AND ST_DWithin(ST_Transform(r.track, 25829), s.track_m, 100.0)
),
classified_revisions AS (
    SELECT
        cr.revision_id,
        cr.route_id,
        cr.revision_number,
        cr.current_public_revision_id,
        cr.is_current_public,
        cr.title,
        CASE
            WHEN cr.is_exact THEN 'exact'
            WHEN (
                abs(cr.cand_length_m - cr.subj_length_m) / GREATEST(cr.cand_length_m, cr.subj_length_m) <= 0.15
                AND
                ST_HausdorffDistance(cr.cand_track_m, cr.subj_track_m) <= 50.0
                AND
                ST_HausdorffDistance(cr.cand_track_m, cr.subj_track_m) / GREATEST(cr.cand_length_m, cr.subj_length_m) <= 0.10
                AND
                cr.cand_is_loop = cr.subj_is_loop
                AND
                (
                    cr.cand_is_loop
                    OR
                    (
                        (
                            ST_Distance(cr.cand_start_pt, cr.subj_start_pt) <= 50.0
                            AND ST_Distance(cr.cand_end_pt, cr.subj_end_pt) <= 50.0
                        )
                        OR
                        (
                            ST_Distance(cr.cand_start_pt, cr.subj_end_pt) <= 50.0
                            AND ST_Distance(cr.cand_end_pt, cr.subj_start_pt) <= 50.0
                        )
                    )
                )
            ) THEN 'likely'
            ELSE 'none'
        END AS match_kind
    FROM candidate_revisions cr
),
matching_revisions AS (
    SELECT *, bool_or(is_current_public) OVER (PARTITION BY route_id) AS has_public_match
    FROM classified_revisions
    WHERE match_kind != 'none'
)
SELECT
    route_id,
    array_agg(revision_id ORDER BY revision_number ASC)::bigint[] AS matched_revision_ids,
    array_agg(revision_number ORDER BY revision_number ASC)::integer[] AS matched_revision_numbers,
    CASE
        WHEN bool_or(match_kind = 'exact') THEN 'exact'
        ELSE 'likely'
    END AS match_kind,
    NULLIF(max(title), '') AS title,
    CASE WHEN $5::timestamptz IS NOT NULL THEN bool_or(is_current_public)
         ELSE bool_or(current_public_revision_id IS NOT NULL) END AS is_published
FROM matching_revisions
WHERE NOT has_public_match OR is_current_public
GROUP BY route_id
ORDER BY bool_or(is_current_public) DESC, match_kind ASC, route_id ASC
LIMIT $3;
`

// FindCandidates searches for duplicate route track candidates in PostgreSQL.
func (s *Store) FindCandidates(ctx context.Context, routeID uuid.UUID, revNum int) ([]duplicates.Candidate, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("%w: begin candidate search: %w", duplicates.ErrStorageFailure, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return findCandidatesInTx(ctx, tx, routeID, revNum)
}

func findCandidatesInTx(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revNum int) ([]duplicates.Candidate, error) {
	return findCandidatesForTrack(ctx, tx, routeID, revNum, nil)
}

// A publication instant prioritizes matches against revisions visible at that
// instant and ignores revisions that can no longer become public: closed
// synced revisions that were never published and revisions covered by a
// source-only withdrawal without an active republication block. Editorial
// searches omit it and report every matching revision.
func findCandidatesForTrack(ctx context.Context, tx pgx.Tx, routeID uuid.UUID, revNum int, publicAt *time.Time) ([]duplicates.Candidate, error) {
	routeUUID := pgtype.UUID{Bytes: routeID, Valid: true}
	var exists int
	err := tx.QueryRow(ctx, checkSubjectExistsQuery, routeUUID, int32(revNum)).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, duplicates.ErrNotFound
		}
		return nil, fmt.Errorf("%w: check subject revision: %w", duplicates.ErrStorageFailure, err)
	}
	nearbyIDs, err := findNearbyRevisionIDs(ctx, tx, routeUUID, revNum, publicAt)
	if err != nil {
		return nil, err
	}
	if len(nearbyIDs) > maxCandidateLimit {
		return nil, duplicates.ErrSearchIncomplete
	}
	if len(nearbyIDs) == 0 {
		return nil, nil
	}

	rows, err := tx.Query(ctx, findDuplicateCandidatesQuery, routeUUID, int32(revNum), maxCandidateLimit+1, nearbyIDs, publicAt)
	if err != nil {
		return nil, fmt.Errorf("%w: query duplicate candidates: %w", duplicates.ErrStorageFailure, err)
	}
	defer rows.Close()

	candidates, err := scanDuplicateCandidates(rows)
	if err != nil {
		return nil, err
	}
	if len(candidates) > maxCandidateLimit {
		return nil, fmt.Errorf("%w: candidate search exceeded limit of %d", duplicates.ErrStorageFailure, maxCandidateLimit)
	}
	return candidates, nil
}

func findNearbyRevisionIDs(ctx context.Context, tx pgx.Tx, routeUUID pgtype.UUID, revNum int, publicAt *time.Time) ([]int64, error) {
	rows, err := tx.Query(ctx, nearbyRevisionIDsQuery, routeUUID, int32(revNum), maxCandidateLimit+1, publicAt)
	if err != nil {
		return nil, fmt.Errorf("%w: prefilter nearby revisions: %w", duplicates.ErrStorageFailure, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("%w: scan nearby revision: %w", duplicates.ErrStorageFailure, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: iterate nearby revisions: %w", duplicates.ErrStorageFailure, err)
	}
	return ids, nil
}

func scanDuplicateCandidates(rows pgx.Rows) ([]duplicates.Candidate, error) {
	var results []duplicates.Candidate
	for rows.Next() {
		var (
			routeUUID pgtype.UUID
			revIDs    []int64
			revNums   []int32
			kindStr   string
			title     *string
			published bool
		)
		if err := rows.Scan(&routeUUID, &revIDs, &revNums, &kindStr, &title, &published); err != nil {
			return nil, fmt.Errorf("%w: scan duplicate candidate row: %w", duplicates.ErrStorageFailure, err)
		}
		intRevNums := make([]int, len(revNums))
		for i, n := range revNums {
			intRevNums[i] = int(n)
		}
		results = append(results, duplicates.Candidate{
			RouteID:                routeUUID.Bytes,
			MatchedRevisionIDs:     revIDs,
			MatchedRevisionNumbers: intRevNums,
			MatchKind:              duplicates.MatchKind(kindStr),
			RouteTitle:             title,
			IsPublished:            published,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: iterate duplicate candidate rows: %w", duplicates.ErrStorageFailure, err)
	}
	return results, nil
}
