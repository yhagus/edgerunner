package platform_test

import (
	"net/url"
	"slices"
	"sync"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// projectMember is a member of a Project as the API returns it.
type projectMember struct {
	User  userRef
	Owner bool
	Email *string
}

func membersPath(projectID string) string { return "/api/v1/projects/" + projectID + "/members" }

func invite(t *testing.T, srv *support.Server, by support.Account, projectID, userID string) support.Response {
	t.Helper()
	return srv.Do(t, "POST", membersPath(projectID), by.AccessToken, map[string]string{"userId": userID})
}

// memberIDs returns the IDs of the members that by sees, the owner first.
func memberIDs(t *testing.T, srv *support.Server, by support.Account, projectID string) []string {
	t.Helper()
	var members []projectMember
	srv.Do(t, "GET", membersPath(projectID), by.AccessToken, nil).Want(t, 200, &members)
	ids := make([]string, len(members))
	for i, m := range members {
		ids[i] = m.User.ID
		if m.Owner != (i == 0) {
			t.Errorf("members = %+v, want the owner first and marked", members)
		}
	}
	return ids
}

func TestOwnerInvitesAMember(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	p := createProject(t, srv, owner, "rights")
	if got := memberIDs(t, srv, owner, p.ID); !slices.Equal(got, []string{owner.ID}) {
		t.Errorf("members of a new project = %q, want its owner only", got)
	}

	var invited projectMember
	invite(t, srv, owner, p.ID, viewer.ID).Want(t, 201, &invited)
	if invited.User != (userRef{ID: viewer.ID, Name: biz.RoleViewer}) || invited.Owner || invited.Email == nil || *invited.Email != viewer.Email {
		t.Errorf("invited member = %+v, want the viewer with their email", invited)
	}
	var shared accessibleProject
	srv.Do(t, "GET", "/api/v1/projects/"+p.ID, viewer.AccessToken, nil).Want(t, 200, &shared)
	if shared.Access.Relationship != "member" {
		t.Errorf("access after the invitation = %+v, want that of a member", shared.Access)
	}
	if got := memberIDs(t, srv, viewer, p.ID); !slices.Equal(got, []string{owner.ID, viewer.ID}) {
		t.Errorf("members = %q, want the owner and the viewer", got)
	}
}

func TestInvitationIsRefused(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, admin := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	member, deactivated := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleViewer)
	p := createProject(t, srv, owner, "rights")
	invite(t, srv, owner, p.ID, member.ID).Want(t, 201, nil)
	srv.Do(t, "POST", "/api/v1/users/"+deactivated.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)

	invite(t, srv, owner, p.ID, member.ID).WantError(t, 409, "PROJECT_MEMBER_EXISTS")
	invite(t, srv, owner, p.ID, owner.ID).WantError(t, 409, "PROJECT_MEMBER_EXISTS")
	for _, userID := range []string{deactivated.ID, unknownID, "", "somebody"} {
		invite(t, srv, owner, p.ID, userID).WantError(t, 400, "VALIDATION_FAILED")
	}
	if got := memberIDs(t, srv, owner, p.ID); !slices.Equal(got, []string{owner.ID, member.ID}) {
		t.Errorf("members after refused invitations = %q, want the owner and one member", got)
	}
}

