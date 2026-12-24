-- +goose Up
CREATE TABLE run_presets (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name text NOT NULL,
    description text NOT NULL,
    -- NULL after the Target Environment was deleted. The preset stays, and
    -- needs another one before it can be launched.
    environment_id uuid REFERENCES target_environments(id) ON DELETE SET NULL,
    -- The selection of a Test Run.
    mode text NOT NULL CHECK (mode IN ('ui_live', 'ui_headless', 'api_only')),
    files jsonb NOT NULL,
    tags jsonb NOT NULL,
    retries integer NOT NULL,
    slow_motion_ms integer NOT NULL,
    trace text NOT NULL,
    video text NOT NULL,
    screenshots text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (project_id, name)
);
CREATE INDEX run_presets_environment_idx ON run_presets (environment_id);

ALTER TABLE test_runs
    -- Whether Playwright records each: project_default, on, on_failure or off.
    ADD COLUMN trace text NOT NULL DEFAULT 'project_default',
    ADD COLUMN video text NOT NULL DEFAULT 'project_default',
    ADD COLUMN screenshots text NOT NULL DEFAULT 'project_default',
    -- The preset that launched the run. The run keeps its name.
    ADD COLUMN run_preset_id uuid REFERENCES run_presets(id) ON DELETE SET NULL,
    ADD COLUMN run_preset_name text NOT NULL DEFAULT '';
CREATE INDEX test_runs_run_preset_idx ON test_runs (run_preset_id) WHERE run_preset_id IS NOT NULL;

-- +goose Down
ALTER TABLE test_runs DROP COLUMN trace, DROP COLUMN video, DROP COLUMN screenshots, DROP COLUMN run_preset_id, DROP COLUMN run_preset_name;
DROP TABLE run_presets;
