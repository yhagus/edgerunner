-- +goose Up
ALTER TABLE publication_drafts ADD COLUMN reviewed_warnings text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE publication_drafts DROP COLUMN reviewed_warnings;
