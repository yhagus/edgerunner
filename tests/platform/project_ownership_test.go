package platform_test

import (
	"net/url"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

func transfer(t *testing.T, srv *support.Server, by support.Account, projectID, userID string) support.Response {
	t.Helper()
	return srv.Do(t, "POST", "/api/v1/projects/"+projectID+"/transfer", by.AccessToken, map[string]string{"userId": userID})
}

// readProject returns the Project as by sees it.
func readProject(t *testing.T, srv *support.Server, by support.Account, projectID string) accessibleProject {
	t.Helper()
	var p accessibleProject
	srv.Do(t, "GET", "/api/v1/projects/"+projectID, by.AccessToken, nil).Want(t, 200, &p)
	return p
}

// wantOwner requires that owner has the Project and all of others are members,
// in the order that the API lists them.
func wantOwner(t *testing.T, srv *support.Server, projectID string, owner support.Account, others ...support.Account) {
	t.Helper()
	want := []string{owner.ID}
	for _, other := range others {
		want = append(want, other.ID)
	}
	if got := memberIDs(t, srv, owner, projectID); !slices.Equal(got, want) {
		t.Errorf("members = %q, want the owner and then the others %q", got, want)
	}
	if p := readProject(t, srv, owner, projectID); p.Access.Relationship != "owner" || p.Owner == nil || p.Owner.ID != owner.ID || p.OwnershipUnresolved {
		t.Errorf("project = %+v, want it owned by %s", p, owner.ID)
	}
}

func TestOwnerTransfersTheProject(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	c := newChatStage(t, stack, srv)
	owner, next := c.account, srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Share(t, c.project.ID, next)
	thread := c.thread(t)
	run := environment{tracker: tracker{srv: srv, account: owner, project: c.project}, id: c.environment}.launch(t, nil)
	since := support.AuditClock()

	transfer(t, srv, owner, c.project.ID, next.ID).Want(t, 204, nil)
	wantOwner(t, srv, c.project.ID, next, owner)
	project := "/api/v1/projects/" + c.project.ID
	if p := readProject(t, srv, owner, c.project.ID); p.Access.Relationship != "member" || slices.Contains(p.Access.Permissions, "projects:update") {
		t.Errorf("access of the former owner = %+v, want that of a member", p.Access)
	}
	srv.Do(t, "PATCH", project, owner.AccessToken, map[string]string{"name": "Mine"}).WantError(t, 403, "AUTH_FORBIDDEN")
	transfer(t, srv, owner, c.project.ID, owner.ID).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", project, next.AccessToken, map[string]string{"name": "Ours"}).Want(t, 200, nil)

	// Chat Threads and Test Runs stay with those who made them.
	srv.Do(t, "GET", c.threads()+"/"+thread.ID, owner.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", c.threads()+"/"+thread.ID, next.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	var launched testRun
	srv.Do(t, "GET", testRunsPath(c.project)+"/"+run.ID, next.AccessToken, nil).Want(t, 200, &launched)
	if launched.LaunchedBy == nil || launched.LaunchedBy.ID != owner.ID {
		t.Errorf("launched by %+v, want the former owner", launched.LaunchedBy)
	}

	var recorded []support.AuditEvent
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.Action == "project.transfer" {
			recorded = append(recorded, e)
		}
	}
	details := `{"new_owner_id": "` + next.ID + `", "former_owner_id": "` + owner.ID + `"}`
	if len(recorded) != 1 || recorded[0].Actor != owner.ID || recorded[0].Target != c.project.ID || recorded[0].Outcome != "success" || recorded[0].Details != details {
		t.Errorf("audit trail = %+v, want the transfer with %s", recorded, details)
	}
}

// accountWith creates a user with the given roles and signs them in. Roles are
// named, and exist already.
func accountWith(t *testing.T, srv *support.Server, admin support.Account, name, email string, roles ...string) support.Account {
	t.Helper()
	var known []struct{ ID, Name string }
	srv.Do(t, "GET", "/api/v1/roles", admin.AccessToken, nil).Want(t, 200, &known)
	roleIDs := []string{}
	for _, role := range known {
		if slices.Contains(roles, role.Name) {
			roleIDs = append(roleIDs, role.ID)
		}
	}
	password := "first-day-pass-phrase"
	srv.Do(t, "POST", "/api/v1/users", admin.AccessToken, map[string]any{
		"email": email, "name": name, "password": password, "emailVerified": true, "roleIds": roleIDs}).Want(t, 201, nil)
	return srv.Login(t, email, password)
}

func deactivate(t *testing.T, srv *support.Server, admin, account support.Account) {
	t.Helper()
	srv.Do(t, "POST", "/api/v1/users/"+account.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)
}

// recipients returns the IDs that a lookup of new owners finds.
func recipients(t *testing.T, srv *support.Server, by support.Account, projectID, lookup, search string) []string {
	t.Helper()
	var found []map[string]any
	srv.Do(t, "GET", "/api/v1/projects/"+projectID+"/"+lookup+"?"+url.Values{"search": {search}}.Encode(), by.AccessToken, nil).Want(t, 200, &found)
	ids := []string{}
	for _, user := range found {
		if len(user) != 3 || user["name"] == "" || user["email"] == "" {
			t.Errorf("found %v, want an ID, a name and an email address", user)
		}
		ids = append(ids, user["id"].(string))
	}
	return ids
}

// splitRoles stores two roles that grant owning a Project only together.
func splitRoles(t *testing.T, stack *support.Stack) {
	t.Helper()
	stack.State.InsertRole(t, "01930000-0000-7000-8000-0000000000a1", "founder")
	stack.State.ReplaceGrants(t, "founder", "projects:read", "projects:create", "projects:update")
	stack.State.InsertRole(t, "01930000-0000-7000-8000-0000000000a2", "remover")
	stack.State.ReplaceGrants(t, "remover", "projects:read", "projects:delete")
}

func TestTransferNeedsAnEligibleMember(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	splitRoles(t, stack)
	owner, admin := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	viewer, outsider := srv.SignIn(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	partial := accountWith(t, srv, admin, "Anna Partial", "anna@example.test", "founder")
	both := accountWith(t, srv, admin, "Bea Both", "bea@example.test", "founder", "remover")
	gone := accountWith(t, srv, admin, "Cleo Gone", "cleo@example.test", biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "rights")
	srv.Share(t, p.ID, viewer, partial, both, gone)
	deactivate(t, srv, admin, gone)
	since := support.AuditClock()

	for name, userID := range map[string]string{"viewer": viewer.ID, "member with some grants": partial.ID, "deactivated member": gone.ID,
		"outsider": outsider.ID, "administrator": admin.ID, "owner": owner.ID, "nobody": unknownID} {
		t.Run(name, func(t *testing.T) {
			transfer(t, srv, owner, p.ID, userID).WantError(t, 409, "PROJECT_RECIPIENT_INELIGIBLE")
		})
	}
	transfer(t, srv, owner, p.ID, "somebody").WantError(t, 400, "VALIDATION_FAILED")
	for _, by := range []support.Account{viewer, both, admin} {
		transfer(t, srv, by, p.ID, both.ID).WantError(t, 403, "AUTH_FORBIDDEN")
	}
	transfer(t, srv, outsider, p.ID, both.ID).WantError(t, 404, "NOT_FOUND")
	refusals := 0
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.Action == "project.transfer" && e.Outcome == "failure" && e.Reason == "PROJECT_RECIPIENT_INELIGIBLE" {
			refusals++
		}
	}
	if refusals != 7 {
		t.Errorf("audited %d refused transfers, want 7", refusals)
	}
	if got := readProject(t, srv, owner, p.ID); got.Access.Relationship != "owner" {
		t.Errorf("access after refused transfers = %+v, want that of the owner", got.Access)
	}

	for search, want := range map[string][]string{"": {both.ID}, "BEA": {both.ID}, "example.test": {both.ID}, "anna": {}} {
		if got := recipients(t, srv, owner, p.ID, "transfer-recipients", search); !slices.Equal(got, want) {
			t.Errorf("recipients for %q = %q, want %q", search, got, want)
		}
	}
	transfer(t, srv, owner, p.ID, both.ID).Want(t, 204, nil)
}

func recoverProject(t *testing.T, srv *support.Server, by support.Account, projectID, userID string) support.Response {
	t.Helper()
	return srv.Do(t, "POST", "/api/v1/projects/"+projectID+"/recover", by.AccessToken, map[string]string{"userId": userID})
}

func TestAdministratorRecoversTheProjectOfADeletedOwner(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	c := newChatStage(t, stack, srv)
	admin, next := srv.SignIn(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer)
	leaving := srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Share(t, c.project.ID, leaving)
	transfer(t, srv, c.account, c.project.ID, leaving.ID).Want(t, 204, nil)
	c.account = leaving
	thread := c.thread(t)
	run := environment{tracker: tracker{srv: srv, account: leaving, project: c.project}, id: c.environment}.launch(t, nil)

	srv.Do(t, "DELETE", "/api/v1/users/"+leaving.ID, admin.AccessToken, nil).Want(t, 204, nil)
	orphan := readProject(t, srv, admin, c.project.ID)
	if orphan.Owner != nil || !orphan.OwnershipUnresolved || orphan.Name != c.project.Name {
		t.Errorf("project after its owner was deleted = %+v, want it unresolved", orphan)
	}
	since := support.AuditClock()
	recoverProject(t, srv, admin, c.project.ID, next.ID).Want(t, 204, nil)

	members := memberIDs(t, srv, next, c.project.ID)
	if len(members) != 2 || members[0] != next.ID || slices.Contains(members, admin.ID) {
		t.Errorf("members = %q, want the new owner and the engineer who was there", members)
	}
	if got := readProject(t, srv, admin, c.project.ID); got.Access.Relationship != "administrator" || got.OwnershipUnresolved {
		t.Errorf("project for the administrator = %+v, want it resolved and only overseen", got)
	}
	srv.Do(t, "PATCH", "/api/v1/projects/"+c.project.ID, next.AccessToken, map[string]string{"name": "Ours"}).Want(t, 200, nil)
	srv.Do(t, "GET", environmentsPath(c.project)+"/"+c.environment, next.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", c.threads()+"/"+thread.ID, next.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	var launched testRun
	srv.Do(t, "GET", testRunsPath(c.project)+"/"+run.ID, next.AccessToken, nil).Want(t, 200, &launched)
	if launched.LaunchedBy != nil && launched.LaunchedBy.ID != "" {
		t.Errorf("launched by %+v, want nobody any more", launched.LaunchedBy)
	}

	var recorded []support.AuditEvent
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.Action == "project.recover" {
			recorded = append(recorded, e)
		}
	}
	if len(recorded) != 1 || recorded[0].Actor != admin.ID || recorded[0].Target != c.project.ID || recorded[0].Details != `{"new_owner_id": "`+next.ID+`"}` {
		t.Errorf("audit trail = %+v, want the recovery", recorded)
	}
}

func TestAdministratorReplacesADeactivatedOwner(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	splitRoles(t, stack)
	owner, admin := srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	next, viewer := srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	partial := accountWith(t, srv, admin, "Anna Partial", "anna@example.test", "founder")
	invitedAdmin, outsider := srv.NewAccount(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "rights")
	srv.Share(t, p.ID, next, viewer, invitedAdmin)

	// A working owner cannot be overridden, whoever is named.
	for _, userID := range []string{next.ID, admin.ID, owner.ID} {
		recoverProject(t, srv, admin, p.ID, userID).WantError(t, 409, "PROJECT_HAS_OWNER")
	}
	deactivate(t, srv, admin, owner)
	if got := readProject(t, srv, viewer, p.ID); !got.OwnershipUnresolved || got.Owner == nil || got.Owner.ID != owner.ID {
		t.Errorf("project of a deactivated owner = %+v, want it unresolved with its owner", got)
	}
	if list := listProjects(t, srv, viewer); len(list) != 1 || !list[0].OwnershipUnresolved {
		t.Errorf("listed projects = %+v, want one that is unresolved", list)
	}
	for _, by := range []support.Account{next, viewer} {
		recoverProject(t, srv, by, p.ID, next.ID).WantError(t, 403, "AUTH_FORBIDDEN")
	}
	recoverProject(t, srv, outsider, p.ID, outsider.ID).WantError(t, 404, "NOT_FOUND")
	recoverProject(t, srv, admin, unknownID, next.ID).WantError(t, 404, "NOT_FOUND")
	for _, userID := range []string{owner.ID, viewer.ID, partial.ID, unknownID} {
		recoverProject(t, srv, admin, p.ID, userID).WantError(t, 409, "PROJECT_RECIPIENT_INELIGIBLE")
	}
	srv.Do(t, "PATCH", "/api/v1/projects/"+p.ID, admin.AccessToken, map[string]string{"name": "Mine"}).WantError(t, 403, "AUTH_FORBIDDEN")

	// An administrator among the members may recover it too.
	recoverProject(t, srv, invitedAdmin, p.ID, next.ID).Want(t, 204, nil)
	recoverProject(t, srv, admin, p.ID, invitedAdmin.ID).WantError(t, 409, "PROJECT_HAS_OWNER")

	// Reactivation does not take it back.
	srv.Do(t, "POST", "/api/v1/users/"+owner.ID+"/reactivate", admin.AccessToken, nil).Want(t, 200, nil)
	owner = srv.Login(t, owner.Email, owner.Password)
	if got := readProject(t, srv, owner, p.ID); got.Access.Relationship != "member" || got.Owner == nil || got.Owner.ID != next.ID || got.OwnershipUnresolved {
		t.Errorf("project for the reactivated former owner = %+v, want a membership", got)
	}
	members := memberIDs(t, srv, next, p.ID)
	slices.Sort(members)
	if want := slices.Sorted(slices.Values([]string{next.ID, owner.ID, viewer.ID, invitedAdmin.ID})); !slices.Equal(members, want) {
		t.Errorf("members = %q, want each once %q", members, want)
	}
}

func TestAdministratorFindsWhomToGiveAProject(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	splitRoles(t, stack)
	owner, admin := srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	p := createProject(t, srv, owner, "rights")
	member := accountWith(t, srv, admin, "Anna Member", "anna@example.test", biz.RoleQAEngineer)
	outsider := accountWith(t, srv, admin, "Bea Both", "bea@example.test", "founder", "remover")
	accountWith(t, srv, admin, "Cleo Viewer", "cleo@example.test", biz.RoleViewer)
	deactivate(t, srv, admin, accountWith(t, srv, admin, "Dora Gone", "dora@example.test", biz.RoleQAEngineer))
	srv.Share(t, p.ID, member)
	deactivate(t, srv, admin, owner)

	if got, want := recipients(t, srv, admin, p.ID, "recovery-recipients", "Example.test"), []string{member.ID, outsider.ID}; !slices.Equal(got, want) {
		t.Errorf("recipients = %q, want the eligible member and outsider %q", got, want)
	}
	lookup := "/api/v1/projects/" + p.ID + "/recovery-recipients?search="
	srv.Do(t, "GET", lookup, admin.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	srv.Do(t, "GET", lookup+"example", member.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", lookup+"example", outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	for i := range 11 {
		accountWith(t, srv, admin, "Tester", string(rune('a'+i))+"@many.test", biz.RoleQAEngineer)
	}
	if got := recipients(t, srv, admin, p.ID, "recovery-recipients", "many.test"); len(got) != 10 {
		t.Errorf("search with 11 matches returned %d, want the first 10", len(got))
	}
}

// TestTransferMeetsOtherChanges runs a transfer beside each change that it
// depends on. Either may come first, but the outcome is always one owner who can
// act, or a refused transfer, and never a failure of the server.
func TestTransferMeetsOtherChanges(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)
	type stage struct {
		project             string
		owner, next, second support.Account
	}
	for name, change := range map[string]func(*testing.T, stage) support.Response{
		"another transfer": func(t *testing.T, s stage) support.Response { return transfer(t, srv, s.owner, s.project, s.second.ID) },
		"revoking the recipient": func(t *testing.T, s stage) support.Response {
			return srv.Do(t, "DELETE", membersPath(s.project)+"/"+s.next.ID, s.owner.AccessToken, nil)
		},
		"deleting the recipient": func(t *testing.T, s stage) support.Response {
			return srv.Do(t, "DELETE", "/api/v1/users/"+s.next.ID, admin.AccessToken, nil)
		},
		"deleting the owner": func(t *testing.T, s stage) support.Response {
			return srv.Do(t, "DELETE", "/api/v1/users/"+s.owner.ID, admin.AccessToken, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			for range 5 {
				s := stage{owner: srv.NewAccount(t, biz.RoleQAEngineer), next: srv.NewAccount(t, biz.RoleQAEngineer), second: srv.NewAccount(t, biz.RoleQAEngineer)}
				s.project = createProject(t, srv, s.owner, "rights-"+uuid.NewString()[:8]).ID
				srv.Share(t, s.project, s.next, s.second)
				var given, changed support.Response
				var requests sync.WaitGroup
				requests.Go(func() { given = transfer(t, srv, s.owner, s.project, s.next.ID) })
				requests.Go(func() { changed = change(t, s) })
				requests.Wait()
				if given.Status >= 500 || changed.Status >= 500 {
					t.Fatalf("transfer = %d %s, the other change = %d %s", given.Status, given.Body, changed.Status, changed.Body)
				}
				if name == "another transfer" && (given.Status == 204) == (changed.Status == 204) {
					t.Errorf("two transfers = %d and %d, want one to succeed", given.Status, changed.Status)
				}
				var members []projectMember
				srv.Do(t, "GET", membersPath(s.project), admin.AccessToken, nil).Want(t, 200, &members)
				owners, seen := 0, map[string]bool{}
				for _, m := range members {
					if m.Owner {
						owners++
					}
					if seen[m.User.ID] {
						t.Errorf("members = %+v, want everybody once", members)
					}
					seen[m.User.ID] = true
				}
				// Only the deletion of the owner at that time leaves none.
				if p := readProject(t, srv, admin, s.project); owners != 1 && p.Owner != nil || owners > 1 {
					t.Errorf("project %+v has %d owners", p, owners)
				}
				if name == "revoking the recipient" && given.Status == 204 && changed.Status == 204 {
					t.Error("the recipient was revoked and became the owner")
				}
			}
		})
	}
}

// TestOwnershipWaitsForAccountChanges changes an account while a transfer or a
// recovery that depends on it is under way. The request has to go by the change.
func TestOwnershipWaitsForAccountChanges(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	splitRoles(t, stack)
	admin := srv.SignIn(t, biz.RoleAdmin)
	members := projectv1.NewProjectMemberServiceClient(srv.GRPC)
	const recipient, owner = "recipient", "owner"
	for _, test := range []struct {
		name, change, of string // The change is to the account of owner or recipient.
		recovery         bool
		want             string
	}{
		{"transfer to a deactivated user", "UPDATE users SET deactivated_at = now() WHERE id = $1", recipient, false, "PROJECT_RECIPIENT_INELIGIBLE"},
		{"transfer to a user whose role loses a grant", `WITH changed AS (SELECT roles.id FROM roles JOIN user_roles ON role_id = roles.id
			WHERE user_id = $1 AND name = 'remover' FOR UPDATE OF roles)
			DELETE FROM role_permissions USING changed WHERE role_id = changed.id AND permission = 'projects:delete'`, recipient, false, "PROJECT_RECIPIENT_INELIGIBLE"},
		{"transfer by a deleted user", "DELETE FROM users WHERE id = $1", owner, false, "AUTH_FORBIDDEN"},
		{"recovery from a reactivated user", "UPDATE users SET deactivated_at = NULL WHERE id = $1", owner, true, "PROJECT_HAS_OWNER"},
		{"recovery from a deleted user", "DELETE FROM users WHERE id = $1", owner, true, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			stack.State.ReplaceGrants(t, "remover", "projects:read", "projects:delete")
			from := srv.NewAccount(t, biz.RoleQAEngineer)
			to := accountWith(t, srv, admin, "Bea Both", uuid.NewString()+"@example.test", "founder", "remover")
			p := createProject(t, srv, from, "rights-"+uuid.NewString()[:8])
			srv.Share(t, p.ID, to)
			by, changed := from, to
			if test.of == owner {
				changed = from
			}
			if test.recovery {
				by = admin
				deactivate(t, srv, admin, from)
			}
			ctx, answer := support.Bearer(t.Context(), by.AccessToken), make(chan error, 1)
			stack.State.During(t, func() {
				var err error
				if test.recovery {
					_, err = members.RecoverProject(ctx, &projectv1.RecoverProjectRequest{ProjectId: p.ID, UserId: to.ID})
				} else {
					_, err = members.TransferProject(ctx, &projectv1.TransferProjectRequest{ProjectId: p.ID, UserId: to.ID})
				}
				answer <- err
			}, test.change, changed.ID)
			reason := ""
			for _, detail := range status.Convert(<-answer).Details() {
				if info, ok := detail.(*errdetails.ErrorInfo); ok {
					reason = info.Reason
				}
			}
			if reason != test.want {
				t.Errorf("reason = %q, want %q", reason, test.want)
			}
			if got := readProject(t, srv, admin, p.ID); (got.Owner != nil && got.Owner.ID == to.ID) != (test.want == "") {
				t.Errorf("project = %+v, want it given: %t", got, test.want == "")
			}
		})
	}
}

func TestConcurrentRecoveriesGiveTheProjectOnce(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "rights")
	candidates := []support.Account{srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)}
	deactivate(t, srv, admin, owner)
	answers := make([]support.Response, len(candidates))
	var requests sync.WaitGroup
	for i, candidate := range candidates {
		requests.Go(func() { answers[i] = recoverProject(t, srv, admin, p.ID, candidate.ID) })
	}
	requests.Wait()
	given := slices.IndexFunc(answers, func(r support.Response) bool { return r.Status == 204 })
	if given < 0 {
		t.Fatalf("recoveries = %+v, want one to succeed", answers)
	}
	for i, answer := range answers {
		if i != given {
			answer.WantError(t, 409, "PROJECT_HAS_OWNER")
		}
	}
	wantOwner(t, srv, p.ID, candidates[given], owner)
}
