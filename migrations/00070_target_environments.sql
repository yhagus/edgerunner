-- +goose Up
CREATE TABLE target_environments (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name text NOT NULL,
    web_base_url text NOT NULL,
    api_base_url text NOT NULL,
    is_default boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, name),
    -- Lets rows of an environment refer to it together with its Project.
    UNIQUE (project_id, id)
);
CREATE UNIQUE INDEX target_environments_default_idx ON target_environments (project_id) WHERE is_default;

-- +goose Down
DROP TABLE target_environments;
