-- +goose Up
-- The guardrails that an administrator chose. There is no row before the first
-- change: until then the RUNNER_* settings of the configuration apply.
CREATE TABLE runner_settings (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    max_concurrent integer NOT NULL CHECK (max_concurrent BETWEEN 1 AND 100),
    -- Workspaces are cleaned up on the assumption that no run takes longer than
    -- biz.MaxRunnerTimeout.
    turn_timeout_seconds integer NOT NULL CHECK (turn_timeout_seconds BETWEEN 1 AND 28800),
    run_timeout_seconds integer NOT NULL CHECK (run_timeout_seconds BETWEEN 1 AND 28800),
    idle_timeout_seconds integer NOT NULL CHECK (idle_timeout_seconds BETWEEN 1 AND 28800),
    max_prompt_turns integer NOT NULL CHECK (max_prompt_turns BETWEEN 1 AND 1000),
    -- 0 sets no budget.
    max_prompt_budget_usd double precision NOT NULL CHECK (max_prompt_budget_usd BETWEEN 0 AND 10000),
    updated_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE runner_settings;
