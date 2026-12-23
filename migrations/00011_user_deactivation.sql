-- +goose Up
-- Set while an administrator keeps the account from signing in.
ALTER TABLE users ADD COLUMN deactivated_at timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN deactivated_at;
