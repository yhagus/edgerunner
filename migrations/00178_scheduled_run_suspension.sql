-- +goose Up
-- Why the platform disabled the schedule: OWNER_REMOVED when the user it acted
-- for was removed from the Project. Empty when a user paused it.
ALTER TABLE scheduled_runs
    ADD COLUMN suspended_reason text NOT NULL DEFAULT '',
    ADD CHECK (suspended_reason = '' OR NOT enabled);

-- +goose Down
ALTER TABLE scheduled_runs DROP COLUMN suspended_reason;
