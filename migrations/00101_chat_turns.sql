-- +goose Up
CREATE TABLE chat_turns (
    id uuid PRIMARY KEY,
    thread_id uuid NOT NULL REFERENCES chat_threads(id) ON DELETE CASCADE,
    -- Counts the turns of the thread from 1.
    number integer NOT NULL,
    status text NOT NULL CHECK (status IN ('queued', 'running', 'completed', 'failed', 'cancelled', 'timed_out')),
    -- Why the turn failed or timed out, and what to tell the user.
    failure_code text NOT NULL DEFAULT '',
    failure_message text NOT NULL DEFAULT '',
    -- Who sent the prompt, with the name at that time.
    user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    user_name text NOT NULL,
    prompt text NOT NULL,
    environment_id uuid REFERENCES target_environments(id) ON DELETE SET NULL,
    environment_name text NOT NULL,
    -- The commit of each Tracked Repository, pinned when the turn was sent.
    repositories jsonb NOT NULL,
    auth_profile_id uuid REFERENCES auth_profiles(id) ON DELETE SET NULL,
    model text NOT NULL,
    -- What the turn showed: a bounded list of texts, tool calls and notices.
    activity jsonb NOT NULL DEFAULT '[]',
    -- The number of the last live event that activity includes.
    activity_seq integer NOT NULL DEFAULT 0,
    activity_bytes integer NOT NULL DEFAULT 0,
    activity_truncated boolean NOT NULL DEFAULT false,
    input_tokens bigint NOT NULL DEFAULT 0,
    output_tokens bigint NOT NULL DEFAULT 0,
    cache_creation_tokens bigint NOT NULL DEFAULT 0,
    cache_read_tokens bigint NOT NULL DEFAULT 0,
    model_calls bigint NOT NULL DEFAULT 0,
    -- The estimated cost of this turn alone.
    cost_usd double precision NOT NULL DEFAULT 0,
    cost_known boolean NOT NULL DEFAULT false,
    duration_ms bigint NOT NULL DEFAULT 0,
    model_duration_ms bigint NOT NULL DEFAULT 0,
    -- What became of the QA Asset files that the agent changed.
    assets jsonb NOT NULL DEFAULT '{}',
    -- Where the turn works and the QA Asset commit it started from, for
    -- another process to finish the turn when its worker died.
    workspace_id uuid,
    workspace_assets_commit text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    started_at timestamptz,
    ended_at timestamptz,
    UNIQUE (thread_id, number),
    CHECK ((ended_at IS NULL) = (status IN ('queued', 'running')))
);
-- One active turn per thread.
CREATE UNIQUE INDEX chat_turns_active_idx ON chat_turns (thread_id) WHERE ended_at IS NULL;
CREATE INDEX chat_turns_unfinished_idx ON chat_turns (created_at) WHERE ended_at IS NULL;

-- +goose Down
DROP TABLE chat_turns;
