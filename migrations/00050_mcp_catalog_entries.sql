-- +goose Up
-- Local MCP servers of the runner image that users may enable. command is
-- the identifier of an installed executable, never a command line.
CREATE TABLE mcp_catalog_entries (
    id uuid PRIMARY KEY,
    name text NOT NULL UNIQUE,
    description text NOT NULL,
    command text NOT NULL,
    parameters jsonb NOT NULL,
    enabled boolean NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE mcp_catalog_entries;
