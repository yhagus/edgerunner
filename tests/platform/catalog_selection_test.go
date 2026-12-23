package platform_test

import (
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

const catalogServersPath = agentProfilePath + "/catalog-servers"

// parameterValue sets a parameter of a catalog server, or clears it when
// Value is nil.
type parameterValue struct {
	Name  string  `json:"name"`
	Value *string `json:"value,omitempty"`
}

func enter(name, value string) parameterValue { return parameterValue{name, &value} }

// selectServer changes a user's selection of a catalog entry and requires
// that the response reveals none of the secrets.
func selectServer(t *testing.T, srv *support.Server, user support.Account, entryID string, change map[string]any, secrets ...string) catalogServer {
	t.Helper()
	res := srv.Do(t, "PATCH", catalogServersPath+"/"+entryID, user.AccessToken, change)
	var server catalogServer
	res.Want(t, 200, &server)
	requireHidden(t, res, secrets...)
	return server
}

// values lists the parameters of s as name=value, with ? for one that has a
// value the API does not show.
func (s catalogServer) values() []string {
	var out []string
	for _, p := range s.Parameters {
		value := p.Value
		if p.HasValue && value == "" {
			value = "?"
		}
		out = append(out, p.Name+"="+value)
	}
	return out
}

func TestCatalogSelections(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	colleague := srv.NewAccount(t, biz.RoleQAEngineer)
	const token = "catalog-secret-value"
	stack.KeepSecret(token)

	entry := createEntry(t, srv, admin, issueTracker("issue-tracker"))
	disabled := issueTracker("retired")
	disabled["enabled"] = false
	retired := createEntry(t, srv, admin, disabled)

	offered := readProfile(t, srv, owner).CatalogServers
	if len(offered) != 1 || offered[0].ID != entry.ID || !offered[0].Available || offered[0].Enabled ||
		!slices.Equal(offered[0].values(), []string{"API_TOKEN=", "SITE="}) || offered[0].Parameters[1].DefaultValue != "https://issues.example.com" {
		t.Errorf("offered servers = %+v, want the enabled entry without values", offered)
	}

	// Entries start only with every required value.
	path := catalogServersPath + "/" + entry.ID
	wantViolation(t, srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"enabled": true}), "parameters")
	got := selectServer(t, srv, owner, entry.ID, map[string]any{"parameters": []parameterValue{enter("API_TOKEN", token)}}, token)
	if got.Enabled || len(got.MissingParameters) != 0 || !slices.Equal(got.values(), []string{"API_TOKEN=?", "SITE="}) {
		t.Errorf("selection before opting in = %+v", got)
	}
	got = selectServer(t, srv, owner, entry.ID, map[string]any{"enabled": true, "parameters": []parameterValue{enter("SITE", "https://qa.example.com")}}, token)
	if want := []string{"API_TOKEN=?", "SITE=https://qa.example.com"}; !got.Enabled || !slices.Equal(got.values(), want) {
		t.Errorf("selection = %+v, want values %q", got, want)
	}
	res := srv.Do(t, "GET", agentProfilePath, owner.AccessToken, nil)
	requireHidden(t, res, token)
	var profile agentProfile
	if res.Want(t, 200, &profile); len(profile.CatalogServers) != 1 || !profile.CatalogServers[0].Enabled {
		t.Errorf("profile lists %+v", profile.CatalogServers)
	}
	if theirs := readProfile(t, srv, colleague).CatalogServers; len(theirs) != 1 || theirs[0].Enabled || !slices.Equal(theirs[0].values(), []string{"API_TOKEN=", "SITE="}) {
		t.Errorf("a colleague sees %+v, want no selection", theirs)
	}

	for name, change := range map[string]map[string]any{
		"unknown parameter":                    {"parameters": []parameterValue{enter("PATH", "/tmp")}},
		"repeated parameter":                   {"parameters": []parameterValue{enter("SITE", "a"), enter("SITE", "b")}},
		"empty value":                          {"parameters": []parameterValue{enter("SITE", "")}},
		"NUL":                                  {"parameters": []parameterValue{enter("SITE", "a\x00b")}},
		"value the agent runtime would expand": {"parameters": []parameterValue{enter("API_TOKEN", token+"${ANTHROPIC_AUTH_TOKEN}")}},
		"required value removed":               {"parameters": []parameterValue{{Name: "API_TOKEN"}}},
	} {
		t.Run(name, func(t *testing.T) {
			wantViolation(t, srv.Do(t, "PATCH", path, owner.AccessToken, change), "parameters", token)
		})
	}
	got = selectServer(t, srv, owner, entry.ID, map[string]any{"enabled": false, "parameters": []parameterValue{{Name: "API_TOKEN"}, {Name: "SITE"}}})
	if got.Enabled || !slices.Equal(got.values(), []string{"API_TOKEN=", "SITE="}) || !slices.Equal(got.MissingParameters, []string{"API_TOKEN"}) {
		t.Errorf("selection without values = %+v", got)
	}

	// Nobody opts in to a disabled entry, and none is created on the way.
	for _, change := range []map[string]any{{"enabled": true, "parameters": []parameterValue{enter("API_TOKEN", token)}}, {}} {
		srv.Do(t, "PATCH", catalogServersPath+"/"+retired.ID, owner.AccessToken, change).WantError(t, 409, "MCP_CATALOG_ENTRY_DISABLED")
	}
	srv.Do(t, "PATCH", catalogServersPath+"/"+rowID, owner.AccessToken, map[string]any{"enabled": true}).WantError(t, 404, "NOT_FOUND")

	srv.Do(t, "DELETE", path, colleague.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", path, owner.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "DELETE", path, owner.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// An entry added under the name of a user's own server is not theirs to
	// enable until they rename that server.
	remote := createRemote(t, srv, owner, remoteInput(stack, "later-entry", token))
	later := createEntry(t, srv, admin, issueTracker("later-entry"))
	srv.Do(t, "PATCH", catalogServersPath+"/"+later.ID, owner.AccessToken, "{}").WantError(t, 409, "MCP_SERVER_NAME_TAKEN")
	srv.Do(t, "PATCH", remoteServersPath+"/"+remote.ID, owner.AccessToken, map[string]any{"enabled": false}).Want(t, 200, nil)
	srv.Do(t, "PATCH", remoteServersPath+"/"+remote.ID, owner.AccessToken, map[string]any{"name": "my-issues"}).Want(t, 200, nil)
	selectServer(t, srv, owner, later.ID, map[string]any{"enabled": true, "parameters": []parameterValue{enter("API_TOKEN", token)}}, token)
}

