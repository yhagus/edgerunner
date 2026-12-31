package platform_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

// accessibleProject is a Project with what the caller may do in it.
type accessibleProject struct {
	project
	Owner               *userRef
	OwnershipUnresolved bool
	Access              struct {
		Relationship string
		Permissions  []string
	}
}

// projectPage is one page of Projects.
type projectPage struct {
	Items              []accessibleProject
	Total, Page, Limit int
}

func (p projectPage) slugs() []string {
	slugs := make([]string, len(p.Items))
	for i, item := range p.Items {
		slugs[i] = item.Slug
	}
	return slugs
}

// findProjects lists Projects with a query such as ?scope=owned.
func findProjects(t *testing.T, srv *support.Server, by support.Account, query string) projectPage {
	t.Helper()
	var found projectPage
	srv.Do(t, "GET", "/api/v1/projects"+query, by.AccessToken, nil).Want(t, 200, &found)
	return found
}

// listProjects returns the Projects that the caller sees by default.
func listProjects(t *testing.T, srv *support.Server, by support.Account) []accessibleProject {
	t.Helper()
	return findProjects(t, srv, by, "").Items
}

func TestProjectIsPrivateToItsOwner(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, outsider := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	admin, viewer := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleViewer)

	var created accessibleProject
	srv.Do(t, "POST", "/api/v1/projects", owner.AccessToken, map[string]string{"slug": "rights", "name": "Rights"}).Want(t, 201, &created)
	if created.Owner == nil || *created.Owner != (userRef{ID: owner.ID, Name: biz.RoleQAEngineer}) || created.Access.Relationship != "owner" ||
		!slices.Contains(created.Access.Permissions, "projects:delete") {
		t.Errorf("created project = %+v, want it owned by its creator", created)
	}
	if list := listProjects(t, srv, owner); len(list) != 1 || list[0].ID != created.ID || list[0].Access.Relationship != "owner" {
		t.Errorf("projects of the owner = %+v", list)
	}

	path, unknown := "/api/v1/projects/"+created.ID, "/api/v1/projects/"+unknownID
	for _, account := range []support.Account{outsider, viewer} {
		if list := listProjects(t, srv, account); len(list) != 0 {
			t.Errorf("projects of an outsider = %+v, want none", list)
		}
		hidden, missing := srv.Do(t, "GET", path, account.AccessToken, nil), srv.Do(t, "GET", unknown, account.AccessToken, nil)
		hidden.WantError(t, 404, "NOT_FOUND")
		if string(hidden.Body) != string(missing.Body) {
			t.Errorf("private project = %s, want the answer for an unknown one %s", hidden.Body, missing.Body)
		}
	}
	srv.Do(t, "PATCH", path, outsider.AccessToken, map[string]string{"name": "Mine"}).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", path, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// An administrator inspects, without the Project showing up in their list.
	if list := listProjects(t, srv, admin); len(list) != 0 {
		t.Errorf("default list of an administrator = %+v, want none", list)
	}
	var inspected accessibleProject
	srv.Do(t, "GET", path, admin.AccessToken, nil).Want(t, 200, &inspected)
	if inspected.Name != "Rights" || inspected.Owner == nil || inspected.Owner.ID != owner.ID || inspected.Access.Relationship != "administrator" {
		t.Errorf("project for an administrator = %+v", inspected)
	}
	for _, permission := range inspected.Access.Permissions {
		if !strings.HasSuffix(permission, ":read") || strings.HasPrefix(permission, "chat_threads:") {
			t.Errorf("an administrator outside the Project has %s", permission)
		}
	}
	if !slices.Contains(inspected.Access.Permissions, "test_runs:read") {
		t.Errorf("permissions of an administrator = %q, want to inspect Test Runs", inspected.Access.Permissions)
	}
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]string{"name": "Mine"}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "DELETE", path, admin.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")

	// Membership opens the Project and adds nothing to a role.
	srv.Share(t, created.ID, viewer, admin)
	for _, account := range []support.Account{viewer, admin} {
		list := listProjects(t, srv, account)
		if len(list) != 1 || list[0].Access.Relationship != "member" || list[0].Owner == nil || list[0].Owner.ID != owner.ID {
			t.Errorf("projects of a member = %+v, want the shared one with its owner", list)
		}
	}
	var shared accessibleProject
	srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, &shared)
	if got := slices.Sorted(slices.Values(shared.Access.Permissions)); shared.Access.Relationship != "member" || !slices.Equal(got, slices.Sorted(slices.Values(viewerGrants))) {
		t.Errorf("access of a viewer = %+v, want what the role grants", shared.Access)
	}
	srv.Do(t, "PATCH", path, viewer.AccessToken, map[string]string{"name": "Mine"}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Unshare(t, created.ID, viewer, admin)
	srv.Do(t, "GET", path, viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}

func TestProjectOutlivesItsOwner(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, admin := srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	member, outsider := srv.SignIn(t, biz.RoleViewer), srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "rights")
	srv.Share(t, p.ID, member)
	srv.Do(t, "DELETE", "/api/v1/users/"+owner.ID, admin.AccessToken, nil).Want(t, 204, nil)

	path := "/api/v1/projects/" + p.ID
	for account, relationship := range map[support.Account]string{admin: "administrator", member: "member"} {
		var orphan accessibleProject
		srv.Do(t, "GET", path, account.AccessToken, nil).Want(t, 200, &orphan)
		if orphan.Owner != nil || orphan.Access.Relationship != relationship {
			t.Errorf("project without an owner = %+v, want no owner and the relationship %s", orphan, relationship)
		}
	}
	srv.Do(t, "GET", path, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]string{"name": "Mine"}).WantError(t, 403, "AUTH_FORBIDDEN")
}

