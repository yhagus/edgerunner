package platform_test

import (
	"bytes"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agentprofilev1 "edgerunner/api/agentprofile/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// newAgentResolver returns the use case a chat turn reads the user's Agent
// Profile with, on the stack's database and encryption key.
func newAgentResolver(t *testing.T, stack *support.Stack) biz.AgentProfileUsecase {
	t.Helper()
	credentials := newResolver(t, stack)
	return biz.AgentProfileUsecase{Repo: credentials.Repo.(biz.AgentProfileRepo), Secrets: credentials.Secrets}
}

// revealed is a resolved Agent Profile with its secrets in clear text, for
// comparison.
type revealed struct {
	Instructions           string
	Skills                 []biz.ResolvedSkill
	Remote, Catalog        []string
	RemoteHeaders, Environ map[string]string
}

func reveal(p biz.ResolvedAgentProfile) revealed {
	out := revealed{Instructions: p.Instructions, Skills: p.Skills, RemoteHeaders: map[string]string{}, Environ: map[string]string{}}
	for _, r := range p.RemoteServers {
		out.Remote = append(out.Remote, r.Name+" "+string(r.Transport)+" "+r.URL)
		for name, value := range r.Headers {
			out.RemoteHeaders[r.Name+" "+name] = value.Reveal()
		}
	}
	for _, c := range p.CatalogServers {
		out.Catalog = append(out.Catalog, c.Name+" "+c.Command)
		for name, value := range c.Environment {
			out.Environ[c.Name+" "+name] = value.Reveal()
		}
	}
	return out
}

// fillProfile gives user instructions, a Skill, a Remote MCP server and a
// selection of the entry, with token in every secret.
func fillProfile(t *testing.T, stack *support.Stack, srv *support.Server, user support.Account, entryID, token string) {
	t.Helper()
	srv.Do(t, "PATCH", agentProfilePath, user.AccessToken, map[string]any{"instructions": "Be brief."}).Want(t, 200, nil)
	createSkill(t, srv, user, "triage", triageSkill)
	createRemote(t, srv, user, remoteInput(stack, "issues", token))
	selectServer(t, srv, user, entryID, map[string]any{"enabled": true, "parameters": []parameterValue{enter("API_TOKEN", token)}}, token)
}

func TestResolveAgentProfile(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	colleague, leaver := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	profiles := newAgentResolver(t, stack)
	const token, other = "resolve-owner-value", "resolve-colleague-value"
	entry := createEntry(t, srv, admin, issueTracker("issue-tracker"))
	fillProfile(t, stack, srv, owner, entry.ID, token)
	fillProfile(t, stack, srv, colleague, entry.ID, other)

	// What the owner switched off does not take part.
	off := createSkill(t, srv, owner, "off", "Unused")
	srv.Do(t, "PATCH", skillsPath+"/"+off.ID, owner.AccessToken, map[string]any{"enabled": false}).Want(t, 200, nil)
	unused := remoteInput(stack, "off", token)
	unused["enabled"] = false
	createRemote(t, srv, owner, unused)
	second := createEntry(t, srv, admin, issueTracker("second"))
	selectServer(t, srv, owner, second.ID, map[string]any{"parameters": []parameterValue{enter("API_TOKEN", token)}}, token)

	resolve := func(user support.Account) revealed {
		t.Helper()
		resolved, err := profiles.Resolve(t.Context(), user.ID)
		if err != nil {
			t.Fatalf("Resolve: %v", err)
		}
		return reveal(resolved)
	}
	want := func(token string) revealed {
		return revealed{
			Instructions:  "Be brief.",
			Skills:        []biz.ResolvedSkill{{Name: "triage", Content: triageSkill}},
			Remote:        []string{"issues http https://mcp.example.com/tenant/"},
			RemoteHeaders: map[string]string{"issues Authorization": "Bearer " + token, "issues X-Workspace": "qa"},
			Catalog:       []string{"issue-tracker issue-tracker-mcp"},
			Environ:       map[string]string{"issue-tracker MCP_PARAM_API_TOKEN": token, "issue-tracker MCP_PARAM_SITE": "https://issues.example.com"},
		}
	}
	if got := resolve(owner); !reflect.DeepEqual(got, want(token)) {
		t.Errorf("owner's profile = %+v, want %+v", got, want(token))
	}
	if got := resolve(colleague); !reflect.DeepEqual(got, want(other)) {
		t.Errorf("colleague's profile = %+v, want %+v", got, want(other))
	}
	nothing := revealed{RemoteHeaders: map[string]string{}, Environ: map[string]string{}}
	if got := resolve(admin); !reflect.DeepEqual(got, nothing) {
		t.Errorf("profile nobody filled = %+v, want an empty one", got)
	}

	selectServer(t, srv, owner, entry.ID, map[string]any{"parameters": []parameterValue{enter("SITE", "https://qa.example.com")}}, token)
	if got := resolve(owner).Environ["issue-tracker MCP_PARAM_SITE"]; got != "https://qa.example.com" {
		t.Errorf("parameter with a value and a default = %q, want the value", got)
	}

	// The server waits for new required values and for its entry.
	path := mcpCatalog + "/" + entry.ID
	project := mcpParameter{Name: "PROJECT", Required: true}
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{"parameters": []mcpParameter{project}}).Want(t, 200, nil)
	if got := resolve(owner).Catalog; len(got) != 0 {
		t.Errorf("catalog servers without a required value = %q, want none", got)
	}
	project.DefaultValue = "QA"
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{"parameters": []mcpParameter{project}}).Want(t, 200, nil)
	if got := resolve(owner).Environ; !reflect.DeepEqual(got, map[string]string{"issue-tracker MCP_PARAM_PROJECT": "QA"}) {
		t.Errorf("parameters = %q, want only what the entry still has", got)
	}
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{"enabled": false}).Want(t, 200, nil)
	if got := resolve(owner).Catalog; len(got) != 0 {
		t.Errorf("catalog servers of a disabled entry = %q, want none", got)
	}

	srv.Do(t, "POST", "/api/v1/users/"+leaver.ID+"/deactivate", admin.AccessToken, "{}").Want(t, 200, nil)
	if _, err := profiles.Resolve(t.Context(), leaver.ID); !errors.Is(err, biz.AccountDeactivated) {
		t.Errorf("Resolve for a deactivated user = %v, want AccountDeactivated", err)
	}
	// A user who lost the permission prompts without what they stored.
	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, "chat_threads:prompt")
	if got := resolve(owner); !reflect.DeepEqual(got, nothing) {
		t.Errorf("profile without agent_profiles:read = %+v, want an empty one", got)
	}
}

