package platform_test

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authprofilev1 "edgerunner/api/authprofile/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

const (
	sharedProfiles   = "/api/v1/auth-profiles/shared"
	personalProfiles = "/api/v1/auth-profiles/personal"
)

// authProfile is an Auth Profile as the API returns it.
type authProfile struct {
	ID, Name, BaseURL, DefaultModel string
	AllowedModels                   []string
	CreatedAt, UpdatedAt            string
}

// profileInput returns a valid request to create an Auth Profile. The server
// must never print the token.
func profileInput(stack *support.Stack, name, token string) map[string]any {
	stack.KeepSecret(token)
	return map[string]any{
		"name": name, "baseUrl": "https://gateway.example.com/anthropic", "authToken": token,
		"allowedModels": []string{"claude-sonnet", "claude-opus[1m]"}, "defaultModel": "claude-sonnet",
	}
}

// createProfile creates an Auth Profile under path and requires that the
// response does not reveal the token.
func createProfile(t *testing.T, srv *support.Server, path string, user support.Account, input map[string]any) authProfile {
	t.Helper()
	res := srv.Do(t, "POST", path, user.AccessToken, input)
	var created authProfile
	res.Want(t, 201, &created)
	requireNoToken(t, res, input["authToken"].(string))
	return created
}

func listProfiles(t *testing.T, srv *support.Server, path string, user support.Account) []authProfile {
	t.Helper()
	var profiles []authProfile
	srv.Do(t, "GET", path, user.AccessToken, nil).Want(t, 200, &profiles)
	return profiles
}

func requireNoToken(t *testing.T, res support.Response, token string) {
	t.Helper()
	if body := string(res.Body); strings.Contains(body, token) || strings.Contains(strings.ToLower(body), "token") {
		t.Errorf("response mentions the auth token: %s", body)
	}
}

func sameProfile(a, b authProfile) bool {
	models := slices.Equal(a.AllowedModels, b.AllowedModels)
	a.AllowedModels, b.AllowedModels = nil, nil
	return models && a.ID == b.ID && a.Name == b.Name && a.BaseURL == b.BaseURL && a.DefaultModel == b.DefaultModel &&
		a.CreatedAt == b.CreatedAt && a.UpdatedAt == b.UpdatedAt
}

func TestSharedAuthProfiles(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, engineer := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)

	const token = "sk-shared-first-value"
	created := createProfile(t, srv, sharedProfiles, admin, profileInput(stack, "Team gateway", token))
	if created.ID == "" || created.Name != "Team gateway" || created.BaseURL != "https://gateway.example.com/anthropic" ||
		created.DefaultModel != "claude-sonnet" || !slices.Equal(created.AllowedModels, []string{"claude-sonnet", "claude-opus[1m]"}) {
		t.Errorf("created profile = %+v", created)
	}
	for _, user := range []support.Account{admin, engineer} {
		res := srv.Do(t, "GET", sharedProfiles, user.AccessToken, nil)
		var listed []authProfile
		res.Want(t, 200, &listed)
		requireNoToken(t, res, token)
		if len(listed) != 1 || !sameProfile(listed[0], created) {
			t.Errorf("%s lists %+v, want %+v", user.Email, listed, created)
		}
	}
	if own := listProfiles(t, srv, personalProfiles, admin); len(own) != 0 {
		t.Errorf("personal profiles include shared ones: %+v", own)
	}
	srv.Do(t, "POST", sharedProfiles, admin.AccessToken, profileInput(stack, "Team gateway", "sk-duplicate-value")).
		WantError(t, 409, "AUTH_PROFILE_NAME_TAKEN")

	path := sharedProfiles + "/" + created.ID
	change := map[string]any{"name": "Main gateway", "allowedModels": []string{"claude-haiku"}, "defaultModel": "claude-haiku"}
	srv.Do(t, "PATCH", path, engineer.AccessToken, change).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "DELETE", path, engineer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "POST", sharedProfiles, engineer.AccessToken, profileInput(stack, "Mine", "sk-engineer-value")).WantError(t, 403, "AUTH_FORBIDDEN")

	res := srv.Do(t, "PATCH", path, admin.AccessToken, change)
	var updated authProfile
	res.Want(t, 200, &updated)
	requireNoToken(t, res, token)
	if updated.Name != "Main gateway" || updated.DefaultModel != "claude-haiku" || !slices.Equal(updated.AllowedModels, []string{"claude-haiku"}) ||
		updated.BaseURL != created.BaseURL || updated.CreatedAt != created.CreatedAt || updated.UpdatedAt == created.UpdatedAt {
		t.Errorf("updated profile = %+v, was %+v", updated, created)
	}
	if listed := listProfiles(t, srv, sharedProfiles, engineer); len(listed) != 1 || !sameProfile(listed[0], updated) {
		t.Errorf("listed after update = %+v, want %+v", listed, updated)
	}

	srv.Do(t, "DELETE", path, admin.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "DELETE", path, admin.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	if listed := listProfiles(t, srv, sharedProfiles, admin); len(listed) != 0 {
		t.Errorf("listed after deletion = %+v", listed)
	}
}

