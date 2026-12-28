-- +goose Up
ALTER TABLE chat_turns ADD COLUMN attachments jsonb;
-- Keep the file contents out of history pages and background scans.
CREATE TABLE chat_attachment_data (
    turn_id uuid PRIMARY KEY REFERENCES chat_turns(id) ON DELETE CASCADE,
    contents jsonb NOT NULL
);

-- +goose Down
DROP TABLE chat_attachment_data;
ALTER TABLE chat_turns DROP COLUMN attachments;
