package support

import (
	"testing"

	"github.com/google/uuid"
)

// Share makes accounts members of the Project, which its owner cannot do
// through the API yet. It leaves out the owner and those who are members.
func (s *Server) Share(t *testing.T, projectID string, accounts ...Account) {
	t.Helper()
	for _, account := range accounts {
		s.stack.State.exec(t, `INSERT INTO project_members(project_id, user_id)
			SELECT id, $2 FROM projects WHERE id = $1 AND owner_id IS DISTINCT FROM $2 ON CONFLICT DO NOTHING`, projectID, account.ID)
	}
}

// Unshare ends the memberships that Share made.
func (s *Server) Unshare(t *testing.T, projectID string, accounts ...Account) {
	t.Helper()
	for _, account := range accounts {
		s.stack.State.exec(t, "DELETE FROM project_members WHERE project_id = $1 AND user_id = $2", projectID, account.ID)
	}
}

// InsertProject stores a Project without an owner that every account so far is a
// member of, for tests of what is not about access to it.
func (s *State) InsertProject(t *testing.T, id string) {
	t.Helper()
	s.exec(t, "INSERT INTO projects(id, slug, name) VALUES ($1, 'shared-by-all', 'Shared by all')", id)
	s.exec(t, "INSERT INTO project_members(project_id, user_id) SELECT $1, id FROM users", id)
}

// InsertTestRun stores a Test Run of the Project that is over, without anything
// in it, and returns its ID.
func (s *State) InsertTestRun(t *testing.T, projectID string) string {
	t.Helper()
	id := uuid.NewString()
	s.exec(t, `INSERT INTO test_runs(id, project_id, environment_name, web_base_url, api_base_url, mode, files, tags, retries, refs, status, created_at, finished_at)
		VALUES ($1, $2, 'dev', '', '', 'api_only', '[]', '[]', 0, '[]', 'passed', now(), now())`, id, projectID)
	return id
}
