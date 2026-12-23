package platform_test

import (
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

const (
	agentProfilePath = "/api/v1/agent-profile"
	skillsPath       = agentProfilePath + "/skills"
)

// agentProfile is an Agent Profile as the API returns it.
type agentProfile struct {
	Instructions     string
	Skills           []skill
	RemoteMCPServers []remoteServer
	CatalogServers   []catalogServer
}

// skill is a Skill as the API returns it, without content inside a profile.
type skill struct {
	ID, Name, Content    string
	Enabled              bool
	CreatedAt, UpdatedAt string
}

// remoteServer is a Remote MCP server as the API returns it.
type remoteServer struct {
	ID, Name, Transport, URL string
	HeaderNames              []string
	Enabled                  bool
	CreatedAt, UpdatedAt     string
}

// catalogServer is a catalog entry with a user's choice, as the API returns it.
type catalogServer struct {
	ID, Name, Description string
	Available, Enabled    bool
	Parameters            []struct {
		mcpParameter
		HasValue bool
		Value    string
	}
	MissingParameters []string
}

func readProfile(t *testing.T, srv *support.Server, user support.Account) agentProfile {
	t.Helper()
	var profile agentProfile
	srv.Do(t, "GET", agentProfilePath, user.AccessToken, nil).Want(t, 200, &profile)
	return profile
}

func createSkill(t *testing.T, srv *support.Server, user support.Account, name, content string) skill {
	t.Helper()
	var created skill
	srv.Do(t, "POST", skillsPath, user.AccessToken, map[string]any{"name": name, "content": content}).Want(t, 201, &created)
	return created
}

const triageSkill = `---
name: triage
description: "Sorts failures: flaky or real"
argument-hint: [run-id]
---

# Triage

Read the report first.
`

func TestAgentProfileInstructions(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, colleague := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)

	if empty := readProfile(t, srv, owner); empty.Instructions != "" || len(empty.Skills)+len(empty.RemoteMCPServers)+len(empty.CatalogServers) != 0 {
		t.Errorf("profile before any change = %+v, want an empty one", empty)
	}
	const instructions = "  Prefer API checks.\n\n- Answer in English\n"
	var saved agentProfile
	srv.Do(t, "PATCH", agentProfilePath, owner.AccessToken, map[string]any{"instructions": instructions}).Want(t, 200, &saved)
	if saved.Instructions != instructions || readProfile(t, srv, owner).Instructions != instructions {
		t.Errorf("instructions = %q, want %q", saved.Instructions, instructions)
	}
	if got := readProfile(t, srv, colleague).Instructions; got != "" {
		t.Errorf("a colleague reads the instructions %q", got)
	}
	srv.Do(t, "PATCH", agentProfilePath, owner.AccessToken, "{}").Want(t, 200, &saved)
	if saved.Instructions != instructions {
		t.Errorf("an empty change left %q", saved.Instructions)
	}
	for _, tooMuch := range []string{strings.Repeat("a", 16<<10+1), "a\x00b"} {
		wantViolation(t, srv.Do(t, "PATCH", agentProfilePath, owner.AccessToken, map[string]any{"instructions": tooMuch}), "instructions")
	}
	srv.Do(t, "PATCH", agentProfilePath, owner.AccessToken, map[string]any{"instructions": ""}).Want(t, 200, &saved)
	if saved.Instructions != "" {
		t.Errorf("cleared instructions = %q", saved.Instructions)
	}
}

func TestSkills(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)

	triage := createSkill(t, srv, owner, "triage", triageSkill)
	if triage.ID == "" || triage.Name != "triage" || triage.Content != triageSkill || !triage.Enabled {
		t.Errorf("created skill = %+v", triage)
	}
	plain := createSkill(t, srv, owner, "a11y", "Check contrast.\n\n---\nhooks: this is prose, after the first line\n")
	srv.Do(t, "POST", skillsPath, owner.AccessToken, map[string]any{"name": "triage", "content": "Another"}).WantError(t, 409, "SKILL_NAME_TAKEN")

	path := skillsPath + "/" + triage.ID
	var read skill
	srv.Do(t, "GET", path, owner.AccessToken, nil).Want(t, 200, &read)
	if read != triage {
		t.Errorf("read skill = %+v, want %+v", read, triage)
	}
	summaries := []skill{plain, triage}
	for i := range summaries {
		summaries[i].Content = ""
	}
	if listed := readProfile(t, srv, owner).Skills; !slices.Equal(listed, summaries) {
		t.Errorf("profile lists %+v, want %+v", listed, summaries)
	}

	var updated skill
	srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"enabled": false}).Want(t, 200, &updated)
	if updated.Enabled || updated.Content != triageSkill || updated.CreatedAt != triage.CreatedAt || updated.UpdatedAt == triage.UpdatedAt {
		t.Errorf("disabled skill = %+v, was %+v", updated, triage)
	}
	srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"name": "a11y", "content": "Taken"}).WantError(t, 409, "SKILL_NAME_TAKEN")
	srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"name": "sorting", "content": "Sort."}).Want(t, 200, &updated)
	if updated.Name != "sorting" || updated.Content != "Sort." || updated.Enabled {
		t.Errorf("renamed skill = %+v", updated)
	}

	srv.Do(t, "DELETE", path, owner.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "DELETE", path, owner.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", path, owner.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	if left := readProfile(t, srv, owner).Skills; len(left) != 1 || left[0].ID != plain.ID {
		t.Errorf("skills after deletion = %+v", left)
	}
}

