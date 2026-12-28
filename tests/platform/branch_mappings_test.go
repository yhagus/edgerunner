package platform_test

import (
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// branchMapping is what a Target Environment scans in one Tracked Repository,
// as the API returns it.
type branchMapping struct {
	RepositoryID, RepositoryName, Branch, Source, Status, Commit string
}

// environment addresses one Target Environment of a tracker's Project.
type environment struct {
	tracker
	id string
}

func (tr tracker) environment(t *testing.T, name string) environment {
	t.Helper()
	return environment{tracker: tr, id: createEnvironment(t, tr.srv, tr.account, tr.project, environmentInput(name)).ID}
}

func (e environment) mappingPath(repositoryID string) string {
	path := environmentsPath(e.project) + "/" + e.id + "/branch-mappings"
	if repositoryID != "" {
		path += "/" + repositoryID
	}
	return path
}

func (e environment) mapBranch(t *testing.T, repositoryID, branch string) branchMapping {
	t.Helper()
	var m branchMapping
	e.srv.Do(t, "PUT", e.mappingPath(repositoryID), e.account.AccessToken, map[string]string{"branch": branch}).Want(t, 200, &m)
	return m
}

func (e environment) mappings(t *testing.T, account support.Account) []branchMapping {
	t.Helper()
	var list []branchMapping
	e.srv.Do(t, "GET", e.mappingPath(""), account.AccessToken, nil).Want(t, 200, &list)
	return list
}

func wantMappings(t *testing.T, when string, got []branchMapping, want ...branchMapping) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: mappings = %+v, want %+v", when, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s: mapping = %+v, want %+v", when, got[i], want[i])
		}
	}
}

func TestBranchMappings(t *testing.T) {
	t.Parallel()
	web, api := support.NewRemote(t), support.NewRemote(t)
	main := web.Commit(t, "main", "index.html", "v1")
	web.Tag(t, "v1.0")
	develop := web.Commit(t, "develop", "index.html", "v2")
	backend := api.Commit(t, "main", "main.go", "package main")
	tr := newTracker(t, support.NewStack(t, localRemotes).Start(t))
	viewer := tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))
	dev, stg := tr.environment(t, "dev"), tr.environment(t, "stg")
	if got := dev.mappings(t, viewer); len(got) != 0 {
		t.Errorf("mappings without repositories = %+v, want none", got)
	}

	webRepo, apiRepo := tr.register(t, "Web", web.URL, ""), tr.register(t, "API", api.URL, "")
	tr.await(t, webRepo.ID, syncedAt(main))
	tr.await(t, apiRepo.ID, syncedAt(backend))
	apiDefault := branchMapping{apiRepo.ID, "API", "main", "default_branch", "resolved", backend}
	webDefault := branchMapping{webRepo.ID, "Web", "main", "default_branch", "resolved", main}
	wantMappings(t, "without a mapping", dev.mappings(t, viewer), apiDefault, webDefault)

	onDevelop := branchMapping{webRepo.ID, "Web", "develop", "mapping", "resolved", develop}
	wantMappings(t, "saved", []branchMapping{dev.mapBranch(t, webRepo.ID, "main"), dev.mapBranch(t, webRepo.ID, "develop")},
		branchMapping{webRepo.ID, "Web", "main", "mapping", "resolved", main}, onDevelop)
	wantMappings(t, "mapped", dev.mappings(t, viewer), apiDefault, onDevelop)
	wantMappings(t, "other environment", stg.mappings(t, viewer), apiDefault, webDefault)
	tr.srv.Do(t, "PUT", dev.mappingPath(webRepo.ID), viewer.AccessToken, map[string]string{"branch": "main"}).WantError(t, 403, "AUTH_FORBIDDEN")

	// A tag is no branch, and an unknown branch may still be pushed.
	wantMappings(t, "unknown branch", []branchMapping{stg.mapBranch(t, webRepo.ID, "v1.0"), stg.mapBranch(t, webRepo.ID, "release/2")},
		branchMapping{webRepo.ID, "Web", "v1.0", "mapping", "missing", ""}, branchMapping{webRepo.ID, "Web", "release/2", "mapping", "missing", ""})
	release := web.Commit(t, "release/2", "index.html", "v3")
	support.Git(t, web.Dir, "branch", "--delete", "--force", "develop")
	main = web.Commit(t, "main", "index.html", "v4")
	tr.sync(t, webRepo.ID)
	tr.await(t, webRepo.ID, syncedAt(main))
	wantMappings(t, "pushed later", stg.mappings(t, viewer), apiDefault, branchMapping{webRepo.ID, "Web", "release/2", "mapping", "resolved", release})
	wantMappings(t, "deleted later", dev.mappings(t, viewer), apiDefault, branchMapping{webRepo.ID, "Web", "develop", "mapping", "missing", ""})

	// Another remote says nothing about the branch until its first sync.
	tr.do(t, "PATCH", "/"+webRepo.ID, map[string]string{"remoteUrl": web.URL + ".missing"}).Want(t, 200, nil)
	tr.await(t, webRepo.ID, failedWith("REPOSITORY_NOT_FOUND"))
	wantMappings(t, "never synced", stg.mappings(t, viewer), apiDefault, branchMapping{webRepo.ID, "Web", "release/2", "mapping", "not_synced", ""})

	mapping := stg.mappingPath(webRepo.ID)
	tr.srv.Do(t, "DELETE", mapping, tr.account.AccessToken, nil).Want(t, 204, nil)
	tr.srv.Do(t, "DELETE", mapping, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	wantMappings(t, "mapping removed", stg.mappings(t, viewer), apiDefault, branchMapping{webRepo.ID, "Web", "", "default_branch", "not_synced", ""})

	tr.do(t, "DELETE", "/"+webRepo.ID, nil).Want(t, 204, nil)
	wantMappings(t, "repository deleted", dev.mappings(t, viewer), apiDefault)
}

