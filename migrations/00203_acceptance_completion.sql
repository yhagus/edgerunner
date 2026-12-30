-- +goose Up
-- Completion freezes a review: nothing below it changes afterwards. summary is
-- the AcceptanceSummary as completed, in protobuf JSON. A Follow-up Review
-- links to the completed review it follows up on.
ALTER TABLE acceptance_reviews
    ADD COLUMN follow_up_of uuid,
    ADD COLUMN completed_at timestamptz,
    ADD COLUMN completed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN completed_by_name text,
    ADD COLUMN summary jsonb,
    ADD FOREIGN KEY (project_id, follow_up_of) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE;
CREATE INDEX acceptance_reviews_follow_up_idx ON acceptance_reviews (project_id, follow_up_of);
CREATE INDEX acceptance_reviews_completed_by_idx ON acceptance_reviews (completed_by);

-- A decision of a Follow-up Review can supersede one of an earlier review.
ALTER TABLE acceptance_decisions
    ADD COLUMN supersedes_prior_id uuid REFERENCES acceptance_decisions(id) ON DELETE CASCADE,
    ADD COLUMN reason text NOT NULL DEFAULT '';
CREATE INDEX acceptance_decisions_supersedes_prior_idx ON acceptance_decisions (supersedes_prior_id);

-- +goose Down
ALTER TABLE acceptance_decisions DROP COLUMN supersedes_prior_id, DROP COLUMN reason;
ALTER TABLE acceptance_reviews
    DROP COLUMN follow_up_of, DROP COLUMN completed_at, DROP COLUMN completed_by,
    DROP COLUMN completed_by_name, DROP COLUMN summary;
