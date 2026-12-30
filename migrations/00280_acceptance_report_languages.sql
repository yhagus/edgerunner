-- +goose Up
-- The language of a report draft, and the translations of its business texts
-- with their human review.
ALTER TABLE acceptance_reports
    ADD COLUMN language text NOT NULL DEFAULT 'en',
    ADD COLUMN translations jsonb NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE acceptance_reports
    DROP COLUMN language,
    DROP COLUMN translations;
