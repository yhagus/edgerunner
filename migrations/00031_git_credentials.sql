-- +goose Up
CREATE TABLE git_credentials (
    id uuid PRIMARY KEY,
    name text NOT NULL UNIQUE,
    kind text NOT NULL CHECK (kind IN ('https_token', 'ssh_key')),
    -- Only host[:port] an https token is sent to; empty for an SSH key.
    host text NOT NULL DEFAULT '',
    username text NOT NULL DEFAULT '',
    -- Sealed with SECRETS_ENCRYPTION_KEY and bound to the row ID.
    secret_ciphertext bytea NOT NULL,
    created_by_id uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE git_credentials;
