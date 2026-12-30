-- +goose Up
-- Private drafts of Progress Reports and Acceptance Reports. snapshot holds the
-- official figures as prepared and is never updated.
CREATE TABLE acceptance_reports (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    type text NOT NULL,
    template text NOT NULL,
    title text NOT NULL,
    commentary jsonb NOT NULL,
    suggestions jsonb NOT NULL,
    evidence_ids jsonb NOT NULL,
    candidate_ids jsonb NOT NULL,
    snapshot jsonb NOT NULL,
    previous_report_id uuid REFERENCES acceptance_reports(id) ON DELETE SET NULL,
    effective_at timestamptz NOT NULL,
    version integer NOT NULL,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_by_name text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_reports_review_idx ON acceptance_reports (project_id, review_id, effective_at DESC);
CREATE INDEX acceptance_reports_previous_report_id_idx ON acceptance_reports (previous_report_id);
CREATE INDEX acceptance_reports_created_by_idx ON acceptance_reports (created_by);

-- +goose Down
DROP TABLE acceptance_reports;