// TestPersonalAuthProfilesBelongToOneUser requires that a personal profile
// answers everyone but its owner exactly as a profile that does not exist.
func TestPersonalAuthProfilesBelongToOneUser(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, owner := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleQAEngineer)
	colleague := srv.NewAccount(t, biz.RoleQAEngineer)

	mine := createProfile(t, srv, personalProfiles, owner, profileInput(stack, "My account", "sk-owner-value"))
	team := createProfile(t, srv, sharedProfiles, admin, profileInput(stack, "Team gateway", "sk-team-value"))
	// Names are unique per owner only, so a taken one reveals nothing.
	theirs := createProfile(t, srv, personalProfiles, colleague, profileInput(stack, "My account", "sk-colleague-value"))
	srv.Do(t, "POST", personalProfiles, owner.AccessToken, profileInput(stack, "My account", "sk-again-value")).
		WantError(t, 409, "AUTH_PROFILE_NAME_TAKEN")

	for _, tc := range []struct {
		user support.Account
		want []string
	}{{owner, []string{mine.ID}}, {colleague, []string{theirs.ID}}, {admin, nil}} {
		var ids []string
		for _, p := range listProfiles(t, srv, personalProfiles, tc.user) {
			ids = append(ids, p.ID)
		}
		if !slices.Equal(ids, tc.want) {
			t.Errorf("%s lists personal profiles %q, want %q", tc.user.Email, ids, tc.want)
		}
	}
	if shared := listProfiles(t, srv, sharedProfiles, admin); len(shared) != 1 || shared[0].ID != team.ID {
		t.Errorf("shared profiles = %+v, want the team's only", shared)
	}

	const missing = "01930000-0000-7000-8000-00000000000f"
	for _, tc := range []struct {
		name   string
		user   support.Account
		scope  string
		target string
	}{
		{"colleague", colleague, personalProfiles, mine.ID},
		{"administrator", admin, personalProfiles, mine.ID},
		{"administrator through the shared route", admin, sharedProfiles, mine.ID},
		{"shared profile through the personal route", admin, personalProfiles, team.ID},
	} {
		for _, attempt := range []struct {
			method string
			body   any
		}{
			{"PATCH", map[string]any{"name": "Taken over"}},
			// These need the stored profile to be judged.
			{"PATCH", map[string]any{"baseUrl": "https://elsewhere.example.com"}},
			{"PATCH", map[string]any{"defaultModel": "not-allowed"}},
			{"DELETE", nil},
		} {
			got := srv.Do(t, attempt.method, tc.scope+"/"+tc.target, tc.user.AccessToken, attempt.body)
			got.WantError(t, 404, "NOT_FOUND")
			absent := srv.Do(t, attempt.method, tc.scope+"/"+missing, tc.user.AccessToken, attempt.body)
			if got.Status != absent.Status || string(got.Body) != string(absent.Body) {
				t.Errorf("%s: %s %v = %s, a missing profile gives %s", tc.name, attempt.method, attempt.body, got.Body, absent.Body)
			}
		}
	}
	if kept := listProfiles(t, srv, personalProfiles, owner); len(kept) != 1 || !sameProfile(kept[0], mine) {
		t.Errorf("owner's profiles = %+v, want %+v untouched", kept, mine)
	}

	// The gRPC transport applies the same scope.
	client := authprofilev1.NewPersonalAuthProfileServiceClient(srv.GRPC)
	_, err := client.DeleteAuthProfile(support.Bearer(t.Context(), admin.AccessToken), &authprofilev1.DeleteAuthProfileRequest{Id: mine.ID})
	if status.Code(err) != codes.NotFound {
		t.Errorf("DeleteAuthProfile RPC as administrator = %v, want NotFound", err)
	}
	listed, err := client.ListAuthProfiles(support.Bearer(t.Context(), owner.AccessToken), &authprofilev1.ListAuthProfilesRequest{})
	if err != nil || len(listed.Items) != 1 || listed.Items[0].Id != mine.ID {
		t.Errorf("ListAuthProfiles RPC as owner = %v, %v", listed, err)
	}

	srv.Do(t, "DELETE", personalProfiles+"/"+mine.ID, owner.AccessToken, nil).Want(t, 204, nil)
	if left := listProfiles(t, srv, personalProfiles, owner); len(left) != 0 {
		t.Errorf("listed after deletion = %+v", left)
	}
}

