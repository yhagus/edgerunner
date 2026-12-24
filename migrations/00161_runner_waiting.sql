-- +goose Up
-- When a queued turn or Test Run began to wait for a free runner. NULL when it
-- never had to.
ALTER TABLE chat_turns ADD COLUMN waiting_since timestamptz;
ALTER TABLE test_runs ADD COLUMN waiting_since timestamptz;

-- +goose Down
ALTER TABLE test_runs DROP COLUMN waiting_since;
ALTER TABLE chat_turns DROP COLUMN waiting_since;
