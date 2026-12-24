-- +goose Up
ALTER TABLE test_runs
    -- Whether the browser of the run can be watched. A mode without a screen
    -- has none.
    ADD COLUMN preview text NOT NULL DEFAULT 'none' CHECK (preview IN ('none', 'starting', 'live', 'ended')),
    -- How long that browser waits before each action.
    ADD COLUMN slow_motion_ms integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE test_runs DROP COLUMN preview, DROP COLUMN slow_motion_ms;
