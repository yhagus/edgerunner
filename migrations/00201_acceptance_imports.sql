-- +goose Up
-- The requirements and exclusions that the agent proposed in one chat turn,
-- with what a user decided about each.
CREATE TABLE acceptance_imports (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    -- The only user who can reach the import.
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    chat_thread_id uuid REFERENCES chat_threads(id) ON DELETE SET NULL,
    -- No foreign key: the import outlives its turn.
    chat_turn_id uuid NOT NULL UNIQUE,
    suggestions jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    -- Counts the changes, so that simultaneous ones don't mix.
    version integer NOT NULL
);
CREATE INDEX acceptance_imports_owner_idx ON acceptance_imports (project_id, created_by, created_at);
CREATE INDEX acceptance_imports_created_by_idx ON acceptance_imports (created_by);
CREATE INDEX acceptance_imports_chat_thread_idx ON acceptance_imports (chat_thread_id);

-- +goose Down
DROP TABLE acceptance_imports;
