-- +goose Up
-- The latest attempt at each test of a Test Run.
CREATE TABLE test_run_results (
    run_id uuid NOT NULL REFERENCES test_runs(id) ON DELETE CASCADE,
    -- Playwright's ID of the test.
    test_id text NOT NULL,
    -- The order in which the tests started.
    position integer NOT NULL,
    title text NOT NULL,
    file text NOT NULL,
    line integer NOT NULL,
    status text NOT NULL CHECK (status IN ('running', 'passed', 'failed', 'skipped', 'flaky', 'interrupted')),
    attempts integer NOT NULL,
    duration_ms bigint NOT NULL,
    error text NOT NULL,
    PRIMARY KEY (run_id, test_id)
);
CREATE INDEX test_run_results_order_idx ON test_run_results (run_id, position);

-- +goose Down
DROP TABLE test_run_results;
