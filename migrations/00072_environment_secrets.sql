-- +goose Up
CREATE TABLE environment_secrets (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    environment_id uuid NOT NULL,
    -- The environment variable that tests read.
    key text NOT NULL,
    -- Sealed with SECRETS_ENCRYPTION_KEY and bound to the row ID.
    value_ciphertext bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (environment_id, key),
    FOREIGN KEY (project_id, environment_id) REFERENCES target_environments (project_id, id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE environment_secrets;
