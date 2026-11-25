-- +goose Up

ALTER TABLE route_withdrawal_decisions
    ADD COLUMN source_withdrawn_through_revision INTEGER
        CHECK (
            source_withdrawn_through_revision IS NULL OR
            (source_withdrawn_through_revision > 0 AND actor IN ('sync:osm', 'sync:xunta'))
        );

-- +goose Down
LOCK TABLE route_withdrawal_decisions IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM route_withdrawal_decisions WHERE source_withdrawn_through_revision IS NOT NULL) THEN
        RAISE EXCEPTION 'route_withdrawal_decisions contains source withdrawal limits';
    END IF;
END;
$$;
-- +goose StatementEnd
ALTER TABLE route_withdrawal_decisions DROP COLUMN source_withdrawn_through_revision;
