-- +goose Up
-- Proposed changes to a confirmed Agreed Scope, with the external decision on
-- each. Rows are kept whatever their status.
CREATE TABLE acceptance_scope_changes (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    -- The agreement revision that the change was proposed against.
    base_revision integer NOT NULL,
    status text NOT NULL CHECK (status IN ('pending', 'approved', 'rejected', 'superseded')),
    reason text NOT NULL,
    representative text NOT NULL,
    responsible_people jsonb NOT NULL,
    raised_on date NOT NULL,
    -- Each requirement before and after.
    differences jsonb NOT NULL,
    supersedes_id uuid REFERENCES acceptance_scope_changes(id) ON DELETE CASCADE,
    proposed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    proposed_by_name text NOT NULL,
    created_at timestamptz NOT NULL,
    -- The decision; null while pending or superseded.
    evidence text,
    decided_on date,
    recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
    recorded_by_name text,
    recorded_at timestamptz,
    -- The agreement revision that approval made.
    revision integer,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (review_id, revision) REFERENCES acceptance_agreements (review_id, revision) ON DELETE CASCADE
);
CREATE INDEX acceptance_scope_changes_review_idx ON acceptance_scope_changes (project_id, review_id, id);
CREATE INDEX acceptance_scope_changes_revision_idx ON acceptance_scope_changes (review_id, revision);
CREATE INDEX acceptance_scope_changes_supersedes_idx ON acceptance_scope_changes (supersedes_id);
CREATE INDEX acceptance_scope_changes_proposed_by_idx ON acceptance_scope_changes (proposed_by);
CREATE INDEX acceptance_scope_changes_recorded_by_idx ON acceptance_scope_changes (recorded_by);

-- +goose Down
DROP TABLE acceptance_scope_changes;
