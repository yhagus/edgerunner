-- +goose Up
ALTER TABLE share_links ADD COLUMN password_attempts integer NOT NULL DEFAULT 0, ADD COLUMN password_attempted_at timestamptz;
ALTER TABLE finding_share_links ADD COLUMN password_attempts integer NOT NULL DEFAULT 0, ADD COLUMN password_attempted_at timestamptz;

-- +goose Down
ALTER TABLE finding_share_links DROP COLUMN password_attempts, DROP COLUMN password_attempted_at;
ALTER TABLE share_links DROP COLUMN password_attempts, DROP COLUMN password_attempted_at;
