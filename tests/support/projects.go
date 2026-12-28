package support

import (
	"testing"

	"github.com/google/uuid"
)

// Share makes accounts members of the Project, whoever owns it. It leaves out the owner and those who are members.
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

// ChangeOwner gives the Project to another account in a transaction that ends
// only once request, which runs beside it, waits for a lock or has returned.
func (s *State) ChangeOwner(t *testing.T, projectID string, to Account, request func()) {
	t.Helper()
	s.execBeside(t, request, "UPDATE projects SET owner_id = $2 WHERE id = $1", projectID, to.ID)
}

// RemoveMember ends a membership in a transaction like that of ChangeOwner.
func (s *State) RemoveMember(t *testing.T, projectID string, account Account, request func()) {
	t.Helper()
	s.execBeside(t, request, "DELETE FROM project_members WHERE project_id = $1 AND user_id = $2", projectID, account.ID)
}

// execBeside executes a statement in a transaction that ends only once request,
// which runs beside it, waits for a lock or has returned.
func (s *State) execBeside(t *testing.T, request func(), statement string, args ...any) {
	t.Helper()
	tx, err := s.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }() // After the commit it does nothing.
	if _, err := tx.ExecContext(t.Context(), statement, args...); err != nil {
		t.Fatal(err)
	}
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		request()
	}()
	Eventually(t, "the request waits or returns", func() bool {
		select {
		case <-returned:
			return true
		default:
		}
		var waiting bool
		err := s.db.QueryRowContext(t.Context(), `SELECT EXISTS (SELECT FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		return waiting
	})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	<-returned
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