// projectField returns the field that names the Project of an operation, or nil.
func (op operation) projectField() protoreflect.FieldDescriptor {
	if strings.HasPrefix(op.name, "/api.project.v1.ProjectService/") {
		return op.input.Fields().ByName("id")
	}
	return op.input.Fields().ByName("project_id")
}

// TestEveryProjectOperationChecksAccess names a private Project in each
// operation that takes one, and nothing else. An operation without the check
// answers with something other than NotFound: its result or, where it needs
// more, a failed validation. New operations are covered once they are declared.
func TestEveryProjectOperationChecksAccess(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, outsider, admin := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	engineer, invitedAdmin := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleAdmin)
	private := createProject(t, srv, owner, "rights")
	srv.Share(t, private.ID, engineer, invitedAdmin)

	// These name no Project in a field of their own, and check what they touch
	// themselves. Tests of their own cover them.
	withoutProject := []string{
		"/api.project.v1.ProjectService/ListProjects",
		"/api.project.v1.ProjectService/CreateProject",
		"/api.artifact.v1.ArtifactService/CreateArtifactLink",
		"/api.usage.v1.UsageService/ListUsage",
	}
	checked := 0
	for _, op := range declaredOperations(t) {
		field := op.projectField()
		if field == nil {
			resource, _, _ := strings.Cut(op.access.GetPermission(), ":")
			inProject := slices.ContainsFunc(viewerGrants, func(grant string) bool { return strings.HasPrefix(grant, resource+":") })
			if (inProject || resource == "interactive_takeover" || resource == "usage") && !slices.Contains(withoutProject, op.name) {
				t.Errorf("%s needs %s and names no Project", op.name, op.access.GetPermission())
			}
			continue
		}
		checked++
		t.Run(strings.TrimPrefix(op.name, "/"), func(t *testing.T) {
			call := func(by support.Account) codes.Code {
				in := dynamicpb.NewMessage(op.input)
				in.Set(field, protoreflect.ValueOfString(private.ID))
				return status.Code(srv.GRPC.Invoke(support.Bearer(t.Context(), by.AccessToken), op.name, in, dynamicpb.NewMessage(op.output)))
			}
			if got := call(outsider); got != codes.NotFound {
				t.Errorf("RPC as an outsider = %v, want NotFound", got)
			}
			permission := op.access.GetPermission()
			// Only Publishers and the Project Owner can manage Share Links, even when
			// an administrator can inspect the underlying Project.
			shareManagement := op.name == "/api.project.v1.ProjectService/ListSharedReports" || op.name == "/api.project.v1.ProjectService/RevokeSharedReport"
			mayInspect := !shareManagement && strings.HasSuffix(permission, ":read") && permission != "chat_threads:read"
			// The probe supplies only the project ID. An authorized request
			// can reach validation or look up a missing resource.
			allowed := func(code codes.Code) bool {
				switch op.name {
				case "/api.project.v1.TargetEnvironmentService/ListBranchMappings", "/api.project.v1.EnvironmentSecretService/ListEnvironmentSecrets":
					return code == codes.InvalidArgument // Missing target environment.
				}
				return code == codes.OK || code == codes.InvalidArgument || code == codes.NotFound || code == codes.FailedPrecondition
			}
			if got := call(admin); mayInspect && !allowed(got) || !mayInspect && got != codes.PermissionDenied {
				t.Errorf("RPC with %s as an administrator = %v, want it permitted: %t", permission, got, mayInspect)
			}
			forOwner := op.access.GetOwnerOnly() || slices.Contains(ownerGrants, permission)
			// Recovery is for administrators, invited or not.
			for name, refused := range map[string]bool{"engineer": forOwner || op.access.GetRecovery(), "administrator": forOwner || shareManagement} {
				member := map[string]support.Account{"engineer": engineer, "administrator": invitedAdmin}[name]
				if got := call(member); refused && got != codes.PermissionDenied || !refused && !allowed(got) {
					t.Errorf("RPC with %s as an invited %s = %v, want it refused: %t", permission, name, got, refused)
				}
			}
		})
	}
	if checked < 50 {
		t.Errorf("found %d operations in a Project, want the whole API", checked)
	}
	// Nobody changed or deleted it on the way.
	srv.Do(t, "GET", "/api/v1/projects/"+private.ID, owner.AccessToken, nil).Want(t, 200, nil)
}

