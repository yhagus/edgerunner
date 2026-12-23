package platform_test

import (
	"slices"
	"strings"
	"testing"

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
