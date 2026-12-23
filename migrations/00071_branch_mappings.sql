-- +goose Up
-- Lets a mapping refer to a repository together with its Project.
ALTER TABLE tracked_repositories ADD CONSTRAINT tracked_repositories_project_id_id_key UNIQUE (project_id, id);

-- Both references include the Project, so a mapping cannot join an
-- environment of one Project with a repository of another.
CREATE TABLE branch_mappings (
    project_id uuid NOT NULL,
    environment_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    branch text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, environment_id, repository_id),
    FOREIGN KEY (project_id, environment_id) REFERENCES target_environments (project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, repository_id) REFERENCES tracked_repositories (project_id, id) ON DELETE CASCADE
);
CREATE INDEX branch_mappings_repository_idx ON branch_mappings (project_id, repository_id);

-- +goose Down
DROP TABLE branch_mappings;
ALTER TABLE tracked_repositories DROP CONSTRAINT tracked_repositories_project_id_id_key;
