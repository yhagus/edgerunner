package platform_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// ownerGrants are the permissions that hold only for the owner of a Project,
// whatever the roles of others grant. Branch Mappings come under
// target_environments:update.
var ownerGrants = []string{
	"environment_secrets:create", "environment_secrets:delete", "environment_secrets:update",
	"projects:delete", "projects:update",
	"target_environments:create", "target_environments:delete", "target_environments:update",
	"tracked_repositories:create", "tracked_repositories:delete", "tracked_repositories:sync", "tracked_repositories:update",
	"user_acceptance:assign",
}

// Who may do something in a Project.
type capability string

const (
	inspecting    capability = "inspecting"    // Everybody with access.
	collaborating capability = "collaborating" // The owner and invited engineers.
	managing      capability = "managing"      // The owner.
)

// participant is somebody in the permission matrix of a Project.
type participant struct {
	support.Account
	name         string
	may          []capability
	relationship string // Empty for an outsider.
}

// projectParts is one of each thing in a Project, made by its owner.
type projectParts struct {
	environment
	name                      string // Tells the parts of one set from those of another.
	repository, issue, run    string
	preset, schedule          string // The schedule launches the preset.
	unused                    string // Another preset.
	edited, deleted, reverted assetChange
}

func (tr tracker) parts(t *testing.T, stack *support.Stack, name string) projectParts {
	t.Helper()
	p := projectParts{environment: tr.environment(t, name), name: name}
	p.repository = tr.register(t, name, support.NewRemote(t).URL, "").ID
	p.mapBranch(t, p.repository, "main")
	p.createSecret(t, "QA_PASSWORD", "matrix-secret-value").Want(t, 201, nil)
	preset := p.environment.preset(t, name, nil)
	p.preset, p.schedule = preset.ID, p.environment.schedule(t, preset, name, nil).ID
	p.unused = p.environment.preset(t, name+"-unused", nil).ID
	p.issue = tr.report(t, nil).ID
	p.run = stack.State.InsertTestRun(t, tr.project.ID)
	for file, change := range map[string]*assetChange{"edited": &p.edited, "deleted": &p.deleted, "reverted": &p.reverted} {
		tr.srv.Do(t, "POST", assetFile(tr.project), tr.account.AccessToken, map[string]string{"path": name + "/" + file + ".md", "content": file}).Want(t, 201, change)
	}
	return p
}

func assetFile(p project) string { return "/api/v1/projects/" + p.ID + "/qa-assets/file" }

// projectOperation is a request about a part of a Project.
type projectOperation struct {
	needs        capability
	method, path string
	body         any
	status       int // The answer to those who may.
}

