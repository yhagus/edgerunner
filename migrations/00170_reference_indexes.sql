-- Deleting a user, Target Environment or Auth Profile searches these columns for
-- references to it.

-- +goose Up
CREATE INDEX chat_threads_environment_idx ON chat_threads (environment_id) WHERE environment_id IS NOT NULL;
CREATE INDEX chat_threads_created_by_idx ON chat_threads (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX chat_turns_user_idx ON chat_turns (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX chat_turns_environment_idx ON chat_turns (environment_id) WHERE environment_id IS NOT NULL;
CREATE INDEX chat_turns_auth_profile_idx ON chat_turns (auth_profile_id) WHERE auth_profile_id IS NOT NULL;
CREATE INDEX git_credentials_created_by_idx ON git_credentials (created_by_id) WHERE created_by_id IS NOT NULL;
CREATE INDEX auth_profiles_owner_idx ON auth_profiles (owner_id) WHERE owner_id IS NOT NULL;

-- +goose Down
DROP INDEX auth_profiles_owner_idx;
DROP INDEX git_credentials_created_by_idx;
DROP INDEX chat_turns_auth_profile_idx;
DROP INDEX chat_turns_environment_idx;
DROP INDEX chat_turns_user_idx;
DROP INDEX chat_threads_created_by_idx;
DROP INDEX chat_threads_environment_idx;
