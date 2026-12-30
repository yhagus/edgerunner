-- +goose Up
-- Issued editions of reports. Nothing updates a row: a correction is another
-- edition. media of a draft is the selected screenshots and recordings.
ALTER TABLE acceptance_reports
    ADD COLUMN media jsonb NOT NULL DEFAULT '[]';

CREATE TABLE acceptance_report_references (
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    sequence integer NOT NULL,
    PRIMARY KEY (project_id, review_id),
    UNIQUE (project_id, sequence),
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);

CREATE TABLE acceptance_report_editions (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    report_id uuid NOT NULL REFERENCES acceptance_reports(id) ON DELETE CASCADE,
    type text NOT NULL,
    number integer NOT NULL,
    reference text NOT NULL,
    title text NOT NULL,
    language text NOT NULL,
    template text NOT NULL,
    reason text NOT NULL,
    content jsonb NOT NULL,
    media jsonb NOT NULL,
    digest text NOT NULL,
    issued_by uuid REFERENCES users(id) ON DELETE SET NULL,
    issued_by_name text NOT NULL,
    issued_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX acceptance_report_editions_acceptance_idx ON acceptance_report_editions (review_id, number) WHERE type = 'acceptance';
CREATE UNIQUE INDEX acceptance_report_editions_progress_idx ON acceptance_report_editions (report_id, number) WHERE type = 'progress';
CREATE INDEX acceptance_report_editions_review_idx ON acceptance_report_editions (project_id, review_id, issued_at DESC);
CREATE INDEX acceptance_report_editions_report_id_idx ON acceptance_report_editions (report_id);
CREATE INDEX acceptance_report_editions_issued_by_idx ON acceptance_report_editions (issued_by);

-- +goose Down
DROP TABLE acceptance_report_editions;
DROP TABLE acceptance_report_references;
ALTER TABLE acceptance_reports
    DROP COLUMN media;