// operations returns a valid request for each capability on each part. In this
// order one user can make all of them.
func (p projectParts) operations() []projectOperation {
	type fields = map[string]any
	root := "/api/v1/projects/" + p.project.ID
	repository, target := root+"/tracked-repositories/"+p.repository, environmentsPath(p.project)+"/"+p.id
	preset, schedule, issue := presetsPath(p.project)+"/"+p.preset, schedulesPath(p.project)+"/"+p.schedule, findingsPath(p.project)+"/"+p.issue
	added := p.name + "-added"
	return []projectOperation{
		{inspecting, "GET", root, nil, 200},
		{inspecting, "GET", root + "/tracked-repositories", nil, 200},
		{inspecting, "GET", repository, nil, 200},
		{inspecting, "GET", environmentsPath(p.project), nil, 200},
		{inspecting, "GET", target, nil, 200},
		{inspecting, "GET", p.secretPath(""), nil, 200},
		{inspecting, "GET", p.mappingPath(""), nil, 200},
		{inspecting, "GET", p.authStatesPath(), nil, 200},
		{inspecting, "GET", root + "/qa-assets/tree", nil, 200},
		{inspecting, "GET", root + "/qa-assets/commits/" + p.reverted.CommitSHA, nil, 200},
		{inspecting, "GET", preset, nil, 200},
		{inspecting, "GET", schedule, nil, 200},
		{inspecting, "GET", issue, nil, 200},
		{inspecting, "GET", testRunsPath(p.project) + "/" + p.run, nil, 200},
		{inspecting, "GET", testRunsPath(p.project) + "/" + p.run + "/artifacts", nil, 200},

		{managing, "PATCH", root, fields{"name": added}, 200},
		{managing, "POST", root + "/tracked-repositories", fields{"name": added, "remoteUrl": "https://git.acme.test/" + added + ".git"}, 201},
		{managing, "PATCH", repository, fields{"name": p.name + "-renamed"}, 200},
		{managing, "POST", repository + "/sync", nil, 202},
		{managing, "POST", environmentsPath(p.project), environmentInput(added), 201},
		{managing, "PATCH", target, fields{"webBaseUrl": "https://elsewhere.acme.test"}, 200},
		{managing, "POST", p.secretPath(""), fields{"key": "ADDED", "value": "matrix-secret-value"}, 201},
		{managing, "PATCH", p.secretPath("QA_PASSWORD"), fields{"value": "matrix-secret-changed"}, 200},
		{managing, "PUT", p.mappingPath(p.repository), fields{"branch": "develop"}, 200},

		{collaborating, "POST", assetFile(p.project), fields{"path": added + ".md", "content": "x"}, 201},
		{collaborating, "PUT", assetFile(p.project), fields{"path": p.edited.Path, "version": p.edited.Version, "content": "changed"}, 200},
		{collaborating, "DELETE", assetFile(p.project) + "?path=" + p.deleted.Path + "&version=" + p.deleted.Version, nil, 200},
		{collaborating, "POST", root + "/qa-assets/commits/" + p.reverted.CommitSHA + "/revert", nil, 200},
		{collaborating, "POST", findingsPath(p.project), findingInput(nil), 201},
		{collaborating, "PATCH", issue, fields{"status": "resolved"}, 200},
		{collaborating, "DELETE", issue, nil, 204},
		{collaborating, "POST", presetsPath(p.project), fields{"name": added, "targetEnvironmentId": p.id, "mode": "api_only"}, 201},
		{collaborating, "PATCH", preset, fields{"retries": 1}, 200},
		{collaborating, "POST", preset + "/launch", nil, 201},
		{collaborating, "POST", testRunsPath(p.project), fields{"targetEnvironmentId": p.id, "mode": "api_only"}, 201},
		{collaborating, "POST", root + "/chat-threads", fields{"targetEnvironmentId": p.id}, 201},
		{collaborating, "POST", schedulesPath(p.project), fields{"name": added, "runPresetId": p.preset, "cron": "0 2 * * *", "timeZone": "UTC"}, 201},
		{collaborating, "PATCH", schedule, fields{"cron": "0 3 * * *"}, 200},
		{collaborating, "PUT", schedule + "/webhook", fields{"kind": "slack", "url": "https://hooks.acme.test/x"}, 200},
		{collaborating, "DELETE", schedule + "/webhook", nil, 200},
		{collaborating, "DELETE", schedule, nil, 204},
		{collaborating, "DELETE", presetsPath(p.project) + "/" + p.unused, nil, 204},

		{managing, "DELETE", p.mappingPath(p.repository), nil, 204},
		{managing, "DELETE", p.secretPath("QA_PASSWORD"), nil, 204},
		{managing, "DELETE", repository, nil, 204},
		{managing, "DELETE", target, nil, 204},
	}
}

// contents returns what the owner reads about the Project.
func (p projectParts) contents(t *testing.T) map[string]string {
	t.Helper()
	contents := map[string]string{}
	root := "/api/v1/projects/" + p.project.ID
	for _, path := range []string{root, root + "/members", root + "/tracked-repositories", environmentsPath(p.project), p.secretPath(""), p.mappingPath(""),
		root + "/qa-assets/commits", findingsPath(p.project), presetsPath(p.project), schedulesPath(p.project), testRunsPath(p.project), root + "/chat-threads"} {
		res := p.srv.Do(t, "GET", path, p.account.AccessToken, nil)
		res.Want(t, 200, nil)
		contents[path] = string(res.Body)
	}
	return contents
}

// partID matches the ID of a part of a Project in a path: a UUID or a commit.
var partID = regexp.MustCompile(`/([0-9a-f-]{36}|[0-9a-f]{40})(/|$)`)

