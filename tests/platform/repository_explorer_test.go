package platform_test

import (
	"net/url"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

type explorerRefs struct {
	Items []struct {
		Name, FullName, CommitSha string
		IsDefault                 bool
	}
	Truncated bool
}

type explorerDiff struct {
	Files []struct {
		Change, Path, OldPath, OldMode, NewMode string
		Additions, Deletions                    int
		Binary, Truncated                       bool
		Hunks                                   []struct {
			OldStart, OldLines, NewStart, NewLines int
			Lines                                  []struct {
				Kind, Text           string
				OldNumber, NewNumber int
				NoNewline            bool
			}
		}
	}
	TotalFiles int
	Truncated  bool
}

// explore reads one Repository Explorer resource, such as tree, with query
// parameters given as pairs.
func (tr tracker) explore(t *testing.T, repo, resource string, params ...string) support.Response {
	t.Helper()
	query := url.Values{}
	for i := 0; i < len(params); i += 2 {
		query.Set(params[i], params[i+1])
	}
	return tr.do(t, "GET", "/"+repo+"/"+resource+"?"+query.Encode(), nil)
}

func TestRepositoryExplorer(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	first := remote.Commit(t, "main", "src/app.txt", "one\n")
	remote.Tag(t, "v1.0")
	login := remote.Commit(t, "feature/login", "src/app.txt", "one\ntwo\n")
	second := remote.Commit(t, "main", "README.md", "# Web\n")

	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Web", remote.URL, "").ID
	tr.await(t, repo, syncedAt(second))
	tr.account = tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))

	var branches, tags explorerRefs
	tr.explore(t, repo, "branches").Want(t, 200, &branches)
	if len(branches.Items) != 2 || branches.Items[0].Name != "main" || !branches.Items[0].IsDefault || branches.Items[1].Name != "feature/login" || branches.Items[1].CommitSha != login {
		t.Errorf("branches = %+v", branches)
	}
	tr.explore(t, repo, "tags", "search", "V1").Want(t, 200, &tags)
	if len(tags.Items) != 1 || tags.Items[0].FullName != "refs/tags/v1.0" || tags.Items[0].CommitSha != first {
		t.Errorf("tags = %+v", tags)
	}

	type page struct {
		CommitSha, NextPageToken string
		Items                    []struct {
			Sha, Message string
			ParentShas   []string
			Author       struct{ Name, Email, Time string }
		}
	}
	var newest, oldest page
	tr.explore(t, repo, "commits", "limit", "1").Want(t, 200, &newest)
	tr.explore(t, repo, "commits", "limit", "1", "pageToken", newest.NextPageToken).Want(t, 200, &oldest)
	if newest.CommitSha != second || len(newest.Items) != 1 || newest.Items[0].Message != "Change README.md" || newest.Items[0].Author.Name != "Dev" || newest.Items[0].Author.Time == "" ||
		oldest.CommitSha != second || len(oldest.Items) != 1 || oldest.Items[0].Sha != first || len(oldest.Items[0].ParentShas) != 0 || oldest.NextPageToken != "" {
		t.Errorf("pages = %+v and %+v", newest, oldest)
	}
	var readme page
	tr.explore(t, repo, "commits", "path", "README.md").Want(t, 200, &readme)
	if len(readme.Items) != 1 || readme.Items[0].Sha != second {
		t.Errorf("history of README.md = %+v", readme)
	}

	var tree struct {
		CommitSha, Path string
		Entries         []struct {
			Name, Path, Kind, Sha string
			Size                  float64
		}
		TotalEntries int
	}
	tr.explore(t, repo, "tree", "ref", "main", "path", "src").Want(t, 200, &tree)
	if tree.CommitSha != second || tree.Path != "src" || tree.TotalEntries != 1 || tree.Entries[0].Path != "src/app.txt" || tree.Entries[0].Kind != "file" || tree.Entries[0].Size != 4 {
		t.Errorf("tree = %+v", tree)
	}

	var commit struct {
		Commit  struct{ Sha string }
		BaseSha string
		Diff    explorerDiff
	}
	tr.explore(t, repo, "commit-diff", "ref", login).Want(t, 200, &commit)
	if commit.Commit.Sha != login || commit.BaseSha != first || commit.Diff.TotalFiles != 1 {
		t.Fatalf("commit diff = %+v", commit)
	}
	var compared struct {
		BaseSha, HeadSha, MergeBaseSha string
		Diff                           explorerDiff
	}
	tr.explore(t, repo, "compare", "base", "main", "head", "feature/login").Want(t, 200, &compared)
	if compared.BaseSha != second || compared.HeadSha != login || compared.MergeBaseSha != first || len(compared.Diff.Files) != 1 {
		t.Fatalf("comparison = %+v", compared)
	}
	for name, d := range map[string]explorerDiff{"commit": commit.Diff, "comparison": compared.Diff} {
		file := d.Files[0]
		if file.Change != "modified" || file.Path != "src/app.txt" || file.Additions != 1 || file.Deletions != 0 || file.NewMode != "100644" || len(file.Hunks) != 1 {
			t.Errorf("%s changes %+v", name, file)
			continue
		}
		hunk := file.Hunks[0]
		if hunk.OldLines != 1 || hunk.NewLines != 2 || len(hunk.Lines) != 2 || hunk.Lines[1].Kind != "added" || hunk.Lines[1].Text != "two" || hunk.Lines[1].NewNumber != 2 {
			t.Errorf("%s hunk = %+v", name, hunk)
		}
	}

	wantField := func(field string, res support.Response) {
		t.Helper()
		var problem struct{ Details []struct{ Field string } }
		res.WantError(t, 400, "VALIDATION_FAILED")
		res.Want(t, 400, &problem)
		if len(problem.Details) != 1 || problem.Details[0].Field != field {
			t.Errorf("details = %+v, want %s", problem.Details, field)
		}
	}
	for _, path := range []string{"../../etc/passwd", "src/../../x", "/etc/passwd", `..\x`, "src//app.txt"} {
		wantField("path", tr.explore(t, repo, "file", "path", path))
		wantField("path", tr.explore(t, repo, "tree", "path", path))
	}
	wantField("ref", tr.explore(t, repo, "file", "ref", "../../HEAD", "path", "README.md"))
	wantField("head", tr.explore(t, repo, "compare", "head", "main~1"))
	wantField("pageToken", tr.explore(t, repo, "commits", "pageToken", "x"))
	wantField("limit", tr.explore(t, repo, "commits", "limit", "101"))
	tr.explore(t, repo, "commits", "ref", "nope").WantError(t, 404, "GIT_REF_NOT_FOUND")
	tr.explore(t, repo, "file", "path", "nope").WantError(t, 404, "GIT_PATH_NOT_FOUND")
	tr.explore(t, repo, "file", "path", "src").WantError(t, 400, "GIT_PATH_NOT_FILE")
	tr.explore(t, repo, "tree", "path", "README.md").WantError(t, 400, "GIT_PATH_NOT_DIRECTORY")
}

