-- +goose Up
-- The number of the turn that left the transcript of the thread.
ALTER TABLE chat_threads ADD COLUMN saved_turn integer NOT NULL DEFAULT 0;
UPDATE chat_threads SET saved_turn = (SELECT coalesce(max(number), 0) FROM chat_turns WHERE thread_id = chat_threads.id AND ended_at IS NOT NULL)
WHERE transcript_id IS NOT NULL;

-- +goose Down
ALTER TABLE chat_threads DROP COLUMN saved_turn;
