-- +goose Up

-- Selection progress survives a failed expiry or closure transaction. The
-- sequence orders attempts even when their evaluation instants are equal;
-- this operational metadata neither authorizes nor records a business decision.
CREATE SEQUENCE route_reconciliation_attempt_order AS BIGINT;
CREATE TABLE route_reconciliation_attempts (
    route_revision_id BIGINT PRIMARY KEY REFERENCES route_revisions (id) ON DELETE CASCADE,
    attempted_at TIMESTAMPTZ NOT NULL,
    attempt_order BIGINT NOT NULL UNIQUE DEFAULT nextval('route_reconciliation_attempt_order'),
    CONSTRAINT route_reconciliation_attempt_order_positive CHECK (attempt_order > 0)
);
ALTER SEQUENCE route_reconciliation_attempt_order OWNED BY route_reconciliation_attempts.attempt_order;

-- +goose Down
-- Drops only selection metadata. Eligibility, decisions and retirement remain;
-- rollback loses fair ordering until this migration is reapplied.
DROP TABLE route_reconciliation_attempts;
