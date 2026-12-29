-- +goose Up
CREATE TABLE finding_publication_drafts (
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    finding_id uuid NOT NULL REFERENCES qa_findings(id) ON DELETE CASCADE,
    publisher_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    content jsonb NOT NULL,
    revision text NOT NULL,
    reviewed boolean NOT NULL DEFAULT false,
    reviewed_warnings text NOT NULL DEFAULT '',
    PRIMARY KEY (project_id, finding_id, publisher_id)
);

-- +goose Down
DROP TABLE finding_publication_drafts;
