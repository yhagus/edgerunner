-- +goose Up
ALTER TABLE publication_drafts ADD COLUMN template text NOT NULL DEFAULT '', ADD COLUMN show_results boolean NOT NULL DEFAULT false, ADD COLUMN show_failures boolean NOT NULL DEFAULT false, ADD COLUMN results_json text NOT NULL DEFAULT '[]', ADD COLUMN qa_notes text NOT NULL DEFAULT '', ADD COLUMN hidden_sections_json text NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE publication_drafts DROP COLUMN template, DROP COLUMN show_results, DROP COLUMN show_failures, DROP COLUMN results_json, DROP COLUMN qa_notes, DROP COLUMN hidden_sections_json;
