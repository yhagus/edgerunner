-- +goose Up
CREATE TABLE browser_auth_states (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    environment_id uuid NOT NULL,
    label text NOT NULL,
    -- The storageState of Playwright, encrypted for the row ID.
    state_ciphertext bytea NOT NULL,
    -- How many cookies, and origins with storage, are in it.
    cookies integer NOT NULL,
    origins integer NOT NULL,
    captured_by uuid REFERENCES users(id) ON DELETE SET NULL,
    captured_at timestamptz NOT NULL,
    UNIQUE (project_id, environment_id, label),
    FOREIGN KEY (project_id, environment_id) REFERENCES target_environments (project_id, id) ON DELETE CASCADE
);
CREATE INDEX browser_auth_states_captured_by_idx ON browser_auth_states (captured_by);

-- +goose Down
DROP TABLE browser_auth_states;
