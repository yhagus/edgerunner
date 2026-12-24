-- +goose Up
CREATE TABLE scheduled_runs (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    -- A preset cannot be deleted while a schedule uses it.
    run_preset_id uuid NOT NULL REFERENCES run_presets(id),
    name text NOT NULL,
    cron text NOT NULL,
    time_zone text NOT NULL,
    enabled boolean NOT NULL,
    -- The user the runs act for, NULL after the account was deleted.
    owner_id uuid REFERENCES users(id) ON DELETE SET NULL,
    next_run_at timestamptz,
    -- A due time that a worker took, with the ID its run has or will get. They
    -- are set until the outcome is known, so that another worker can finish
    -- what a crash interrupted without launching the run twice.
    pending_run_id uuid,
    pending_due_at timestamptz,
    pending_since timestamptz,
    -- What came of the latest due time. Empty before the first one.
    last_due_at timestamptz,
    last_outcome text NOT NULL DEFAULT '' CHECK (last_outcome IN ('', 'launched', 'skipped', 'failed')),
    last_reason text NOT NULL DEFAULT '',
    -- The failure webhook. Without one, the kind is empty.
    webhook_kind text NOT NULL DEFAULT '' CHECK (webhook_kind IN ('', 'slack', 'discord', 'generic')),
    -- Encrypted for "<id>:webhook_url" and "<id>:webhook_headers".
    webhook_url bytea,
    webhook_headers bytea,
    webhook_header_names jsonb NOT NULL DEFAULT '[]',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    -- Counts the changes, so that a worker never acts on an old schedule.
    version integer NOT NULL,
    UNIQUE (project_id, name),
    CHECK (enabled = (next_run_at IS NOT NULL)),
    CHECK ((pending_run_id IS NULL) = (pending_due_at IS NULL) AND (pending_run_id IS NULL) = (pending_since IS NULL)),
    CHECK ((webhook_kind = '') = (webhook_url IS NULL))
);
CREATE INDEX scheduled_runs_preset_idx ON scheduled_runs (run_preset_id);
CREATE INDEX scheduled_runs_owner_idx ON scheduled_runs (owner_id);
CREATE INDEX scheduled_runs_due_idx ON scheduled_runs (next_run_at) WHERE enabled;
CREATE INDEX scheduled_runs_pending_idx ON scheduled_runs (id) WHERE pending_run_id IS NOT NULL;

ALTER TABLE test_runs
    -- The schedule that launched the run. The run keeps its name.
    ADD COLUMN scheduled_run_id uuid REFERENCES scheduled_runs(id) ON DELETE SET NULL,
    ADD COLUMN scheduled_run_name text NOT NULL DEFAULT '';
CREATE INDEX test_runs_scheduled_run_idx ON test_runs (scheduled_run_id, created_at DESC, id DESC) WHERE scheduled_run_id IS NOT NULL;

-- +goose Down
ALTER TABLE test_runs DROP COLUMN scheduled_run_id, DROP COLUMN scheduled_run_name;
DROP TABLE scheduled_runs;
