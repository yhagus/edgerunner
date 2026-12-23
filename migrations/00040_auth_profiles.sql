-- +goose Up
-- LLM gateway presets of the whole team (shared) or of one user (personal).
-- auth_token is encrypted and bound to the row ID.
CREATE TABLE auth_profiles (
    id uuid PRIMARY KEY,
    scope text NOT NULL CHECK (scope IN ('shared', 'personal')),
    owner_id uuid REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    base_url text NOT NULL,
    auth_token bytea NOT NULL,
    allowed_models jsonb NOT NULL,
    default_model text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CHECK ((scope = 'personal') = (owner_id IS NOT NULL))
);
CREATE UNIQUE INDEX auth_profiles_shared_name_idx ON auth_profiles (name) WHERE scope = 'shared';
CREATE UNIQUE INDEX auth_profiles_personal_name_idx ON auth_profiles (owner_id, name) WHERE scope = 'personal';

-- +goose Down
DROP TABLE auth_profiles;
