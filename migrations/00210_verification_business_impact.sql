-- +goose Up
-- What a confirmed failure costs the business, in QA's words; empty for none.
ALTER TABLE acceptance_verification_attempts ADD COLUMN business_impact text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE acceptance_verification_attempts DROP COLUMN business_impact;
