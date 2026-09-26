-- +goose Up

-- Editorial information for a route revision.
-- Supports canonical Galician text, optional Spanish text with review state,
-- rights and access review, curated duration, and documented editorial ascent.
-- All columns are nullable on creation so an RC-05 draft remains valid before
-- editorial data is entered.
ALTER TABLE route_revisions
	ADD COLUMN name_gl TEXT CHECK (name_gl IS NULL OR length(trim(name_gl)) > 0),
	ADD COLUMN short_description_gl TEXT CHECK (short_description_gl IS NULL OR length(trim(short_description_gl)) > 0),
	ADD COLUMN name_es TEXT CHECK (name_es IS NULL OR length(trim(name_es)) > 0),
	ADD COLUMN short_description_es TEXT CHECK (short_description_es IS NULL OR length(trim(short_description_es)) > 0),
	ADD COLUMN spanish_review_status TEXT CHECK (
		spanish_review_status IS NULL OR spanish_review_status IN ('pending', 'reviewed')
	),
	ADD COLUMN author TEXT CHECK (author IS NULL OR length(trim(author)) > 0),
	ADD COLUMN rights_basis TEXT CHECK (
		rights_basis IS NULL OR rights_basis IN ('license', 'express_permission')
	),
	ADD COLUMN rights_description TEXT CHECK (
		rights_description IS NULL OR length(trim(rights_description)) > 0
	),
	ADD COLUMN public_attribution TEXT CHECK (
		public_attribution IS NULL OR length(trim(public_attribution)) > 0
	),
	ADD COLUMN permission_evidence_reference TEXT CHECK (
		permission_evidence_reference IS NULL OR length(trim(permission_evidence_reference)) > 0
	),
	ADD COLUMN rights_reviewed_at TIMESTAMPTZ,
	ADD COLUMN rights_review_status TEXT CHECK (
		rights_review_status IS NULL OR rights_review_status IN ('pending', 'permitted', 'denied')
	),
	ADD COLUMN access_reviewed_at TIMESTAMPTZ,
	ADD COLUMN access_review_status TEXT CHECK (
		access_review_status IS NULL OR access_review_status IN ('pending', 'permitted', 'denied')
	),
	ADD COLUMN permission_expires_at TIMESTAMPTZ,
	ADD COLUMN intended_duration_minutes INTEGER CHECK (
		intended_duration_minutes IS NULL OR intended_duration_minutes > 0
	),
	ADD COLUMN editorial_ascent_m DOUBLE PRECISION CHECK (
		editorial_ascent_m IS NULL OR (
			editorial_ascent_m >= 0 AND editorial_ascent_m < 'Infinity'::double precision
		)
	),
	ADD COLUMN editorial_ascent_source TEXT CHECK (
		(editorial_ascent_m IS NULL AND editorial_ascent_source IS NULL) OR
		(editorial_ascent_m IS NOT NULL AND editorial_ascent_source IS NOT NULL AND length(trim(editorial_ascent_source)) > 0)
	);

-- Ordered evaluation points selected from the route revision's track.
-- Each point references a zero-based index in the original GPX track and has an
-- editorial ordinal from 0 to 4 (at most 5 points).
CREATE TABLE route_revision_points (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	route_revision_id BIGINT NOT NULL REFERENCES route_revisions (id) ON DELETE CASCADE,
	ordinal INTEGER NOT NULL CHECK (ordinal >= 0 AND ordinal < 5),
	gpx_index INTEGER NOT NULL CHECK (gpx_index >= 0),
	gpx_elevation_m DOUBLE PRECISION CHECK (
		gpx_elevation_m IS NULL OR (
			gpx_elevation_m >= 0 AND gpx_elevation_m < 'Infinity'::double precision
		)
	),
	editorial_altitude_m DOUBLE PRECISION CHECK (
		editorial_altitude_m IS NULL OR (
			editorial_altitude_m >= 0 AND editorial_altitude_m < 'Infinity'::double precision
		)
	),
	editorial_altitude_source TEXT CHECK (
		(editorial_altitude_m IS NULL AND editorial_altitude_source IS NULL) OR
		(editorial_altitude_m IS NOT NULL AND editorial_altitude_source IS NOT NULL AND length(trim(editorial_altitude_source)) > 0)
	),
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (route_revision_id, ordinal),
	UNIQUE (route_revision_id, gpx_index)
);

CREATE INDEX route_revision_points_rev_idx ON route_revision_points (route_revision_id, ordinal);

-- +goose Down
DROP TABLE IF EXISTS route_revision_points;

ALTER TABLE route_revisions
	DROP COLUMN IF EXISTS name_gl,
	DROP COLUMN IF EXISTS short_description_gl,
	DROP COLUMN IF EXISTS name_es,
	DROP COLUMN IF EXISTS short_description_es,
	DROP COLUMN IF EXISTS spanish_review_status,
	DROP COLUMN IF EXISTS author,
	DROP COLUMN IF EXISTS rights_basis,
	DROP COLUMN IF EXISTS rights_description,
	DROP COLUMN IF EXISTS public_attribution,
	DROP COLUMN IF EXISTS permission_evidence_reference,
	DROP COLUMN IF EXISTS rights_reviewed_at,
	DROP COLUMN IF EXISTS rights_review_status,
	DROP COLUMN IF EXISTS access_reviewed_at,
	DROP COLUMN IF EXISTS access_review_status,
	DROP COLUMN IF EXISTS permission_expires_at,
	DROP COLUMN IF EXISTS intended_duration_minutes,
	DROP COLUMN IF EXISTS editorial_ascent_m,
	DROP COLUMN IF EXISTS editorial_ascent_source;