// TestRepositoryExplorerScope keeps a repository inside its Project and to
// its present remote.
func TestRepositoryExplorerScope(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Web", remote.URL, "").ID
	tr.await(t, repo, syncedAt(commit))

	other := tr
	other.path = "/api/v1/projects/01930000-0000-7000-8000-000000000009/tracked-repositories"
	var project project
	tr.srv.Do(t, "POST", "/api/v1/projects", tr.account.AccessToken, map[string]string{"slug": "other", "name": "Other"}).Want(t, 201, &project)
	for _, path := range []string{other.path, "/api/v1/projects/" + project.ID + "/tracked-repositories"} {
		other.path = path
		for _, resource := range []string{"branches", "tags", "commits", "commit-diff", "compare", "tree", "file"} {
			other.explore(t, repo, resource).WantError(t, 404, "NOT_FOUND")
		}
	}

	// The mirror still holds the former remote, which is no longer registered.
	tr.do(t, "PATCH", "/"+repo, map[string]string{"remoteUrl": remote.URL + ".missing"}).Want(t, 200, nil)
	tr.explore(t, repo, "branches").WantError(t, 409, "TRACKED_REPOSITORY_NOT_SYNCED")
	broken := tr.register(t, "Broken", remote.URL+".missing", "").ID
	tr.explore(t, broken, "tree").WantError(t, 409, "TRACKED_REPOSITORY_NOT_SYNCED")
}

// TestRepositoryExplorerConcurrency has several users read different branches
// at the same time while the repository syncs.
func TestRepositoryExplorerConcurrency(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	head := remote.Commit(t, "main", "a.txt", "main")
	branches := []string{"dev", "stg", "feature/a", "feature/b"}
	tips := map[string]string{}
	for _, branch := range branches {
		tips[branch] = remote.Commit(t, branch, "a.txt", "content of "+branch)
	}
	// Hold the second fetch until a reader has actually read the mirror.
	hold, fetching, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var arrived, start, finish sync.Once
	remote.BeforeFetch = func() {
		select {
		case <-hold:
			arrived.Do(func() { close(fetching) })
			<-release
		default:
		}
	}
	const token = "glpat-explorer"
	remoteURL, caFile := remote.ServeHTTPS(t, "git", token)
	defer finish.Do(func() { close(release) })
	stack := support.NewStack(t, with(localRemotes, map[string]string{"GIT_CA_FILE": caFile}))
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Web", remoteURL, tr.token(t, remoteURL, token)).ID
	before := tr.await(t, repo, syncedAt(head))
	refs := support.Git(t, mirror(stack, repo), "for-each-ref")

	t.Run("users", func(t *testing.T) {
		for _, branch := range branches {
			for _, role := range []string{biz.RoleViewer, biz.RoleQAEngineer} {
				user := tr
				user.account = tr.member(t, tr.srv.SignIn(t, role))
				t.Run(role+" on "+branch, func(t *testing.T) {
					t.Parallel()
					// Parallel children can be queued longer than the fetch timeout.
					start.Do(func() {
						close(hold)
						tr.sync(t, repo)
						select {
						case <-fetching:
						case <-time.After(syncTimeout):
							t.Fatal("sync did not reach the remote")
						}
					})
					for range 5 {
						var file struct{ CommitSha, Content string }
						user.explore(t, repo, "file", "ref", branch, "path", "a.txt").Want(t, 200, &file)
						if file.CommitSha != tips[branch] || file.Content != "content of "+branch {
							t.Errorf("a.txt on %s = %+v", branch, file)
						}
						finish.Do(func() {
							defer close(release)
							var active trackedRepository
							tr.do(t, "GET", "/"+repo, nil).Want(t, 200, &active)
							if active.SyncStatus != "syncing" {
								t.Errorf("sync ended before the read: %s", active.SyncStatus)
							}
						})
					}
				})
			}
		}
	})
	tr.await(t, repo, func(r trackedRepository) bool {
		return syncedAt(head)(r) && r.LastSyncedAt != nil && r.LastSyncedAt.After(*before.LastSyncedAt)
	})
	if after := support.Git(t, mirror(stack, repo), "for-each-ref"); after != refs {
		t.Errorf("refs after reading:\n%s\nwant\n%s", after, refs)
	}
}
