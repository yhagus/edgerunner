-- +goose Up
-- Who proposed an attempt, and the Test Runs, Test Artifacts and QA Findings it
-- cites, as they were then. No foreign keys: what was cited stays on record
-- when it is gone.
ALTER TABLE acceptance_verification_attempts
    ADD COLUMN origin text NOT NULL DEFAULT 'manual' CHECK (origin IN ('manual', 'agent')),
    ADD COLUMN cited jsonb NOT NULL DEFAULT '[]';

-- QA's refusal of a proposed result, at most one. An attempt is confirmed or
-- rejected, never both.
CREATE TABLE acceptance_verification_rejections (
    attempt_id uuid PRIMARY KEY REFERENCES acceptance_verification_attempts(id) ON DELETE CASCADE,
    rejected_by uuid REFERENCES users(id) ON DELETE SET NULL,
    rejected_by_name text NOT NULL,
    rejected_at timestamptz NOT NULL,
    reason text NOT NULL
);
CREATE INDEX acceptance_verification_rejections_rejected_by_idx ON acceptance_verification_rejections (rejected_by);

-- The criteria, each in one wording, that QA authorized the agent of the thread
-- to check.
ALTER TABLE chat_acceptance_focus ADD COLUMN checks jsonb NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE chat_acceptance_focus DROP COLUMN checks;
DROP TABLE acceptance_verification_rejections;
ALTER TABLE acceptance_verification_attempts DROP COLUMN cited, DROP COLUMN origin;
