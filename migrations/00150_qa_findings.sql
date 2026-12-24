-- +goose Up
CREATE TABLE qa_findings (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    title text NOT NULL,
    severity text NOT NULL CHECK (severity IN ('critical', 'high', 'medium', 'low')),
    status text NOT NULL CHECK (status IN ('draft', 'open', 'in_progress', 'resolved', 'dismissed')),
    description text NOT NULL,
    steps jsonb NOT NULL,
    -- A finding outlives everything it links to, so the row also keeps what
    -- the environment, the Test Run, its artifacts and the code were.
    environment_id uuid REFERENCES target_environments(id) ON DELETE SET NULL,
    environment_name text NOT NULL,
    web_base_url text NOT NULL,
    api_base_url text NOT NULL,
    -- Not foreign keys: the IDs stay in the exported reports. test_run is
    -- '{}' without a run.
    test_run jsonb NOT NULL,
    artifacts jsonb NOT NULL,
    -- Tracked Repository, branch, commit, path, lines and a copy of them.
    code_references jsonb NOT NULL,
    origin text NOT NULL CHECK (origin IN ('user', 'agent')),
    chat_thread_id uuid REFERENCES chat_threads(id) ON DELETE SET NULL,
    chat_turn_id uuid REFERENCES chat_turns(id) ON DELETE SET NULL,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_by_name text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    -- Counts the changes, so that simultaneous ones don't mix.
    version integer NOT NULL
);
CREATE INDEX qa_findings_project_idx ON qa_findings (project_id, created_at DESC, id DESC);
CREATE INDEX qa_findings_environment_idx ON qa_findings (environment_id) WHERE environment_id IS NOT NULL;
CREATE INDEX qa_findings_chat_thread_idx ON qa_findings (chat_thread_id) WHERE chat_thread_id IS NOT NULL;
CREATE INDEX qa_findings_chat_turn_idx ON qa_findings (chat_turn_id) WHERE chat_turn_id IS NOT NULL;
CREATE INDEX qa_findings_created_by_idx ON qa_findings (created_by);

-- +goose Down
DROP TABLE qa_findings;