// TestProjectPermissionMatrix has everybody who can be involved with a Project
// try every kind of change on the same parts. Nothing they may not do leaves a
// trace, also when they name a Project of their own instead. Then those who may
// do it.
func TestProjectPermissionMatrix(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, localRemotes)
	srv := stack.Start(t, "api") // Without a worker nothing changes on its own.
	tr := newTracker(t, srv)
	all := []capability{inspecting, collaborating, managing}
	owner := participant{tr.account, "owner", all, "owner"}
	engineer := participant{srv.NewAccount(t, biz.RoleQAEngineer), "engineer", all[:2], "member"}
	viewer := participant{srv.NewAccount(t, biz.RoleViewer), "viewer", all[:1], "member"}
	invitedAdmin := participant{srv.NewAccount(t, biz.RoleAdmin), "invited-admin", all[:2], "member"}
	admin := participant{srv.NewAccount(t, biz.RoleAdmin), "admin", all[:1], "administrator"}
	outsider := participant{srv.NewAccount(t, biz.RoleQAEngineer), "outsider", nil, ""}
	srv.Share(t, tr.project.ID, engineer.Account, viewer.Account, invitedAdmin.Account)
	shared := tr.parts(t, stack, "shared")
	before := shared.contents(t)

	remove := projectOperation{managing, "DELETE", "/api/v1/projects/" + tr.project.ID, nil, 204}
	for _, by := range []participant{engineer, viewer, invitedAdmin, admin, outsider} {
		t.Run(by.name+" is refused", func(t *testing.T) {
			own := ""
			if by.name != viewer.name { // Viewers cannot create a Project.
				own = createProject(t, srv, by.Account, "own-"+by.name).ID
			}
			for _, op := range append(shared.operations(), remove) {
				path, _, _ := strings.Cut(op.path, "?")
				if inside := strings.TrimPrefix(path, "/api/v1/projects/"+tr.project.ID); own != "" && partID.MatchString(inside) {
					forged := strings.Replace(op.path, tr.project.ID, own, 1)
					if res := srv.Do(t, op.method, forged, by.AccessToken, op.body); res.Status != 404 {
						t.Errorf("%s %s = %d %s, want 404", op.method, forged, res.Status, res.Body)
					}
				}
				if slices.Contains(by.may, op.needs) {
					continue
				}
				res := srv.Do(t, op.method, op.path, by.AccessToken, op.body)
				if by.relationship == "" {
					res.WantError(t, 404, "NOT_FOUND")
				} else {
					res.WantError(t, 403, "AUTH_FORBIDDEN")
				}
			}
		})
	}
	after := shared.contents(t)
	for path, want := range before {
		if after[path] != want {
			t.Errorf("%s after refused requests = %s, want %s", path, after[path], want)
		}
	}

	for _, by := range []participant{engineer, viewer, invitedAdmin, admin, owner} {
		parts := tr.parts(t, stack, by.name) // Of the owner, so that others work on what is not theirs.
		t.Run(by.name+" is permitted", func(t *testing.T) {
			for _, op := range parts.operations() {
				if !slices.Contains(by.may, op.needs) {
					continue
				}
				if res := srv.Do(t, op.method, op.path, by.AccessToken, op.body); res.Status != op.status {
					t.Errorf("%s %s = %d %s, want %d", op.method, op.path, res.Status, res.Body, op.status)
				}
			}
			if !slices.Contains(by.may, collaborating) {
				return
			}
			// What they start themselves is theirs to go on with.
			mine := environment{tracker: tracker{srv: srv, account: by.Account, project: tr.project}, id: tr.environment(t, by.name+"-own").id}
			run := mine.launch(t, nil)
			srv.Do(t, "POST", testRunsPath(tr.project)+"/"+run.ID+"/cancel", by.AccessToken, nil).Want(t, 200, nil)
			var thread chatThread
			threads := "/api/v1/projects/" + tr.project.ID + "/chat-threads"
			srv.Do(t, "POST", threads, by.AccessToken, map[string]any{"targetEnvironmentId": mine.id}).Want(t, 201, &thread)
			srv.Do(t, "GET", threads+"/"+thread.ID, by.AccessToken, nil).Want(t, 200, nil)
		})
	}
	srv.Do(t, remove.method, remove.path, owner.AccessToken, nil).Want(t, remove.status, nil)
}