func TestBranchMappingBoundaries(t *testing.T) {
	t.Parallel()
	tr := newTracker(t, support.NewStack(t, localRemotes).Start(t))
	dev := tr.environment(t, "dev")
	repo := tr.register(t, "Frontend", support.NewRemote(t).URL, "")
	other := tr
	other.project = createProject(t, tr.srv, tr.account, "billing")
	other.path = "/api/v1/projects/" + other.project.ID + "/tracked-repositories"
	foreignRepo, foreignEnvironment := other.register(t, "Ledger", support.NewRemote(t).URL, ""), other.environment(t, "dev")

	branch := map[string]string{"branch": "main"}
	dev.mapBranch(t, repo.ID, "develop")
	mixed := environment{tracker: other, id: dev.id} // This Project's environment under the other Project.
	for name, path := range map[string]string{
		"repository of another Project":  dev.mappingPath(foreignRepo.ID),
		"environment of another Project": mixed.mappingPath(foreignRepo.ID),
		"both of another Project":        mixed.mappingPath(repo.ID),
		"unknown repository":             dev.mappingPath(unknownID),
		"unknown environment":            environment{tracker: tr, id: unknownID}.mappingPath(repo.ID),
	} {
		if res := tr.srv.Do(t, "PUT", path, tr.account.AccessToken, branch); res.Status != 404 {
			t.Errorf("mapping with %s = %d %s, want 404", name, res.Status, res.Body)
		}
	}
	wantMappings(t, "after refused requests", dev.mappings(t, tr.account), branchMapping{repo.ID, "Frontend", "develop", "mapping", "not_synced", ""})
	tr.srv.Do(t, "GET", mixed.mappingPath(""), tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	foreignEnvironment.mapBranch(t, foreignRepo.ID, "main")
	crossing := environment{tracker: tr, id: foreignEnvironment.id}
	tr.srv.Do(t, "DELETE", crossing.mappingPath(foreignRepo.ID), tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	for _, invalid := range []string{"", " main", "a b", "../../HEAD", "a..b", "-delete", "a//b", "main/", "main.lock", "a~1", "HEAD^", "@{u}", `a\b`, "a\nb"} {
		t.Run("branch "+invalid, func(t *testing.T) {
			wantViolation(t, tr.srv.Do(t, "PUT", dev.mappingPath(repo.ID), tr.account.AccessToken, map[string]string{"branch": invalid}), "branch")
		})
	}
	tr.srv.Do(t, "PUT", dev.mappingPath("frontend"), tr.account.AccessToken, branch).WantError(t, 400, "BAD_REQUEST")
}
