-- +goose Up
CREATE TABLE publication_drafts (
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    test_run_id uuid NOT NULL REFERENCES test_runs(id) ON DELETE CASCADE,
    publisher_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    internal_name text NOT NULL DEFAULT '',
    title text NOT NULL DEFAULT '',
    summary text NOT NULL DEFAULT '',
    limitations text NOT NULL DEFAULT '',
    recommendation text NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, test_run_id, publisher_id)
);

-- +goose Down
DROP TABLE publication_drafts;
