-- +goose Up
-- NULL while nobody owns the Project: it dates from before ownership, or the
-- account of its owner was deleted. Only administrators can then assign one.
ALTER TABLE projects ADD COLUMN owner_id uuid REFERENCES users (id) ON DELETE SET NULL;
CREATE INDEX projects_owner_idx ON projects (owner_id) WHERE owner_id IS NOT NULL;

-- The users a Project is shared with. Its owner is in projects.owner_id only,
-- so that no change of members can remove them.
CREATE TABLE project_members (
    project_id uuid NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, user_id)
);
CREATE INDEX project_members_user_idx ON project_members (user_id);

-- +goose Down
DROP TABLE project_members;
DROP INDEX projects_owner_idx;
ALTER TABLE projects DROP COLUMN owner_id;
