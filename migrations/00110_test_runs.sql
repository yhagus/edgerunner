-- +goose Up
CREATE TABLE test_runs (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    -- The history of a run outlives its Target Environment and the user who
    -- launched it, so the row also keeps what the environment was.
    environment_id uuid REFERENCES target_environments(id) ON DELETE SET NULL,
    environment_name text NOT NULL,
    web_base_url text NOT NULL,
    api_base_url text NOT NULL,
    launched_by uuid REFERENCES users(id) ON DELETE SET NULL,
    -- The Chat Thread whose agent launched the run, if any. The run and its
    -- Test Artifacts stay when the thread is deleted.
    chat_thread_id uuid REFERENCES chat_threads(id) ON DELETE SET NULL,
    mode text NOT NULL CHECK (mode IN ('exploratory', 'ui_live', 'ui_headless', 'api_only')),
    -- The selection: paths of Test Specs and tags. Empty means all.
    files jsonb NOT NULL,
    tags jsonb NOT NULL,
    retries integer NOT NULL,
    -- The ref of every Tracked Repository when the run was launched, with the
    -- commit where one was found.
    refs jsonb NOT NULL,
    -- The commit of the QA Assets that ran. Empty before the start and for the
    -- uncommitted files of an agent.
    assets_commit text NOT NULL DEFAULT '',
    status text NOT NULL CHECK (status IN ('queued', 'running', 'passed', 'failed', 'cancelled', 'timed_out', 'error')),
    failure_code text NOT NULL DEFAULT '',
    failure_detail text NOT NULL DEFAULT '',
    -- Tests, not attempts. total is what Playwright found.
    total integer NOT NULL DEFAULT 0,
    passed integer NOT NULL DEFAULT 0,
    failed integer NOT NULL DEFAULT 0,
    skipped integer NOT NULL DEFAULT 0,
    flaky integer NOT NULL DEFAULT 0,
    results_truncated boolean NOT NULL DEFAULT false,
    -- Files that were not stored as Test Artifacts: how many, and the first of
    -- them with the reason.
    omitted_count integer NOT NULL DEFAULT 0,
    omitted jsonb NOT NULL DEFAULT '[]',
    created_at timestamptz NOT NULL,
    started_at timestamptz,
    cancel_requested_at timestamptz,
    finished_at timestamptz,
    CHECK ((finished_at IS NULL) = (status IN ('queued', 'running')))
);
CREATE INDEX test_runs_project_idx ON test_runs (project_id, created_at DESC, id DESC);
CREATE INDEX test_runs_environment_idx ON test_runs (environment_id);
CREATE INDEX test_runs_launched_by_idx ON test_runs (launched_by);
CREATE INDEX test_runs_chat_thread_idx ON test_runs (chat_thread_id) WHERE chat_thread_id IS NOT NULL;
CREATE INDEX test_runs_unfinished_idx ON test_runs (status) WHERE finished_at IS NULL;

-- +goose Down
-- Leaves the Test Artifacts of the runs to their retention.
DROP TABLE test_runs;
