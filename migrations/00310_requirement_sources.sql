-- +goose Up
-- Where an imported requirement comes from, and whether the source states it or
-- the agent inferred it. Both are empty for one written by hand.
ALTER TABLE business_requirements
    ADD COLUMN source text NOT NULL DEFAULT '',
    ADD COLUMN basis text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE business_requirements
    DROP COLUMN source,
    DROP COLUMN basis;
