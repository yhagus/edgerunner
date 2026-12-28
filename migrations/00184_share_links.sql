-- +goose Up
CREATE TABLE share_links (
    id text PRIMARY KEY,
    snapshot_id text NOT NULL UNIQUE,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    test_run_id uuid NOT NULL REFERENCES test_runs(id) ON DELETE CASCADE,
    publisher_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    internal_name text NOT NULL,
    revision text NOT NULL,
    report jsonb NOT NULL,
    expires_at timestamptz,
    view_count bigint NOT NULL DEFAULT 0,
    first_viewed_at timestamptz,
    last_viewed_at timestamptz,
    revoked boolean NOT NULL DEFAULT false
);
CREATE INDEX share_links_source_idx ON share_links(project_id, test_run_id);

-- +goose Down
DROP TABLE share_links;
