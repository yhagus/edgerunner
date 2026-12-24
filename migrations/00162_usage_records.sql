-- +goose Up
-- What each Chat Thread turn that a worker started consumed. The records
-- outlive the turn, its thread, Project and user, so there are no foreign keys,
-- and nothing here names or quotes them: names come from the other tables as
-- long as they exist.
CREATE TABLE usage_records (
    turn_id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    chat_thread_id uuid NOT NULL,
    -- NULL when the account was deleted before the turn started.
    user_id uuid,
    auth_profile_id uuid,
    model text NOT NULL,
    status text NOT NULL,
    -- False when the turn ended without a report by Claude Code: then the
    -- tokens are 0 because they are unknown.
    reported boolean NOT NULL,
    input_tokens bigint NOT NULL,
    output_tokens bigint NOT NULL,
    cache_creation_tokens bigint NOT NULL,
    cache_read_tokens bigint NOT NULL,
    model_calls bigint NOT NULL,
    -- An estimate. NULL when it is unknown.
    cost_usd double precision,
    duration_ms bigint NOT NULL,
    model_duration_ms bigint NOT NULL,
    ended_at timestamptz NOT NULL
);
CREATE INDEX usage_records_ended_idx ON usage_records (ended_at);
CREATE INDEX usage_records_project_idx ON usage_records (project_id, ended_at);
CREATE INDEX usage_records_user_idx ON usage_records (user_id, ended_at);
CREATE INDEX usage_records_thread_idx ON usage_records (chat_thread_id, ended_at);

INSERT INTO usage_records
SELECT t.id, c.project_id, t.thread_id, t.user_id, t.auth_profile_id, t.model, t.status,
    t.cost_known OR t.model_calls > 0 OR t.input_tokens > 0 OR t.output_tokens > 0,
    t.input_tokens, t.output_tokens, t.cache_creation_tokens, t.cache_read_tokens, t.model_calls,
    CASE WHEN t.cost_known THEN t.cost_usd END, t.duration_ms, t.model_duration_ms, t.ended_at
FROM chat_turns t JOIN chat_threads c ON c.id = t.thread_id
WHERE t.ended_at IS NOT NULL AND t.started_at IS NOT NULL;

-- Roles that exist already get the new permission. Installations without
-- roles get it from the seed.
INSERT INTO role_permissions (role_id, permission)
SELECT id, 'usage:read' FROM roles WHERE name IN ('admin', 'qa_engineer') AND is_system
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions WHERE permission = 'usage:read';
DROP TABLE usage_records;
