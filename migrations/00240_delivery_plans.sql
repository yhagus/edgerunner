-- +goose Up
-- The target date and Planned Checkpoints of a review. A version is never
-- changed: a later one supersedes it.
CREATE TABLE acceptance_delivery_plans (
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    version integer NOT NULL,
    target_date date,
    checkpoints jsonb NOT NULL,
    recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
    recorded_by_name text NOT NULL,
    recorded_at timestamptz NOT NULL,
    PRIMARY KEY (review_id, version),
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_delivery_plans_recorded_by_idx ON acceptance_delivery_plans (recorded_by);

-- +goose Down
DROP TABLE acceptance_delivery_plans;
