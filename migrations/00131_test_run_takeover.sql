-- +goose Up
ALTER TABLE test_runs
    -- The Browser Auth State that the tests start with. The label stays when
    -- the state is deleted, which tells such a run from one without a state.
    ADD COLUMN auth_state_id uuid REFERENCES browser_auth_states(id) ON DELETE SET NULL,
    ADD COLUMN auth_state_label text NOT NULL DEFAULT '',
    -- When the run is stopped at the latest. NULL before its tests start.
    ADD COLUMN time_limit_at timestamptz,
    -- For how long an Interactive Takeover held the automation.
    ADD COLUMN paused_ms bigint NOT NULL DEFAULT 0;
CREATE INDEX test_runs_auth_state_idx ON test_runs (auth_state_id) WHERE auth_state_id IS NOT NULL;

-- +goose Down
ALTER TABLE test_runs DROP COLUMN auth_state_id, DROP COLUMN auth_state_label, DROP COLUMN time_limit_at, DROP COLUMN paused_ms;