// TestProjectAccessListsWhatHolds reads the permissions that the dashboard
// shows its controls by.
func TestProjectAccessListsWhatHolds(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t, "api")
	owner, engineer := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	viewer, invitedAdmin := srv.SignIn(t, biz.RoleViewer), srv.SignIn(t, biz.RoleAdmin)
	p := createProject(t, srv, owner, "rights")
	srv.Share(t, p.ID, engineer, viewer, invitedAdmin)

	forMember := func(grants []string) []string {
		return slices.DeleteFunc(slices.Clone(grants), func(grant string) bool { return slices.Contains(ownerGrants, grant) })
	}
	for _, test := range []struct {
		name         string
		by           support.Account
		relationship string
		want         []string
	}{
		{"owner", owner, "owner", qaEngineerGrants},
		{"invited engineer", engineer, "member", forMember(qaEngineerGrants)},
		{"invited viewer", viewer, "member", viewerGrants},
		{"invited administrator", invitedAdmin, "member", forMember(biz.Permissions())},
	} {
		t.Run(test.name, func(t *testing.T) {
			var read accessibleProject
			srv.Do(t, "GET", "/api/v1/projects/"+p.ID, test.by.AccessToken, nil).Want(t, 200, &read)
			listed := listProjects(t, srv, test.by)
			if len(listed) != 1 {
				t.Fatalf("listed projects = %+v, want the shared one", listed)
			}
			want := slices.Sorted(slices.Values(test.want))
			for _, access := range []accessibleProject{read, listed[0]} {
				if got := slices.Sorted(slices.Values(access.Access.Permissions)); access.Access.Relationship != test.relationship || !slices.Equal(got, want) {
					t.Errorf("access = %+v, want %s with %q", access.Access, test.relationship, want)
				}
			}
		})
	}
}

// TestScheduleOfAMemberLaunches has a due time act for an invited engineer, who
// may launch Test Runs but not manage the environment that they run against.
func TestScheduleOfAMemberLaunches(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	dev := newTracker(t, srv).environment(t, "dev")
	preset := dev.preset(t, "API", nil)
	member := dev
	member.account = dev.member(t, srv.NewAccount(t, biz.RoleQAEngineer))
	s := member.schedule(t, preset, "Nightly", nil)
	makeDue(t, stack.OpenDB(t), s.ID, time.Now().Add(-time.Minute))
	got := member.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue != nil })
	if got.LastDue.Outcome != "launched" || got.LastRun == nil {
		t.Fatalf("due time = %+v, want a Test Run", got.LastDue)
	}
	if run := member.awaitRun(t, got.LastRun.ID, finished); run.LaunchedBy.ID != member.account.ID {
		t.Errorf("launched by %+v, want the member", run.LaunchedBy)
	}
}

// TestDeletedProjectTakesItsPartsWithIt has those who could use a Project ask
// for everything that was in it, their own Chat Threads included.
func TestDeletedProjectTakesItsPartsWithIt(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, localRemotes)
	srv := stack.Start(t, "api")
	tr := newTracker(t, srv)
	engineer, admin := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleAdmin)
	srv.Share(t, tr.project.ID, engineer)
	parts := tr.parts(t, stack, "doomed")
	root := "/api/v1/projects/" + tr.project.ID

	threads := map[string]string{}
	for _, creator := range []support.Account{tr.account, engineer} {
		var thread struct{ ID string }
		srv.Do(t, "POST", root+"/chat-threads", creator.AccessToken, map[string]string{"targetEnvironmentId": parts.id}).Want(t, 201, &thread)
		threads[creator.ID] = root + "/chat-threads/" + thread.ID
		srv.Do(t, "GET", threads[creator.ID], creator.AccessToken, nil).Want(t, 200, nil)
	}

	srv.Do(t, "DELETE", root, tr.account.AccessToken, nil).Want(t, 204, nil)

	for name, account := range map[string]support.Account{"owner": tr.account, "engineer": engineer, "administrator": admin} {
		for _, op := range append(parts.operations(), projectOperation{method: "GET", path: root + "/members"}) {
			if res := srv.Do(t, op.method, op.path, account.AccessToken, op.body); res.Status != 404 {
				t.Errorf("%s: %s %s = %d %s, want 404", name, op.method, op.path, res.Status, res.Body)
			}
		}
		if thread := threads[account.ID]; thread != "" {
			srv.Do(t, "GET", thread, account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
			srv.Do(t, "GET", thread+"/turns", account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
		}
	}
}
