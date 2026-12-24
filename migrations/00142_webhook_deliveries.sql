-- +goose Up
-- The messages about failed runs of Scheduled Runs with a webhook. The end of a
-- run and its message are stored together, so none is lost.
CREATE TABLE webhook_deliveries (
    run_id uuid PRIMARY KEY REFERENCES test_runs(id) ON DELETE CASCADE,
    scheduled_run_id uuid NOT NULL REFERENCES scheduled_runs(id) ON DELETE CASCADE,
    status text NOT NULL CHECK (status IN ('pending', 'delivered', 'failed')),
    -- Attempts that began, and when the next one may.
    attempts integer NOT NULL,
    next_attempt_at timestamptz NOT NULL,
    attempted_at timestamptz,
    -- The answer to the latest attempt: its HTTP status or 0, and why it failed.
    response_status integer NOT NULL DEFAULT 0,
    failure text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL
);
CREATE INDEX webhook_deliveries_schedule_idx ON webhook_deliveries (scheduled_run_id, created_at DESC);
CREATE INDEX webhook_deliveries_due_idx ON webhook_deliveries (next_attempt_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE webhook_deliveries;