// TestAccessReachesEverythingInAProject goes to the parts of a private Project
// with their IDs, as somebody could who has seen them before.
func TestAccessReachesEverythingInAProject(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	c := newChatStage(t, stack, srv)
	outsider, admin, member := srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleViewer)
	srv.Share(t, c.project.ID, member)
	run := stack.State.InsertTestRun(t, c.project.ID)
	log := put(t, stack.Artifacts(t), biz.NewArtifact{Kind: biz.ArtifactLog, Name: "run.log", Owner: biz.ArtifactOwner{Type: biz.TestRunArtifacts, ID: run}}, "log line")
	thread := c.thread(t)
	c.ask(t, thread.ID, c.account, "Hello")
	mine := createProject(t, srv, outsider, "mine")

	runs, links, file := testRunsPath(c.project)+"/"+run, "/api/v1/artifacts/"+log.ID+"/links", artifactPath(log.ID, "run.log")
	inspected := []struct{ method, path string }{
		{"GET", runs}, {"GET", runs + "/artifacts"}, {"POST", runs + "/event-links"}, {"GET", runs + "/events"}, {"POST", links}, {"GET", file},
	}
	chats := []struct{ method, path string }{
		{"GET", c.threads()}, {"GET", c.threads() + "/" + thread.ID}, {"GET", c.threads() + "/" + thread.ID + "/turns"}, {"GET", c.threads() + "/" + thread.ID + "/events"},
	}
	for _, part := range append(inspected, chats...) {
		srv.Do(t, part.method, part.path, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
		// Naming a Project of one's own does not help.
		if elsewhere := strings.Replace(part.path, c.project.ID, mine.ID, 1); elsewhere != part.path && part.path != c.threads() {
			srv.Do(t, part.method, elsewhere, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
		}
	}
	srv.Do(t, "GET", runs+"/preview", outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	for _, part := range inspected {
		for _, account := range []support.Account{admin, member} {
			if part.path == runs+"/events" {
				continue // It stays open.
			}
			if got := srv.Do(t, part.method, part.path, account.AccessToken, nil); got.Status >= 300 {
				t.Errorf("%s %s = %d %s, want it to be readable", part.method, part.path, got.Status, got.Body)
			}
		}
	}
	for _, part := range chats {
		srv.Do(t, part.method, part.path, admin.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	}
	launch := map[string]any{"targetEnvironmentId": c.environment, "mode": "api_only"}
	srv.Do(t, "POST", testRunsPath(c.project), admin.AccessToken, launch).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "POST", testRunsPath(c.project), outsider.AccessToken, launch).WantError(t, 404, "NOT_FOUND")

	// A link that was handed out acts as its user does now.
	link := createLink(t, stack, srv, member, log.ID)
	srv.Do(t, "GET", link, "", nil).Want(t, 200, nil)
	srv.Unshare(t, c.project.ID, member)
	srv.Do(t, "GET", link, "", nil).WantError(t, 404, "NOT_FOUND")

	// Usage covers the Projects of the caller. Administrators see all of it,
	// but not what private conversations are called.
	if report := usage(t, srv, outsider, url.Values{"projectIds": {c.project.ID}}); len(report.Items) != 0 || report.Total != 0 || report.Totals.Turns != 0 {
		t.Errorf("usage for an outsider = %+v, want none", report)
	}
	byThread := url.Values{"groupBy": {"chat_thread"}}
	if report := usage(t, srv, c.account, byThread); len(report.Items) != 1 || report.Items[0].Name == "" {
		t.Errorf("usage for the owner = %+v, want the thread with its title", report)
	}
	if report := usage(t, srv, admin, byThread); len(report.Items) != 1 || report.Items[0].ID != "" || report.Items[0].Name != "" || report.Items[0].Totals.Turns != 1 {
		t.Errorf("usage for an administrator = %+v, want what the thread used without its ID and title", report)
	}
}

func TestLiveConnectionsEndWithMembership(t *testing.T) {
	t.Parallel()
	p := newPreviewStage(t)
	member := p.api.SignIn(t, biz.RoleViewer)
	p.api.Share(t, p.project.ID, member)
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	run := p.launch(t, map[string]any{"mode": "ui_live"})
	p.awaitPreview(t, run, "live")
	events, screen := p.watchRun(t, p.stack, member, run.ID), support.WatchScreen(t, p.api.OpenPreview(t, p.path(run), member))
	screen.Await(t, "red", support.Shows(120, 120, red))

	p.api.Unshare(t, p.project.ID, member)
	support.WantClosed(t, screen.AwaitEnd(t), websocket.ClosePolicyViolation, "access_lost")
	for {
		event, ok := events.next()
		if !ok {
			break
		}
		if event.Type == "run_finished" {
			t.Fatal("the stream went on until the run ended")
		}
	}
	p.api.Do(t, "POST", p.path(run)+"/cancel", p.account.AccessToken, nil).Want(t, 200, nil)
	p.awaitRun(t, run.ID, finished)
}
