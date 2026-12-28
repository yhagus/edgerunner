-- +goose Up
ALTER TABLE publication_drafts ADD COLUMN revision text NOT NULL DEFAULT '', ADD COLUMN reviewed boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE publication_drafts DROP COLUMN revision, DROP COLUMN reviewed;
