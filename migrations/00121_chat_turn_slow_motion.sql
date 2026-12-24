-- +goose Up
-- How long a browser that the agent drives waits before each action.
ALTER TABLE chat_turns ADD COLUMN slow_motion_ms integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE chat_turns DROP COLUMN slow_motion_ms;
