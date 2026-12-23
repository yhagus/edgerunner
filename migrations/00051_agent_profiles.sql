-- +goose Up
-- What a user adds to every agent turn they start. The row exists once they
-- saved something, and is locked by every change to the tables below.
CREATE TABLE agent_profiles (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    instructions text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE skills (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES agent_profiles(user_id) ON DELETE CASCADE,
    name text NOT NULL,
    content text NOT NULL,
    enabled boolean NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (user_id, name)
);

-- headers holds the names and values encrypted and bound to the row ID.
CREATE TABLE remote_mcp_servers (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES agent_profiles(user_id) ON DELETE CASCADE,
    name text NOT NULL,
    transport text NOT NULL CHECK (transport IN ('http', 'sse')),
    url text NOT NULL,
    header_names jsonb NOT NULL,
    headers bytea NOT NULL,
    enabled boolean NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (user_id, name)
);

-- parameters is an encrypted JSON object bound to the row ID.
CREATE TABLE catalog_mcp_selections (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES agent_profiles(user_id) ON DELETE CASCADE,
    entry_id uuid NOT NULL REFERENCES mcp_catalog_entries(id) ON DELETE CASCADE,
    parameters bytea NOT NULL,
    enabled boolean NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (user_id, entry_id)
);
CREATE INDEX catalog_mcp_selections_entry_idx ON catalog_mcp_selections (entry_id);

-- +goose Down
DROP TABLE catalog_mcp_selections;
DROP TABLE remote_mcp_servers;
DROP TABLE skills;
DROP TABLE agent_profiles;