// TestCatalogSelectionsFollowTheirEntry covers what a user's selection does
// when an administrator changes the entry under it.
func TestCatalogSelectionsFollowTheirEntry(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	const token = "following-secret-value"
	stack.KeepSecret(token)
	entry := createEntry(t, srv, admin, issueTracker("issue-tracker"))
	path := mcpCatalog + "/" + entry.ID
	selectServer(t, srv, owner, entry.ID, map[string]any{"enabled": true, "parameters": []parameterValue{enter("API_TOKEN", token), enter("SITE", "https://qa.example.com")}}, token)

	// edit changes the entry and returns what its user sees then.
	edit := func(change map[string]any) catalogServer {
		t.Helper()
		srv.Do(t, "PATCH", path, admin.AccessToken, change).Want(t, 200, nil)
		res := srv.Do(t, "GET", agentProfilePath, owner.AccessToken, nil)
		requireHidden(t, res, token)
		var profile agentProfile
		res.Want(t, 200, &profile)
		if len(profile.CatalogServers) != 1 {
			t.Fatalf("catalog servers = %+v, want the selected one", profile.CatalogServers)
		}
		return profile.CatalogServers[0]
	}

	if got := edit(map[string]any{"enabled": false}); got.Available || !got.Enabled {
		t.Errorf("selection of a disabled entry = %+v, want it kept but unavailable", got)
	}
	// It can still be switched off, but not on again.
	selectServer(t, srv, owner, entry.ID, map[string]any{"enabled": false}, token)
	srv.Do(t, "PATCH", catalogServersPath+"/"+entry.ID, owner.AccessToken, map[string]any{"enabled": true}).WantError(t, 409, "MCP_CATALOG_ENTRY_DISABLED")
	edit(map[string]any{"enabled": true})
	selectServer(t, srv, owner, entry.ID, map[string]any{"enabled": true}, token)

	// A secret stays hidden when its parameter becomes public, and a public
	// value when its parameter becomes secret.
	swapped := []mcpParameter{{Name: "API_TOKEN", Required: true}, {Name: "SITE", Secret: true}}
	if got := edit(map[string]any{"parameters": swapped}); !slices.Equal(got.values(), []string{"API_TOKEN=?", "SITE=?"}) {
		t.Errorf("values after swapping secrecy = %q", got.values())
	}
	required := []mcpParameter{{Name: "API_TOKEN", Secret: true, Required: true}, {Name: "PROJECT", Required: true}}
	if got := edit(map[string]any{"parameters": required}); !got.Enabled || !slices.Equal(got.values(), []string{"API_TOKEN=?", "PROJECT="}) ||
		!slices.Equal(got.MissingParameters, []string{"PROJECT"}) {
		t.Errorf("selection with a new required parameter = %+v", got)
	}
	got := selectServer(t, srv, owner, entry.ID, map[string]any{"parameters": []parameterValue{enter("PROJECT", "QA")}}, token)
	if len(got.MissingParameters) != 0 {
		t.Errorf("selection after filling it in = %+v", got)
	}
	// Saving dropped the value of the removed parameter for good.
	if got := edit(map[string]any{"parameters": []mcpParameter{{Name: "SITE"}, {Name: "API_TOKEN", Secret: true}}}); !slices.Equal(got.values(), []string{"SITE=", "API_TOKEN=?"}) {
		t.Errorf("values after a parameter came back = %q", got.values())
	}

	srv.Do(t, "DELETE", path, admin.AccessToken, nil).Want(t, 204, nil)
	if left := readProfile(t, srv, owner).CatalogServers; len(left) != 0 {
		t.Errorf("catalog servers after deletion = %+v", left)
	}
	// The same name later is another entry that knows nothing of the first.
	createEntry(t, srv, admin, issueTracker("issue-tracker"))
	if again := readProfile(t, srv, owner).CatalogServers; len(again) != 1 || again[0].Enabled || !slices.Equal(again[0].values(), []string{"API_TOKEN=", "SITE="}) {
		t.Errorf("new entry of the same name = %+v, want no selection", again)
	}
}
