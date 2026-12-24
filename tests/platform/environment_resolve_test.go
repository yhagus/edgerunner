package platform_test

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/gitstore"
	"edgerunner/tests/support"
)

// newBranchResolver returns the use case that later pins the code of a run,
// on the stack's database and mirrors. NewMirrors configures the whole
// process, so callers cannot be parallel.
func newBranchResolver(t *testing.T, stack *support.Stack) biz.BranchMappingUsecase {
	t.Helper()
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	mirrors, err := gitstore.NewMirrors(stack.Env["GIT_MIRROR_ROOT"], gitstore.Options{AllowLocalRemotes: true})
	if err != nil {
		t.Fatal(err)
	}
	return biz.BranchMappingUsecase{Repo: store, Commits: mirrors}
}

func TestResolveTargetEnvironment(t *testing.T) {
	frontend, backend := support.NewRemote(t), support.NewRemote(t)
	tagged := frontend.Commit(t, "main", "index.html", "v1")
	frontend.Tag(t, "v1.0")
	main := frontend.Commit(t, "main", "index.html", "v2")
	develop := frontend.Commit(t, "develop", "index.html", "v3")
	// A tag named like a branch loses to it.
	support.Git(t, frontend.Dir, "tag", "develop", tagged)
	api := backend.Commit(t, "main", "main.go", "package main")
	// Larger than what is read to find a commit.
	message := filepath.Join(t.TempDir(), "message")
	if err := os.WriteFile(message, bytes.Repeat([]byte("large\n"), 3<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	huge := support.Git(t, frontend.Dir, "commit-tree", "-F", message, tagged+"^{tree}")
	support.Git(t, frontend.Dir, "update-ref", "refs/heads/huge", huge)
	blob := support.Git(t, frontend.Dir, "rev-parse", "main:index.html")

	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	dev := tr.environment(t, "dev")
	webRepo, apiRepo := tr.register(t, "Frontend", frontend.URL, ""), tr.register(t, "API", backend.URL, "")
	tr.await(t, webRepo.ID, syncedAt(main))
	tr.await(t, apiRepo.ID, syncedAt(api))
	dev.mapBranch(t, webRepo.ID, "develop")
	resolver := newBranchResolver(t, stack)
	resolve := func(overrides map[string]string) (biz.ResolvedEnvironment, error) {
		return resolver.Resolve(t.Context(), tr.project.ID, dev.id, overrides)
	}
	commits := func(overrides map[string]string) map[string]string {
		t.Helper()
		resolved, err := resolve(overrides)
		if err != nil {
			t.Fatalf("Resolve(%v): %v", overrides, err)
		}
		if resolved.Environment.ID != dev.id || resolved.Environment.WebBaseURL != "https://dev.acme.test" {
			t.Errorf("environment = %+v, want dev", resolved.Environment)
		}
		got := map[string]string{}
		for _, ref := range resolved.Repositories {
			got[ref.RepositoryName+" "+string(ref.Source)+" "+ref.Ref] = ref.Commit
		}
		return got
	}

	if got, want := commits(nil), map[string]string{"API default_branch main": api, "Frontend mapping develop": develop}; !maps.Equal(got, want) {
		t.Errorf("without overrides = %v, want %v", got, want)
	}
	for ref, commit := range map[string]string{
		"main": main, "v1.0": tagged, tagged: tagged, tagged[:10]: tagged, "develop": develop, "refs/tags/develop": tagged, "refs/heads/main": main,
	} {
		want := map[string]string{"API default_branch main": api, "Frontend override " + ref: commit}
		if got := commits(map[string]string{webRepo.ID: ref}); !maps.Equal(got, want) {
			t.Errorf("override %s = %v, want %v", ref, got, want)
		}
	}

	// Nothing falls back to other code than was asked for.
	for _, ref := range []string{"", "gone", "HEAD", "../../HEAD", "main~1", tagged[:6], api, blob, "huge", huge} {
		_, err := resolve(map[string]string{webRepo.ID: ref})
		unresolved, ok := errors.AsType[*biz.UnresolvedRefsError](err)
		if !ok || !errors.Is(err, biz.RefsUnresolved) {
			t.Errorf("override %q = %v, want RefsUnresolved", ref, err)
			continue
		}
		want := biz.RepositoryRef{RepositoryID: webRepo.ID, RepositoryName: "Frontend", Ref: ref, Source: biz.RefFromOverride, Status: biz.RefMissing}
		if len(unresolved.Refs) != 1 || unresolved.Refs[0] != want {
			t.Errorf("override %q leaves %+v unresolved, want %+v", ref, unresolved.Refs, want)
		}
	}
	never := tr.register(t, "Never synced", support.NewRemote(t).URL, "")
	if _, err := resolve(nil); !errors.Is(err, biz.RefsUnresolved) {
		t.Errorf("with a repository that was never synced = %v, want RefsUnresolved", err)
	}
	tr.do(t, "DELETE", "/"+never.ID, nil).Want(t, 204, nil)

	other := createProject(t, tr.srv, tr.account, "billing")
	if _, err := resolver.Resolve(t.Context(), other.ID, dev.id, nil); !errors.Is(err, biz.NotFound) {
		t.Errorf("through another Project = %v, want NotFound", err)
	}
	if _, err := resolve(map[string]string{unknownID: "main"}); !errors.Is(err, biz.NotFound) {
		t.Errorf("override of a repository outside the Project = %v, want NotFound", err)
	}
	if _, err := resolver.Resolve(t.Context(), tr.project.ID, "dev", nil); !errors.Is(err, biz.NotFound) {
		t.Errorf("malformed environment ID = %v, want NotFound", err)
	}
}