// TestAgentProfilesBelongToOneUser requires that a part of someone's profile
// answers everyone else exactly as one that does not exist.
func TestAgentProfilesBelongToOneUser(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	colleague, viewer := srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	const token = "isolated-secret-value"
	entry := createEntry(t, srv, admin, issueTracker("issue-tracker"))
	fillProfile(t, stack, srv, owner, entry.ID, token)
	before := readProfile(t, srv, owner)

	for _, user := range []support.Account{admin, colleague} {
		if got := readProfile(t, srv, user); got.Instructions != "" || len(got.Skills)+len(got.RemoteMCPServers) != 0 || got.CatalogServers[0].Enabled {
			t.Errorf("%s reads %+v, want an empty profile", user.Email, got)
		}
		for _, target := range []struct{ method, path, id string }{
			{"GET", skillsPath, before.Skills[0].ID},
			{"PATCH", skillsPath, before.Skills[0].ID},
			{"DELETE", skillsPath, before.Skills[0].ID},
			{"PATCH", remoteServersPath, before.RemoteMCPServers[0].ID},
			{"DELETE", remoteServersPath, before.RemoteMCPServers[0].ID},
			{"DELETE", catalogServersPath, entry.ID},
		} {
			got := srv.Do(t, target.method, target.path+"/"+target.id, user.AccessToken, nil)
			got.WantError(t, 404, "NOT_FOUND")
			if absent := srv.Do(t, target.method, target.path+"/"+rowID, user.AccessToken, nil); !bytes.Equal(got.Body, absent.Body) {
				t.Errorf("%s %s = %s, a missing one gives %s", target.method, target.path, got.Body, absent.Body)
			}
		}
	}
	srv.Do(t, "GET", agentProfilePath, viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", agentProfilePath, viewer.AccessToken, map[string]any{"instructions": "x"}).WantError(t, 403, "AUTH_FORBIDDEN")

	// The gRPC transport applies the same ownership.
	client := agentprofilev1.NewAgentProfileServiceClient(srv.GRPC)
	_, err := client.DeleteSkill(support.Bearer(t.Context(), admin.AccessToken), &agentprofilev1.DeleteSkillRequest{Id: before.Skills[0].ID})
	if status.Code(err) != codes.NotFound {
		t.Errorf("DeleteSkill RPC as administrator = %v, want NotFound", err)
	}
	if after := readProfile(t, srv, owner); !reflect.DeepEqual(after, before) {
		t.Errorf("owner's profile = %+v, want %+v untouched", after, before)
	}

	srv.Do(t, "DELETE", "/api/v1/users/"+owner.ID, admin.AccessToken, nil).Want(t, 204, nil)
	if left, err := newAgentResolver(t, stack).Repo.AgentProfile(t.Context(), owner.ID); err != nil || left.Instructions != "" || len(left.Skills)+len(left.RemoteServers)+len(left.Selections) != 0 {
		t.Errorf("profile of a deleted user = %+v, %v, want an empty one", left, err)
	}
}

// TestAgentProfileSecrets requires that secrets are unreadable in the
// database, bound to their row and hard to print by accident.
func TestAgentProfileSecrets(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	colleague := srv.NewAccount(t, biz.RoleQAEngineer)
	const token = "agent-at-rest-value"
	entry := createEntry(t, srv, admin, issueTracker("issue-tracker"))
	fillProfile(t, stack, srv, owner, entry.ID, token)
	fillProfile(t, stack, srv, colleague, entry.ID, "agent-other-value")
	profiles := newAgentResolver(t, stack)

	resolved, err := profiles.Resolve(t.Context(), owner.ID)
	if err != nil || reveal(resolved).Environ["issue-tracker MCP_PARAM_API_TOKEN"] != token {
		t.Fatalf("Resolve = %+v, %v", resolved, err)
	}
	var out bytes.Buffer
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
		fmt.Fprintf(&out, verb+"\n", resolved)
	}
	slog.New(slog.NewTextHandler(&out, nil)).Info("resolved", "profile", resolved)
	slog.New(slog.NewJSONHandler(&out, nil)).Info("resolved", "profile", resolved)
	if printed := out.String(); strings.Contains(printed, token) || strings.Contains(printed, fmt.Sprintf("%x", token)) {
		t.Errorf("printed a secret: %s", printed)
	}
	if encoded, err := json.Marshal(resolved); err == nil {
		t.Errorf("json.Marshal = %s, want an error", encoded)
	}
	if err := gob.NewEncoder(&out).Encode(resolved); err == nil {
		t.Error("gob encoded the resolved profile, want an error")
	}

	db := stack.OpenDB(t)
	for table, column := range map[string]string{"remote_mcp_servers": "headers", "catalog_mcp_selections": "parameters"} {
		var readable bool
		if err := db.QueryRowContext(t.Context(), `SELECT bool_or(position($1::bytea IN `+column+`) > 0 OR position($2 IN `+table+`::text) > 0) FROM `+table, []byte(token), token).Scan(&readable); err != nil {
			t.Fatal(err)
		}
		if readable {
			t.Errorf("%s holds a secret in clear text", table)
		}
		if _, err := db.ExecContext(t.Context(), `UPDATE `+table+` SET `+column+` = (SELECT `+column+` FROM `+table+` WHERE user_id = $1) WHERE user_id = $2`, owner.ID, colleague.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := profiles.Resolve(t.Context(), colleague.ID); err == nil {
			t.Errorf("%s: values copied from another user's row were accepted", table)
		}
		// Leave the colleague only the other table to fail on.
		if _, err := db.ExecContext(t.Context(), `DELETE FROM `+table+` WHERE user_id = $1`, colleague.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAgentProfileAudit(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	since := support.AuditClock()
	const token, urlSecret, prose = "agent-audit-value", "path-audit-value", "confidential-prose"
	stack.KeepSecret(urlSecret, prose)

	entry := createEntry(t, srv, admin, issueTracker("issue-tracker"))
	srv.Do(t, "PATCH", mcpCatalog+"/"+entry.ID, admin.AccessToken, map[string]any{"enabled": true, "parameters": issueTracker("")["parameters"]}).Want(t, 200, nil)
	srv.Do(t, "PATCH", agentProfilePath, owner.AccessToken, map[string]any{"instructions": prose}).Want(t, 200, nil)
	triage := createSkill(t, srv, owner, "triage", prose)
	refused := "---\n" + prose + ": 1\n---\n"
	srv.Do(t, "PATCH", skillsPath+"/"+triage.ID, owner.AccessToken, map[string]any{"content": refused}).WantError(t, 400, "VALIDATION_FAILED")
	srv.Do(t, "DELETE", skillsPath+"/"+triage.ID, owner.AccessToken, nil).Want(t, 204, nil)
	input := remoteInput(stack, "issues", token)
	input["url"] = "https://mcp.example.com/s/" + urlSecret
	remote := createRemote(t, srv, owner, input)
	srv.Do(t, "PATCH", remoteServersPath+"/"+remote.ID, owner.AccessToken, map[string]any{"url": "https://new.example.com"}).WantError(t, 400, "VALIDATION_FAILED")
	srv.Do(t, "PATCH", remoteServersPath+"/"+remote.ID, owner.AccessToken, map[string]any{"url": "https://new.example.com", "headers": []mcpHeader{{"X-Key", token}}}).Want(t, 200, nil)
	srv.Do(t, "DELETE", remoteServersPath+"/"+remote.ID, owner.AccessToken, nil).Want(t, 204, nil)
	selectServer(t, srv, owner, entry.ID, map[string]any{"enabled": true, "parameters": []parameterValue{enter("API_TOKEN", token)}}, token)
	srv.Do(t, "PATCH", catalogServersPath+"/"+entry.ID, owner.AccessToken, map[string]any{"parameters": []parameterValue{enter(token, "x")}}).WantError(t, 400, "VALIDATION_FAILED")
	srv.Do(t, "DELETE", catalogServersPath+"/"+entry.ID, owner.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "DELETE", mcpCatalog+"/"+entry.ID, admin.AccessToken, nil).Want(t, 204, nil)

	type event struct{ action, outcome, reason, actor, targetType, target, details string }
	want := []event{
		{"mcp_catalog_entry.create", "success", "", admin.ID, "mcp_catalog_entry", entry.ID, `{"name": "issue-tracker", "command": "issue-tracker-mcp", "parameters": ["API_TOKEN", "SITE"], "enabled": true}`},
		{"mcp_catalog_entry.update", "success", "", admin.ID, "mcp_catalog_entry", entry.ID, `{"changed": ["parameters", "enabled"], "parameters": ["API_TOKEN", "SITE"], "enabled": true}`},
		{"agent_profile.update", "success", "", owner.ID, "agent_profile", owner.ID, `{"changed": ["instructions"]}`},
		{"skill.create", "success", "", owner.ID, "skill", triage.ID, `{"name": "triage"}`},
		{"skill.update", "failure", "SKILL_CONTENT_INVALID", owner.ID, "skill", triage.ID, `{"changed": ["content"]}`},
		{"skill.delete", "success", "", owner.ID, "skill", triage.ID, `{}`},
		{"remote_mcp_server.create", "success", "", owner.ID, "remote_mcp_server", remote.ID, `{"name": "issues", "host": "mcp.example.com", "header_names": ["Authorization", "X-Workspace"]}`},
		{"remote_mcp_server.update", "failure", "REMOTE_MCP_SERVER_HEADERS_REQUIRED", owner.ID, "remote_mcp_server", remote.ID, `{"changed": ["url"]}`},
		{"remote_mcp_server.update", "success", "", owner.ID, "remote_mcp_server", remote.ID, `{"changed": ["url", "headers"], "name": "issues", "host": "new.example.com", "header_names": ["X-Key"]}`},
		{"remote_mcp_server.delete", "success", "", owner.ID, "remote_mcp_server", remote.ID, `{}`},
		{"mcp_selection.update", "success", "", owner.ID, "mcp_catalog_entry", entry.ID, `{"enabled": true, "parameters": ["API_TOKEN"]}`},
		{"mcp_selection.update", "failure", "MCP_PARAMETERS_INVALID", owner.ID, "mcp_catalog_entry", entry.ID, `{}`},
		{"mcp_selection.delete", "success", "", owner.ID, "mcp_catalog_entry", entry.ID, `{}`},
		{"mcp_catalog_entry.delete", "success", "", admin.ID, "mcp_catalog_entry", entry.ID, `{}`},
	}
	var got []event
	for _, e := range stack.State.AuditEvents(t, since) {
		for _, secret := range []string{token, urlSecret, prose} {
			if strings.Contains(fmt.Sprintf("%+v", e), secret) {
				t.Errorf("audit event repeats %q: %+v", secret, e)
			}
		}
		if !strings.HasPrefix(e.Action, "auth.") && !strings.HasPrefix(e.Action, "user.") {
			got = append(got, event{e.Action, e.Outcome, e.Reason, e.Actor, e.TargetType, e.Target, e.Details})
		}
	}
	if len(got) != len(want) {
		t.Fatalf("audit events = %+v, want %+v", got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if !sameJSON(t, g.details, w.details) {
			t.Errorf("%s details = %s, want %s", w.action, g.details, w.details)
		}
		if g.details, w.details = "", ""; g != w {
			t.Errorf("audit event %d = %+v, want %+v", i, g, w)
		}
	}
}
