-- +goose Up
ALTER TABLE share_links ADD COLUMN password_digest text NOT NULL DEFAULT '';
ALTER TABLE finding_share_links ADD COLUMN password_digest text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE finding_share_links DROP COLUMN password_digest;
ALTER TABLE share_links DROP COLUMN password_digest;
