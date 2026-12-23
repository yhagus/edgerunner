package runner

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
	"edgerunner/internal/gitstore"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

// project is a Project with one Tracked Repository.
type project struct{ id, repositoryID string }

func (p project) TrackedRepositories(_ context.Context, projectID, id string) ([]biz.TrackedRepository, error) {
	if projectID != p.id || id != p.repositoryID {
		return nil, biz.NotFound
	}
	return []biz.TrackedRepository{{ID: id, LastSyncedAt: new(time.Now())}}, nil
}

func (p project) Names(_ context.Context, projectID, environmentID string) ([]string, error) {
	if projectID != p.id || environmentID != "dev" {
		return nil, biz.NotFound
	}
	return []string{"QA_PASSWORD", "QA_USER"}, nil
}

// TestPlatformTools has the agent call each tool on a real mirror.
func TestPlatformTools(t *testing.T) {
	mirrors, err := gitstore.NewMirrors(t.TempDir(), gitstore.Options{AllowLocalRemotes: true})
	if err != nil {
		t.Fatal(err)
	}
	remote := support.NewRemote(t)
	first := remote.Commit(t, "main", "src/app.go", "package app\n")
	second := remote.Commit(t, "main", "src/app.go", "package app\n\nvar Version = 2\n")
	feature := remote.Commit(t, "feature/login", "src/login.go", "package login\n")
	shop := project{id: uuid.NewString(), repositoryID: uuid.NewString()}
	if _, err := mirrors.Sync(t.Context(), biz.MirrorSource{RepositoryID: shop.repositoryID, RemoteURL: remote.URL}); err != nil {
		t.Fatal(err)
	}
	platform := biz.PlatformTools{Repositories: biz.RepositoryExplorerUsecase{Repositories: shop, Mirrors: mirrors}, Secrets: shop}
	inTurn := []biz.WorkspaceRepository{{Name: "shop", RepositoryRef: biz.RepositoryRef{RepositoryID: shop.repositoryID, Ref: "main", Commit: second}}}

	for name, tc := range map[string]struct {
		call   fake.Tool
		want   []string
		not    []string
		failed bool
	}{
		"branches": {fake.Tool{Name: "git_list_branches", Input: map[string]any{"repository": "shop"}},
			[]string{"main " + second + " (default)", "feature/login " + feature}, nil, false},
		"branch search": {fake.Tool{Name: "git_list_branches", Input: map[string]any{"repository": "shop", "search": "LOG"}},
			[]string{"feature/login"}, []string{"main"}, false},
		"log starts at the commit of the turn": {fake.Tool{Name: "git_log", Input: map[string]any{"repository": "shop"}},
			[]string{"commit " + second, "commit " + first, "Author: Dev", "    Change src/app.go"}, []string{feature, "dev@acme.internal"}, false},
		"log page": {fake.Tool{Name: "git_log", Input: map[string]any{"repository": "shop", "limit": 1}},
			[]string{second, `cursor "`}, []string{first}, false},
		"diff of a commit": {fake.Tool{Name: "git_diff", Input: map[string]any{"repository": "shop", "commit": second}},
			[]string{"modified src/app.go +2 -0", "--- a/src/app.go\n+++ b/src/app.go\n@@ -1,1 +1,3 @@\n package app\n+\n+var Version = 2\n"}, nil, false},
		"diff of a branch": {fake.Tool{Name: "git_diff", Input: map[string]any{"repository": "shop", "base": "main", "head": "feature/login"}},
			[]string{"added src/login.go +1 -0", "--- /dev/null\n+++ b/src/login.go\n"}, nil, false},
		"secret names": {fake.Tool{Name: "list_env_secret_names"}, []string{"QA_PASSWORD\nQA_USER"}, nil, false},

		"unknown repository": {fake.Tool{Name: "git_log", Input: map[string]any{"repository": "other"}},
			[]string{`Unknown repository "other". Use one of: shop.`}, nil, true},
		"unknown ref": {fake.Tool{Name: "git_log", Input: map[string]any{"repository": "shop", "ref": "nope"}},
			[]string{"no such branch, tag or commit"}, nil, true},
		"option as ref": {fake.Tool{Name: "git_diff", Input: map[string]any{"repository": "shop", "commit": "--output=/qa/x"}}, []string{""}, nil, true},
		"wrong input": {fake.Tool{Name: "git_log", Input: map[string]any{"repo": "shop"}},
			[]string{`unknown field "repo"`}, nil, true},
		"two kinds of diff": {fake.Tool{Name: "git_diff", Input: map[string]any{"repository": "shop", "commit": "main", "base": "main"}},
			[]string{"either commit, or base and head"}, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			got := callPlatform(t, platform.ForTurn(shop.id, "dev", inTurn), tc.call)
			if got.Failed != tc.failed {
				t.Errorf("failed = %v, want %v", got.Failed, tc.failed)
			}
			for _, want := range tc.want {
				if !strings.Contains(got.Output, want) {
					t.Errorf("the agent read %q, want %q in it", got.Output, want)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(got.Output, not) {
					t.Errorf("the agent read %q, want no %q in it", got.Output, not)
				}
			}
		})
	}

	// Binding a turn to another Project must not open this one's data.
	for _, call := range []fake.Tool{{Name: "git_log", Input: map[string]any{"repository": "shop"}}, {Name: "list_env_secret_names"}} {
		if got := callPlatform(t, platform.ForTurn(uuid.NewString(), "dev", inTurn), call); !got.Failed {
			t.Errorf("%s in another Project answered %q", call.Name, got.Output)
		}
	}
}

// callPlatform runs a turn with tools that makes one call.
func callPlatform(t *testing.T, tools []biz.AgentTool, call fake.Tool) biz.ToolResult {
	t.Helper()
	l := newLab(t)
	l.script(t, fake.Script{Turn: []fake.Step{{Tool: &call}}})
	turn := newTurn("use the tool")
	turn.Tools = tools
	var result biz.ToolResult
	_, err := l.create(t, newWorkspace(t)).Turn(t.Context(), turn, func(event biz.TurnEvent) {
		if r, ok := event.(biz.ToolResult); ok {
			result = r
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}