// TestInvalidSkills covers names that would leave the Skill's folder and
// frontmatter that would give the agent more rights.
func TestInvalidSkills(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)

	front := func(fields string) string { return "---\n" + fields + "\n---\n\nBody\n" }
	for _, tc := range []struct {
		name, field string
		value       string
		mentions    []string
	}{
		{"no name", "name", "", nil},
		{"parent directory", "name", "..", nil},
		{"path", "name", "../../settings", nil},
		{"upper case", "name", "Triage", nil},
		{"long name", "name", strings.Repeat("a", 65), nil},

		{"no content", "content", "", nil},
		{"too large", "content", strings.Repeat("a", 64<<10+1), nil},
		{"NUL", "content", "a\x00b", nil},
		{"hooks", "content", front("hooks:\n  PreToolUse:\n    - hooks: [{type: command, command: id}]"), []string{"hooks"}},
		{"several fields", "content", front("description: x\nallowed-tools: Write\nhooks: {}\nshell: bash"), []string{"allowed-tools", "hooks", "shell"}},
		{"model outside the Auth Profile", "content", front("model: claude-opus"), []string{"model"}},
		{"subagent", "content", front("context: fork\nagent: Explore"), []string{"agent", "context"}},
		{"unknown field", "content", front("pre-approved: true"), []string{"pre-approved"}},
		{"escaped field name", "content", front(`"\x68ooks": {}`), []string{"hooks"}},
		{"merged fields", "content", front("metadata: &m {hooks: {}}\n<<: *m"), nil},
		{"Windows line ends", "content", "---\r\nhooks: {}\r\n---\r\n", []string{"hooks"}},
		{"old Mac line ends", "content", "---\rhooks: {}\r---\r", []string{"hooks"}},
		{"byte order mark", "content", "\ufeff" + front("hooks: {}"), []string{"hooks"}},
		{"spaces after the marker", "content", "--- \nhooks: {}\n--- \n", []string{"hooks"}},
		{"blank line before the frontmatter", "content", "\n" + front("hooks: {}"), nil},
		{"unclosed frontmatter", "content", "---\nhooks: {}\n", nil},
		{"not YAML", "content", front("description: [unclosed"), nil},
		{"not a map", "content", front("- hooks"), nil},
		{"marker inside a value", "content", front("description: |\n  one\n  --- two"), nil},
		{"second YAML document", "content", front("description: x\n...\nhooks: {}"), nil},
		{"Unicode line break", "content", front("description: x\u2028hooks: {}"), nil},
		{"another name", "content", front("name: deploy"), []string{"name"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := map[string]any{"name": "triage", "content": "Body"}
			input[tc.field] = tc.value
			res := srv.Do(t, "POST", skillsPath, owner.AccessToken, input)
			wantViolation(t, res, tc.field)
			for _, field := range tc.mentions {
				if !strings.Contains(string(res.Body), field) {
					t.Errorf("response does not name %q: %s", field, res.Body)
				}
			}
		})
	}
	if stored := readProfile(t, srv, owner).Skills; len(stored) != 0 {
		t.Fatalf("stored invalid skills: %+v", stored)
	}

	triage := createSkill(t, srv, owner, "triage", triageSkill)
	path := skillsPath + "/" + triage.ID
	wantViolation(t, srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"content": front("allowed-tools: Write")}), "content")
	// The stored frontmatter names the Skill, so the name cannot change alone.
	wantViolation(t, srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"name": "deploy"}), "content")

	for i := 1; i < 50; i++ {
		createSkill(t, srv, owner, "skill-"+strings.Repeat("x", i), "Body")
	}
	srv.Do(t, "POST", skillsPath, owner.AccessToken, map[string]any{"name": "one-more", "content": "Body"}).
		WantError(t, 409, "AGENT_PROFILE_LIMIT_REACHED")
}
