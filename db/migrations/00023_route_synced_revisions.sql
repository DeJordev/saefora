-- +goose Up

-- A route revision arrives by one of two paths. A manual revision keeps the
-- editorial GPX workflow and its fields. A synced revision is derived from an
-- admitted open source: it stores no GPX and none of the manual editorial,
-- rights, permission or access-review fields, because the source's provenance
-- replaces them. Its source-supplied Galician description stays optional and
-- its duration, declared or estimated, must lie between 1 and 720 minutes.
ALTER TABLE route_revisions
	ADD COLUMN origin TEXT NOT NULL DEFAULT 'manual' CHECK (origin IN ('manual', 'synced')),
	ALTER COLUMN raw_gpx DROP NOT NULL,
	ADD CONSTRAINT route_revisions_origin_gpx CHECK ((origin = 'manual') = (raw_gpx IS NOT NULL)),
	ADD CONSTRAINT route_revisions_synced_without_editorial CHECK (
		origin = 'manual' OR (
			name_gl IS NULL AND name_es IS NULL AND short_description_es IS NULL AND
			spanish_review_status IS NULL AND author IS NULL AND rights_basis IS NULL AND
			rights_description IS NULL AND public_attribution IS NULL AND
			permission_evidence_reference IS NULL AND rights_reviewed_at IS NULL AND
			rights_review_status IS NULL AND access_reviewed_at IS NULL AND
			access_review_status IS NULL AND permission_expires_at IS NULL AND
			editorial_ascent_m IS NULL AND editorial_ascent_source IS NULL
		)
	),
	ADD CONSTRAINT route_revisions_synced_duration CHECK (
		origin = 'manual' OR (
			intended_duration_minutes IS NOT NULL AND intended_duration_minutes BETWEEN 1 AND 720
		)
	),
	ADD CONSTRAINT route_revisions_id_route_origin_key UNIQUE (id, route_id, origin);

-- The source identity of a synced route: one admitted provider and the stable
-- key of the record inside it. A route has at most one identity and an
-- identity belongs to one route forever, so a withdrawn route keeps it and a
-- reappearing record restores the same public id.
CREATE TABLE route_source_identities (
	route_id UUID PRIMARY KEY REFERENCES routes (id) ON DELETE RESTRICT,
	provider TEXT NOT NULL CHECK (provider IN ('osm', 'xunta')),
	source_key TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (provider, source_key),
	CONSTRAINT route_source_identities_key CHECK (
		(provider = 'osm' AND source_key ~ '^relation/[1-9][0-9]*$') OR
		(provider = 'xunta' AND source_key ~ '^[0-9]{4}/e[0-9]{2}[a-z]{0,2}$')
	)
);

-- The immutable provenance of one synced revision of a route with a source
-- identity. It holds the source name and its language, the licensed source,
-- the update date with its kind (a source record or file date, or only the
-- extraction instant), the Xunta portal date, the source version and content
-- digest, the route character, whether the duration was declared or
-- estimated, and the identified elevation input. The adapter writes it in the
-- transaction that inserts the revision; rows are never updated.
CREATE TABLE route_revision_sources (
	route_revision_id BIGINT PRIMARY KEY,
	route_id UUID NOT NULL REFERENCES route_source_identities (route_id) ON DELETE RESTRICT,
	origin TEXT NOT NULL DEFAULT 'synced' CHECK (origin = 'synced'),
	name_text TEXT NOT NULL CHECK (length(trim(name_text)) > 0),
	name_lang TEXT NOT NULL CHECK (name_lang IN ('gl', 'es', 'und')),
	source_url TEXT NOT NULL CHECK (source_url ~ '^https://[^[:space:]]+$'),
	license TEXT NOT NULL CHECK (length(trim(license)) > 0),
	license_url TEXT NOT NULL CHECK (license_url ~ '^https://[^[:space:]]+$'),
	attribution TEXT NOT NULL CHECK (length(trim(attribution)) > 0),
	attribution_url TEXT NOT NULL CHECK (attribution_url ~ '^https://[^[:space:]]+$'),
	author TEXT NOT NULL CHECK (length(trim(author)) > 0),
	extracted_at TIMESTAMPTZ NOT NULL,
	source_updated_on DATE,
	updated_on_kind TEXT NOT NULL CHECK (updated_on_kind IN ('source_record', 'source_file', 'extraction')),
	portal_updated_on DATE,
	source_version TEXT NOT NULL CHECK (length(trim(source_version)) > 0),
	content_sha256 TEXT NOT NULL CHECK (content_sha256 ~ '^[0-9a-f]{64}$'),
	route_character TEXT CHECK (route_character IS NULL OR route_character = 'tourist_route'),
	duration_kind TEXT NOT NULL CHECK (duration_kind IN ('declared', 'estimated')),
	elevation_model TEXT NOT NULL CHECK (length(trim(elevation_model)) > 0),
	elevation_license TEXT NOT NULL CHECK (length(trim(elevation_license)) > 0),
	elevation_license_url TEXT NOT NULL CHECK (elevation_license_url ~ '^https://[^[:space:]]+$'),
	elevation_attribution TEXT NOT NULL CHECK (length(trim(elevation_attribution)) > 0),
	elevation_input_sha256 TEXT NOT NULL CHECK (elevation_input_sha256 ~ '^[0-9a-f]{64}$'),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	FOREIGN KEY (route_revision_id, route_id, origin)
		REFERENCES route_revisions (id, route_id, origin) ON DELETE RESTRICT,
	CONSTRAINT route_revision_sources_updated_on CHECK (
		(updated_on_kind = 'extraction') = (source_updated_on IS NULL)
	)
);

-- +goose Down
-- Restoring raw_gpx as mandatory fails while any synced revision exists, so a
-- rollback never silently discards synced routes.
DROP TABLE IF EXISTS route_revision_sources;
DROP TABLE IF EXISTS route_source_identities;

ALTER TABLE route_revisions
	DROP CONSTRAINT IF EXISTS route_revisions_id_route_origin_key,
	DROP CONSTRAINT IF EXISTS route_revisions_synced_duration,
	DROP CONSTRAINT IF EXISTS route_revisions_synced_without_editorial,
	DROP CONSTRAINT IF EXISTS route_revisions_origin_gpx,
	ALTER COLUMN raw_gpx SET NOT NULL,
	DROP COLUMN IF EXISTS origin;
