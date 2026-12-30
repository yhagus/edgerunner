-- +goose Up
-- Who is responsible for an Acceptance Review or one of its Business Areas.
-- A row is never removed: revoking it sets revoked_at.
CREATE TABLE acceptance_assignments (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    participant text NOT NULL,
    responsibility text NOT NULL CHECK (responsibility IN
        ('decision_maker', 'advisory_reviewer', 'business_reviewer', 'delivery_representative', 'business_representative')),
    -- Null for the whole review. No foreign key: the agreement keeps the area.
    area_id uuid,
    area_name text NOT NULL,
    assigned_by uuid REFERENCES users(id) ON DELETE SET NULL,
    assigned_by_name text NOT NULL,
    assigned_at timestamptz NOT NULL,
    revoked_by uuid REFERENCES users(id) ON DELETE SET NULL,
    revoked_by_name text,
    revoked_at timestamptz,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX acceptance_assignments_held_idx ON acceptance_assignments
    (review_id, responsibility, COALESCE(area_id, '00000000-0000-0000-0000-000000000000'), LOWER(participant))
    WHERE revoked_at IS NULL;
CREATE INDEX acceptance_assignments_review_idx ON acceptance_assignments (project_id, review_id, id);
CREATE INDEX acceptance_assignments_assigned_by_idx ON acceptance_assignments (assigned_by);
CREATE INDEX acceptance_assignments_revoked_by_idx ON acceptance_assignments (revoked_by);

-- Acceptance Decisions given outside Edgerunner. Rows are never changed: a
-- later one of the same assignment supersedes.
CREATE TABLE acceptance_decisions (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    assignment_id uuid NOT NULL REFERENCES acceptance_assignments(id) ON DELETE CASCADE,
    decision_maker text NOT NULL,
    responsibility text NOT NULL CHECK (responsibility IN ('decision_maker', 'advisory_reviewer')),
    area_id uuid,
    area_name text NOT NULL,
    agreement_revision integer NOT NULL,
    outcome text NOT NULL CHECK (outcome IN ('accepted', 'accepted_with_conditions', 'changes_required', 'decision_deferred')),
    decided_on date NOT NULL,
    evidence text NOT NULL,
    supersedes_id uuid REFERENCES acceptance_decisions(id) ON DELETE CASCADE,
    recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
    recorded_by_name text NOT NULL,
    recorded_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (review_id, agreement_revision) REFERENCES acceptance_agreements (review_id, revision) ON DELETE CASCADE
);
CREATE INDEX acceptance_decisions_review_idx ON acceptance_decisions (project_id, review_id, id);
CREATE INDEX acceptance_decisions_agreement_idx ON acceptance_decisions (review_id, agreement_revision);
CREATE INDEX acceptance_decisions_assignment_idx ON acceptance_decisions (assignment_id, id);
CREATE INDEX acceptance_decisions_supersedes_idx ON acceptance_decisions (supersedes_id);
CREATE INDEX acceptance_decisions_recorded_by_idx ON acceptance_decisions (recorded_by);

-- The Acceptance Conditions of a decision, apart so that they can be followed
-- up one by one.
CREATE TABLE acceptance_conditions (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    decision_id uuid NOT NULL REFERENCES acceptance_decisions(id) ON DELETE CASCADE,
    position integer NOT NULL,
    commitment text NOT NULL,
    owner text NOT NULL,
    due_on date NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_conditions_review_idx ON acceptance_conditions (project_id, review_id);
CREATE INDEX acceptance_conditions_decision_idx ON acceptance_conditions (decision_id, position);

-- Roles that can own a Project get the new permission of the owner.
-- Installations without roles get it from the seed.
INSERT INTO role_permissions (role_id, permission)
SELECT id, 'user_acceptance:assign' FROM roles WHERE name IN ('admin', 'qa_engineer') AND is_system
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission = 'user_acceptance:assign';
DROP TABLE acceptance_conditions;
DROP TABLE acceptance_decisions;
DROP TABLE acceptance_assignments;
