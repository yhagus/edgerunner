-- +goose Up
-- A message can also be about a due time that got no Test Run. It then has the
-- ID that the run would have had, and says why there is none.
ALTER TABLE webhook_deliveries RENAME COLUMN run_id TO id;
ALTER TABLE webhook_deliveries DROP CONSTRAINT webhook_deliveries_run_id_fkey;
ALTER TABLE webhook_deliveries
    ADD COLUMN test_run_id uuid REFERENCES test_runs(id) ON DELETE CASCADE,
    ADD COLUMN due_at timestamptz,
    ADD COLUMN due_reason text NOT NULL DEFAULT '';
UPDATE webhook_deliveries SET test_run_id = id;
ALTER TABLE webhook_deliveries
    ADD CHECK ((test_run_id IS NULL) = (due_reason <> '')),
    ADD CHECK ((due_at IS NULL) = (due_reason = ''));
CREATE INDEX webhook_deliveries_test_run_idx ON webhook_deliveries (test_run_id) WHERE test_run_id IS NOT NULL;

-- The reasons that the webhook got since the schedule last launched a run.
ALTER TABLE scheduled_runs ADD COLUMN reported_reasons jsonb NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE scheduled_runs DROP COLUMN reported_reasons;
DELETE FROM webhook_deliveries WHERE test_run_id IS NULL;
ALTER TABLE webhook_deliveries DROP COLUMN test_run_id, DROP COLUMN due_at, DROP COLUMN due_reason;
ALTER TABLE webhook_deliveries RENAME COLUMN id TO run_id;
ALTER TABLE webhook_deliveries ADD CONSTRAINT webhook_deliveries_run_id_fkey FOREIGN KEY (run_id) REFERENCES test_runs(id) ON DELETE CASCADE;
