-- +goose Up
-- What a user selected for a Chat Thread, which is private like the thread.
CREATE TABLE chat_acceptance_focus (
    thread_id uuid PRIMARY KEY REFERENCES chat_threads(id) ON DELETE CASCADE,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    -- A Business Area of the agreement when it was selected, or NULL for all.
    area_id uuid,
    area_name text NOT NULL,
    testing_focus text NOT NULL,
    updated_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX chat_acceptance_focus_review_idx ON chat_acceptance_focus (project_id, review_id);

-- Which Scenarios and Test Specs cover one wording of a criterion of a review.
-- An unconfirmed row is a proposal that only its proposer sees.
CREATE TABLE acceptance_coverage (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    requirement_id uuid NOT NULL,
    criterion_id uuid NOT NULL,
    wording_revision integer NOT NULL,
    coverage text NOT NULL CHECK (coverage IN ('covered', 'partial', 'missing', 'manual')),
    -- Paths in the QA Assets.
    assets jsonb NOT NULL,
    note text NOT NULL,
    proposed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    proposed_by_name text NOT NULL,
    proposed_at timestamptz NOT NULL,
    confirmed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    confirmed_by_name text NOT NULL,
    confirmed_at timestamptz,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX acceptance_coverage_proposal_idx ON acceptance_coverage (review_id, criterion_id, wording_revision, proposed_by) WHERE confirmed_at IS NULL;
CREATE UNIQUE INDEX acceptance_coverage_confirmed_idx ON acceptance_coverage (review_id, criterion_id, wording_revision) WHERE confirmed_at IS NOT NULL;
CREATE INDEX acceptance_coverage_review_idx ON acceptance_coverage (project_id, review_id);
CREATE INDEX acceptance_coverage_proposed_by_idx ON acceptance_coverage (proposed_by);
CREATE INDEX acceptance_coverage_confirmed_by_idx ON acceptance_coverage (confirmed_by);

-- Risks beyond the agreement that the agent suggested to a user.
CREATE TABLE acceptance_risks (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    description text NOT NULL,
    reason text NOT NULL,
    proposed_by uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    proposed_at timestamptz NOT NULL,
    UNIQUE (review_id, proposed_by, description),
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_risks_review_idx ON acceptance_risks (project_id, review_id);
CREATE INDEX acceptance_risks_proposed_by_idx ON acceptance_risks (proposed_by);

-- +goose Down
DROP TABLE acceptance_risks;
DROP TABLE acceptance_coverage;
DROP TABLE chat_acceptance_focus;
