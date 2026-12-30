-- +goose Up
-- Rows of both are never changed: a later one supersedes.
CREATE TABLE acceptance_reverifications (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    requirement_id uuid NOT NULL,
    criterion_id uuid NOT NULL,
    criterion_text text NOT NULL,
    wording_revision integer NOT NULL,
    agreement_revision integer NOT NULL,
    reason text NOT NULL,
    recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
    recorded_by_name text NOT NULL,
    recorded_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_reverifications_review_idx ON acceptance_reverifications (project_id, review_id, id);
CREATE INDEX acceptance_reverifications_recorded_by_idx ON acceptance_reverifications (recorded_by);

-- QA's Business Readiness recommendations, apart from stakeholder decisions.
CREATE TABLE acceptance_readiness_recommendations (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    agreement_revision integer NOT NULL,
    status text NOT NULL CHECK (status IN ('ready', 'ready_with_conditions', 'not_ready', 'insufficient_evidence')),
    summary text NOT NULL,
    next_actions jsonb NOT NULL,
    recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
    recorded_by_name text NOT NULL,
    recorded_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_readiness_recommendations_review_idx ON acceptance_readiness_recommendations (project_id, review_id, id);
CREATE INDEX acceptance_readiness_recommendations_recorded_by_idx ON acceptance_readiness_recommendations (recorded_by);

-- +goose Down
DROP TABLE acceptance_readiness_recommendations;
DROP TABLE acceptance_reverifications;
