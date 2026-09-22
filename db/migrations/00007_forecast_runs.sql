-- +goose Up

-- One run identity this capability has learned of, whether through
-- monitored sync or an arbitrary point query (SPEC.md "Model runs and
-- promotion": the source-reported modelRun timestamp is the run identity).
-- Rows are never updated after insert; distinct (model, grid, model_run)
-- combinations each get exactly one id via get-or-create, mirroring
-- forecast_target_revisions' UpsertForecastTargetRevision idiom.
CREATE TABLE forecast_runs (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	model TEXT NOT NULL CHECK (model <> ''),
	grid TEXT NOT NULL CHECK (grid <> ''),
	model_run TIMESTAMPTZ NOT NULL,
	observed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (model, grid, model_run)
);

-- The single current-observed-run pointer per (model, grid): the newest run
-- any caller has learned of, advanced monotonically (ADR 0037; SPEC.md).
-- Never rewritten to an older run.
CREATE TABLE forecast_observed_runs (
	model TEXT NOT NULL,
	grid TEXT NOT NULL,
	current_run_id BIGINT NOT NULL REFERENCES forecast_runs (id),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (model, grid)
);

-- The single current-promoted-run pointer per (model, grid): the newest run
-- for which every target revision active at pass start was attempted at
-- least once (ADR 0037). Monitored current reads use this pointer, never
-- forecast_observed_runs.
CREATE TABLE forecast_promoted_runs (
	model TEXT NOT NULL,
	grid TEXT NOT NULL,
	current_run_id BIGINT NOT NULL REFERENCES forecast_runs (id),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	PRIMARY KEY (model, grid)
);

-- One attempt to reconcile every target revision active at the moment sync
-- began, against one candidate run. run_id is fixed at pass creation (FC-18
-- task contract, "Open questions" 3): a pass always targets exactly one run.
CREATE TABLE forecast_sync_passes (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	run_id BIGINT NOT NULL REFERENCES forecast_runs (id),
	started_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The exact set of target revisions active when a pass began, and each
-- one's terminal attempt outcome. attempted_at IS NULL means pending;
-- promotion requires every row for the pass to be non-NULL (ADR 0037).
-- succeeded distinguishes a terminal failure from a terminal success without
-- yet classifying the failure reason (FC-20 owns safe reason codes).
CREATE TABLE forecast_sync_pass_targets (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	pass_id BIGINT NOT NULL REFERENCES forecast_sync_passes (id),
	target_revision_id BIGINT NOT NULL REFERENCES forecast_target_revisions (id),
	attempted_at TIMESTAMPTZ,
	succeeded BOOLEAN NOT NULL DEFAULT false,
	UNIQUE (pass_id, target_revision_id)
);

-- +goose Down
DROP TABLE forecast_sync_pass_targets;
DROP TABLE forecast_sync_passes;
DROP TABLE forecast_promoted_runs;
DROP TABLE forecast_observed_runs;
DROP TABLE forecast_runs;
