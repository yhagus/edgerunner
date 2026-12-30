-- +goose Up
CREATE TABLE business_areas (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    -- For the foreign key that keeps a requirement in its Project's areas.
    UNIQUE (project_id, id)
);
CREATE UNIQUE INDEX business_areas_name_idx ON business_areas (project_id, LOWER(name));

CREATE TABLE business_requirements (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    business_area_id uuid NOT NULL,
    -- Never changes.
    reference text NOT NULL,
    title text NOT NULL,
    description text NOT NULL,
    priority text NOT NULL CHECK (priority IN ('essential', 'important', 'desirable')),
    -- The Acceptance Criteria in order. Each keeps its ID through edits.
    criteria jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    -- Counts the changes, so that simultaneous ones don't mix.
    version integer NOT NULL,
    FOREIGN KEY (project_id, business_area_id) REFERENCES business_areas (project_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX business_requirements_reference_idx ON business_requirements (project_id, LOWER(reference));
CREATE INDEX business_requirements_area_idx ON business_requirements (project_id, business_area_id);

-- The number of the last Requirement Reference that was generated.
ALTER TABLE projects ADD COLUMN requirement_sequence integer NOT NULL DEFAULT 0;

-- Roles that exist already get the new permissions. Installations without
-- roles get them from the seed.
INSERT INTO role_permissions (role_id, permission)
SELECT r.id, p.permission
FROM roles r
JOIN (VALUES ('user_acceptance:read'), ('user_acceptance:create'), ('user_acceptance:update')) AS p(permission)
    ON r.name IN ('admin', 'qa_engineer') OR (r.name = 'viewer' AND p.permission = 'user_acceptance:read')
WHERE r.is_system
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission LIKE 'user\_acceptance:%';
ALTER TABLE projects DROP COLUMN requirement_sequence;
DROP TABLE business_requirements;
DROP TABLE business_areas;
