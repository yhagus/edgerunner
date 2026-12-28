package support

import "testing"

// SetChatThreadCreator makes the user with userID the creator of a Chat Thread,
// or nobody when that is empty. The API never does this. It sets up threads from
// before they were private, in which several users sent turns, and those whose
// creator is gone.
func (s *State) SetChatThreadCreator(t *testing.T, threadID, userID string) {
	t.Helper()
	s.exec(t, "UPDATE chat_threads SET created_by = NULLIF($2, '')::uuid WHERE id = $1", threadID, userID)
}