func TestOnlyTheOwnerManagesMembers(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, viewer, admin := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer), srv.SignIn(t, biz.RoleAdmin)
	engineer, outsider := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "rights")
	for _, account := range []support.Account{viewer, engineer} {
		invite(t, srv, owner, p.ID, account.ID).Want(t, 201, nil)
	}

	path := membersPath(p.ID)
	denied := func(by support.Account, status int, code string) {
		t.Helper()
		invite(t, srv, by, p.ID, outsider.ID).WantError(t, status, code)
		invite(t, srv, by, p.ID, by.ID).WantError(t, status, code)
		srv.Do(t, "DELETE", path+"/"+viewer.ID, by.AccessToken, nil).WantError(t, status, code)
		srv.Do(t, "DELETE", path+"/"+owner.ID, by.AccessToken, nil).WantError(t, status, code)
		srv.Do(t, "GET", invitablePath(p.ID, "qa.test"), by.AccessToken, nil).WantError(t, status, code)
	}
	for _, account := range []support.Account{viewer, engineer, admin} {
		denied(account, 403, "AUTH_FORBIDDEN")
	}
	denied(outsider, 404, "NOT_FOUND")
	srv.Do(t, "GET", path, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// An invitation does not make an administrator an owner.
	invite(t, srv, owner, p.ID, admin.ID).Want(t, 201, nil)
	denied(admin, 403, "AUTH_FORBIDDEN")

	// Who may read the Project sees who takes part, but no email addresses.
	for _, account := range []support.Account{viewer, engineer, admin} {
		var members []map[string]any
		srv.Do(t, "GET", path, account.AccessToken, nil).Want(t, 200, &members)
		withoutEmail := func(m map[string]any) bool { email, ok := m["email"]; return ok && email == nil }
		if len(members) != 4 || slices.ContainsFunc(members, func(m map[string]any) bool { return !withoutEmail(m) }) {
			t.Errorf("members for one who is not the owner = %v, want all 4 with null as their email address", members)
		}
	}
}