// TestInvalidAuthProfiles covers the rules of each value, on creation and,
// for the values that depend on stored ones, on update.
func TestInvalidAuthProfiles(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	const secretInURL = "hunter2-in-the-url"
	stack.KeepSecret(secretInURL)

	for _, tc := range []struct {
		name, field string
		value       any
	}{
		{"no name", "name", "  "},
		{"no token", "authToken", ""},
		{"token with a line break", "authToken", "sk-one\nsk-two"},
		{"no models", "allowedModels", []string{}},
		{"repeated model", "allowedModels", []string{"claude-sonnet", "claude-sonnet"}},
		{"model that reads as an option", "allowedModels", []string{"claude-sonnet", "--dangerously-skip-permissions"}},
		{"default model not allowed", "defaultModel", "claude-haiku"},

		{"no URL", "baseUrl", ""},
		{"not a URL", "baseUrl", "gateway"},
		{"other scheme", "baseUrl", "ftp://gateway.example.com"},
		{"credentials", "baseUrl", "https://user:" + secretInURL + "@gateway.example.com"},
		{"query", "baseUrl", "https://gateway.example.com/?key=" + secretInURL},
		{"fragment", "baseUrl", "https://gateway.example.com/#" + secretInURL},
		{"port out of range", "baseUrl", "https://gateway.example.com:70000"},
		{"http to a public name", "baseUrl", "http://gateway.example.com"},
		{"http to a public address", "baseUrl", "http://8.8.8.8"},
		{"localhost", "baseUrl", "http://localhost:4000"},
		{"loopback", "baseUrl", "https://127.0.0.1:4000"},
		{"IPv6 loopback", "baseUrl", "https://[::1]:4000"},
		{"mapped loopback", "baseUrl", "https://[::ffff:127.0.0.1]"},
		{"loopback in short form", "baseUrl", "https://127.1"},
		{"loopback as a number", "baseUrl", "https://2130706433"},
		{"loopback in hexadecimal", "baseUrl", "https://0x7f000001"},
		{"unspecified address", "baseUrl", "http://0.0.0.0:4000"},
		{"multicast", "baseUrl", "https://224.0.0.1"},
		{"cloud metadata address", "baseUrl", "http://169.254.169.254/latest"},
		{"cloud metadata IPv6 address", "baseUrl", "http://[fd00:ec2::254]"},
		{"cloud metadata name", "baseUrl", "http://metadata.google.internal"},
		{"IPv6 zone", "baseUrl", "http://[fe80::1%25eth0]:4000"},
		{"full-width digits", "baseUrl", "https://１２７.0.0.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := profileInput(stack, tc.name, "sk-refused-value")
			input[tc.field] = tc.value
			wantViolation(t, srv.Do(t, "POST", personalProfiles, engineer.AccessToken, input), tc.field, secretInURL)
		})
	}
	if stored := listProfiles(t, srv, personalProfiles, engineer); len(stored) != 0 {
		t.Fatalf("stored invalid profiles: %+v", stored)
	}

	for given, want := range map[string]string{
		"https://gateway.example.com/":       "https://gateway.example.com",
		"HTTPS://Gateway.Example.com/v1//":   "https://gateway.example.com/v1",
		"https://10.20.0.5:8443/anthropic":   "https://10.20.0.5:8443/anthropic",
		"http://10.20.0.5:4000":              "http://10.20.0.5:4000",
		"http://192.168.1.10":                "http://192.168.1.10",
		"http://[fd12:3456::1]:4000":         "http://[fd12:3456::1]:4000",
		"http://litellm:4000":                "http://litellm:4000",
		"http://llm_gateway:4000":            "http://llm_gateway:4000",
		"http://llm.corp.internal/anthropic": "http://llm.corp.internal/anthropic",
		"http://host.docker.internal:4000":   "http://host.docker.internal:4000",
	} {
		input := profileInput(stack, given, "sk-accepted-value")
		input["baseUrl"] = given
		if created := createProfile(t, srv, personalProfiles, engineer, input); created.BaseURL != want {
			t.Errorf("base URL %q stored as %q, want %q", given, created.BaseURL, want)
		}
	}

	stored := createProfile(t, srv, personalProfiles, engineer, profileInput(stack, "Valid", "sk-valid-value"))
	path := personalProfiles + "/" + stored.ID
	for _, tc := range []struct {
		name, field string
		change      map[string]any
	}{
		{"default model outside the stored list", "defaultModel", map[string]any{"defaultModel": "claude-haiku"}},
		{"list without the stored default model", "defaultModel", map[string]any{"allowedModels": []string{"claude-haiku"}}},
		{"empty list", "allowedModels", map[string]any{"allowedModels": []string{}}},
		{"empty token", "authToken", map[string]any{"authToken": ""}},
		{"loopback", "baseUrl", map[string]any{"baseUrl": "http://localhost", "authToken": "sk-valid-value"}},
	} {
		t.Run("update/"+tc.name, func(t *testing.T) {
			wantViolation(t, srv.Do(t, "PATCH", path, engineer.AccessToken, tc.change), tc.field)
		})
	}
}

// wantViolation requires a validation failure of exactly field that repeats
// none of the secrets.
func wantViolation(t *testing.T, res support.Response, field string, secrets ...string) {
	t.Helper()
	res.WantError(t, 400, "VALIDATION_FAILED")
	var problem struct{ Details []struct{ Field string } }
	res.Want(t, 400, &problem)
	if len(problem.Details) != 1 || strings.SplitN(problem.Details[0].Field, ".", 2)[0] != field {
		t.Errorf("violations = %s, want one of %s", res.Body, field)
	}
	for _, secret := range secrets {
		if strings.Contains(string(res.Body), secret) {
			t.Errorf("response repeats a secret: %s", res.Body)
		}
	}
}
