-- name: ListUnassignedRevisions :many
SELECT r.id
FROM routes ro
JOIN route_revisions r ON r.id = ro.current_public_revision_id
WHERE ro.withdrawn_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM route_revision_municipalities m
    WHERE m.route_revision_id = r.id AND m.boundary_edition = sqlc.arg(boundary_edition)
  )
ORDER BY r.id
LIMIT sqlc.arg(row_limit)::int;

-- name: AssignRevisionMunicipalities :one
-- Lengths are summed segment by segment so that a track walked twice counts
-- twice; overlaying the whole line would merge the repeated stretches.
WITH boundaries AS MATERIALIZED (
  SELECT b.code, ST_Transform(ST_SetSRID(ST_GeomFromWKB(b.wkb), 4258), 25829) AS geom
  FROM (
    SELECT unnest(sqlc.arg(codes)::text[]) AS code, unnest(sqlc.arg(wkbs)::bytea[]) AS wkb
  ) AS b
), crossed AS (
  SELECT r.id, b.code, b.geom
  FROM route_revisions r
  JOIN boundaries b ON ST_Intersects(ST_Transform(r.track, 25829), b.geom)
  WHERE r.id = ANY(sqlc.arg(revision_ids)::bigint[])
), segments AS MATERIALIZED (
  SELECT r.id, ST_Transform(d.geom, 25829) AS geom
  FROM route_revisions r
  CROSS JOIN LATERAL ST_DumpSegments(r.track) AS d
  WHERE r.id = ANY(sqlc.arg(revision_ids)::bigint[])
), totals AS (
  SELECT id, sum(ST_Length(geom)) AS total_m FROM segments GROUP BY id
), shares AS (
  SELECT c.id, c.code, sum(
    CASE WHEN ST_Covers(c.geom, s.geom) THEN ST_Length(s.geom)
         ELSE ST_Length(ST_Intersection(s.geom, c.geom))
    END) AS length_m
  FROM crossed c
  JOIN segments s ON s.id = c.id AND ST_Intersects(c.geom, s.geom)
  GROUP BY c.id, c.code
), ranked AS (
  SELECT id, code, length_m,
         row_number() OVER (PARTITION BY id ORDER BY length_m DESC, code) AS position
  FROM shares
  WHERE length_m > 0
), stale AS (
  DELETE FROM route_revision_municipalities m
  WHERE m.boundary_edition <> sqlc.arg(boundary_edition)
    AND m.route_revision_id IN (SELECT id FROM ranked)
), inserted AS (
  INSERT INTO route_revision_municipalities (route_revision_id, boundary_edition, municipality_code, length_m)
  SELECT k.id, sqlc.arg(boundary_edition), k.code, k.length_m
  FROM ranked k
  JOIN totals t ON t.id = k.id
  WHERE k.position = 1 OR k.length_m >= 0.1 * t.total_m
  ON CONFLICT DO NOTHING
  RETURNING route_revision_id
)
SELECT count(DISTINCT route_revision_id)::int AS assigned FROM inserted;