func TestOwnerRevokesAndReinvites(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	c := newChatStage(t, stack, srv)
	owner, member, admin := c.account, srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	other := createProject(t, srv, owner, "other")
	for _, account := range []support.Account{member, admin} {
		invite(t, srv, owner, c.project.ID, account.ID).Want(t, 201, nil)
	}
	invite(t, srv, owner, other.ID, member.ID).Want(t, 201, nil)
	project, members := "/api/v1/projects/"+c.project.ID, membersPath(c.project.ID)
	var thread chatThread
	srv.Do(t, "POST", c.threads(), member.AccessToken, map[string]any{"targetEnvironmentId": c.environment}).Want(t, 201, &thread)
	since := support.AuditClock()

	srv.Do(t, "DELETE", members+"/"+member.ID, owner.AccessToken, nil).Want(t, 204, nil)
	for _, path := range []string{project, members, c.threads(), c.threads() + "/" + thread.ID} {
		srv.Do(t, "GET", path, member.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	}
	if list := listProjects(t, srv, member); len(list) != 1 || list[0].ID != other.ID {
		t.Errorf("projects of the removed member = %+v, want the other one only", list)
	}
	srv.Do(t, "DELETE", members+"/"+member.ID, owner.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", members+"/"+owner.ID, owner.AccessToken, nil).WantError(t, 409, "PROJECT_OWNER_NOT_REMOVABLE")

	// A removed administrator oversees the Project like any other.
	srv.Do(t, "DELETE", members+"/"+admin.ID, owner.AccessToken, nil).Want(t, 204, nil)
	var inspected accessibleProject
	srv.Do(t, "GET", project, admin.AccessToken, nil).Want(t, 200, &inspected)
	if inspected.Access.Relationship != "administrator" {
		t.Errorf("access of a removed administrator = %+v, want oversight", inspected.Access)
	}
	srv.Do(t, "GET", c.threads(), admin.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")

	invite(t, srv, owner, c.project.ID, member.ID).Want(t, 201, nil)
	srv.Do(t, "GET", c.threads()+"/"+thread.ID, member.AccessToken, nil).Want(t, 200, nil)

	var recorded []string
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.TargetType == "user" && e.Target == member.ID && e.Actor == owner.ID && e.Details == `{"project_id": "`+c.project.ID+`"}` {
			recorded = append(recorded, e.Action+" "+e.Outcome+" "+e.Reason)
		}
	}
	want := []string{"project_member.revoke success ", "project_member.revoke failure NOT_FOUND", "project_member.invite success "}
	if !slices.Equal(recorded, want) {
		t.Errorf("audit trail = %q, want %q", recorded, want)
	}
}

func invitablePath(projectID, search string) string {
	return "/api/v1/projects/" + projectID + "/invitable-users?" + url.Values{"search": {search}}.Encode()
}

func TestOwnerFindsWhomToInvite(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, member, admin := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer), srv.SignIn(t, biz.RoleAdmin)
	p := createProject(t, srv, owner, "rights")
	invite(t, srv, owner, p.ID, member.ID).Want(t, 201, nil)
	create := func(name, email string) string {
		var created struct{ ID string }
		srv.Do(t, "POST", "/api/v1/users", admin.AccessToken, map[string]any{
			"email": email, "name": name, "password": "first-day-pass-phrase", "roleIds": []string{}}).Want(t, 201, &created)
		return created.ID
	}
	ines, gone := create("Ines Duarte", "ines@example.test"), create("Ines Former", "former@example.test")
	srv.Do(t, "POST", "/api/v1/users/"+gone+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)

	find := func(search string) []map[string]any {
		t.Helper()
		var found []map[string]any
		srv.Do(t, "GET", invitablePath(p.ID, search), owner.AccessToken, nil).Want(t, 200, &found)
		return found
	}
	for _, search := range []string{"ines", "DUARTE", " ines@example "} {
		found := find(search)
		if len(found) != 1 || len(found[0]) != 3 || found[0]["id"] != ines || found[0]["name"] != "Ines Duarte" || found[0]["email"] != "ines@example.test" {
			t.Errorf("search for %q = %v, want the ID, name and email of the active Ines alone", search, found)
		}
	}
	// The accounts of the owner and the member are in this domain too.
	if found := find("@qa.test"); len(found) != 1 || found[0]["id"] != admin.ID {
		t.Errorf("search for the domain = %v, want who takes no part yet", found)
	}
	if found := find("%%"); len(found) != 0 {
		t.Errorf("search for a wildcard = %v, want it taken literally", found)
	}
	for _, search := range []string{"", "  ", "i"} {
		srv.Do(t, "GET", invitablePath(p.ID, search), owner.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	}

	for i := range 11 {
		create("Tester", string(rune('a'+i))+"@many.test")
	}
	if found := find("many.test"); len(found) != 10 {
		t.Errorf("search with 11 matches returned %d, want the first 10", len(found))
	}
}

func TestConcurrentInvitationsAddOneMember(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	p := createProject(t, srv, owner, "rights")
	members := projectv1.NewProjectMemberServiceClient(srv.GRPC)
	ctx := support.Bearer(t.Context(), owner.AccessToken)
	results := make([]codes.Code, 8)
	var requests sync.WaitGroup
	for i := range results {
		requests.Go(func() {
			_, err := members.InviteProjectMember(ctx, &projectv1.InviteProjectMemberRequest{ProjectId: p.ID, UserId: viewer.ID})
			results[i] = status.Code(err)
		})
	}
	requests.Wait()
	slices.Sort(results)
	if want := append([]codes.Code{codes.OK}, slices.Repeat([]codes.Code{codes.AlreadyExists}, len(results)-1)...); !slices.Equal(results, want) {
		t.Errorf("concurrent invitations = %v, want one to succeed", results)
	}
	if got := memberIDs(t, srv, owner, p.ID); !slices.Equal(got, []string{owner.ID, viewer.ID}) {
		t.Errorf("members = %q, want the viewer once", got)
	}
}

// TestInvitationDuringTransfer invites a user while the Project is becoming
// theirs, which must not leave them with a membership beside their ownership.
func TestInvitationDuringTransfer(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	owner, next := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "rights")
	members := projectv1.NewProjectMemberServiceClient(srv.GRPC)
	ctx, answer := support.Bearer(t.Context(), owner.AccessToken), make(chan error, 1)
	stack.State.ChangeOwner(t, p.ID, next, func() {
		_, err := members.InviteProjectMember(ctx, &projectv1.InviteProjectMemberRequest{ProjectId: p.ID, UserId: next.ID})
		answer <- err
	})
	if err := <-answer; status.Code(err) != codes.PermissionDenied {
		t.Errorf("invitation by the former owner = %v, want PermissionDenied", err)
	}
	if got := memberIDs(t, srv, next, p.ID); !slices.Equal(got, []string{next.ID}) {
		t.Errorf("members = %q, want the new owner once", got)
	}
}
