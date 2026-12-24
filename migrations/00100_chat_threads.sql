-- +goose Up
CREATE TABLE chat_threads (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    -- Empty until a user names the thread or sends its first prompt.
    title text NOT NULL,
    -- What the next turn uses unless its request says otherwise.
    environment_id uuid,
    -- Refs by Tracked Repository ID. IDs of deleted repositories may remain.
    branch_overrides jsonb NOT NULL,
    -- The Claude Code session that all turns continue.
    session_id uuid NOT NULL,
    -- The artifact with the session's transcript, and the running total of its
    -- cost in that transcript. Not a foreign key: see artifacts.
    transcript_id uuid,
    session_cost_usd double precision NOT NULL DEFAULT 0,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL,
    created_by_name text NOT NULL,
    created_at timestamptz NOT NULL,
    -- The latest change of the thread or of its turns.
    updated_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, environment_id) REFERENCES target_environments (project_id, id) ON DELETE SET NULL (environment_id)
);
CREATE INDEX chat_threads_latest_idx ON chat_threads (project_id, updated_at DESC, id DESC);
CREATE INDEX chat_threads_transcript_idx ON chat_threads (transcript_id) WHERE transcript_id IS NOT NULL;

-- +goose Down
-- Leaves the transcripts in the artifact store.
DROP TABLE chat_threads;
