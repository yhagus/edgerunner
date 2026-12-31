package platform_test

import (
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// unknownID is a well-formed ID that no record has.
const unknownID = "01930000-0000-7000-8000-000000000009"

// targetEnvironment is a Target Environment as the API returns it.
type targetEnvironment struct {
	ID, ProjectID, Name, WebBaseURL, APIBaseURL string
	IsDefault                                   bool
}

// createProject adds another Project with the given slug.
func createProject(t *testing.T, srv *support.Server, account support.Account, slug string) project {
	t.Helper()
	var p project
	srv.Do(t, "POST", "/api/v1/projects", account.AccessToken, map[string]string{"slug": slug, "name": slug}).Want(t, 201, &p)
	return p
}

func environmentsPath(p project) string { return "/api/v1/projects/" + p.ID + "/target-environments" }

func environmentInput(name string) map[string]any {
	return map[string]any{"name": name, "webBaseUrl": "https://" + name + ".acme.test", "apiBaseUrl": "https://api." + name + ".acme.test/v1"}
}

func createEnvironment(t *testing.T, srv *support.Server, account support.Account, p project, input map[string]any) targetEnvironment {
	t.Helper()
	var e targetEnvironment
	srv.Do(t, "POST", environmentsPath(p), account.AccessToken, input).Want(t, 201, &e)
	return e
}

func listEnvironments(t *testing.T, srv *support.Server, account support.Account, p project) []targetEnvironment {
	t.Helper()
	var list []targetEnvironment
	srv.Do(t, "GET", environmentsPath(p), account.AccessToken, nil).Want(t, 200, &list)
	return list
}

func TestTargetEnvironmentLifecycle(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	engineer, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	rights, billing := createProject(t, srv, engineer, "rights"), createProject(t, srv, engineer, "billing")
	srv.Share(t, rights.ID, viewer)

	stg := createEnvironment(t, srv, engineer, rights, environmentInput("stg"))
	dev := createEnvironment(t, srv, engineer, rights, environmentInput("dev"))
	want := targetEnvironment{ID: dev.ID, ProjectID: rights.ID, Name: "dev", WebBaseURL: "https://dev.acme.test", APIBaseURL: "https://api.dev.acme.test/v1"}
	if dev != want || dev.ID == "" {
		t.Errorf("created environment = %+v, want %+v", dev, want)
	}
	if list := listEnvironments(t, srv, viewer, rights); len(list) != 2 || list[0] != dev || list[1] != stg {
		t.Errorf("environments = %+v, want dev and stg", list)
	}

	srv.Do(t, "POST", environmentsPath(rights), engineer.AccessToken, environmentInput("dev")).WantError(t, 409, "TARGET_ENVIRONMENT_NAME_TAKEN")
	path := environmentsPath(rights) + "/" + dev.ID
	srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]string{"name": "stg"}).WantError(t, 409, "TARGET_ENVIRONMENT_NAME_TAKEN")
	_, err := projectv1.NewTargetEnvironmentServiceClient(srv.GRPC).CreateTargetEnvironment(support.Bearer(t.Context(), engineer.AccessToken),
		&projectv1.CreateTargetEnvironmentRequest{ProjectId: rights.ID, Name: "dev", WebBaseUrl: "https://a.test", ApiBaseUrl: "https://a.test"})
	if status.Code(err) != codes.AlreadyExists {
		t.Errorf("duplicate name over gRPC = %v, want AlreadyExists", err)
	}

	srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]string{"webBaseUrl": "http://dev.acme.test:8080"}).Want(t, 200, nil)
	want.WebBaseURL = "http://dev.acme.test:8080"
	var read targetEnvironment
	srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, &read)
	if read != want {
		t.Errorf("changed environment = %+v, want %+v", read, want)
	}

	// The same name is free in another Project, whose path reaches only its own.
	createEnvironment(t, srv, engineer, billing, environmentInput("dev"))
	foreign := environmentsPath(billing) + "/" + dev.ID
	srv.Do(t, "GET", foreign, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "PATCH", foreign, engineer.AccessToken, map[string]any{"name": "x", "isDefault": true}).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", foreign, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	missing := environmentsPath(project{ID: unknownID})
	srv.Do(t, "GET", missing, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", missing, engineer.AccessToken, environmentInput("dev")).WantError(t, 404, "NOT_FOUND")

	srv.Do(t, "DELETE", path, engineer.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", path, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", "/api/v1/projects/"+rights.ID, engineer.AccessToken, nil).Want(t, 204, nil)
}

func TestDefaultTargetEnvironment(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	rights, billing := createProject(t, srv, engineer, "rights"), createProject(t, srv, engineer, "billing")
	defaults := func(p project) string {
		t.Helper()
		var names []string
		for _, e := range listEnvironments(t, srv, engineer, p) {
			if e.IsDefault {
				names = append(names, e.Name)
			}
		}
		return strings.Join(names, " ")
	}
	create := func(p project, name string, isDefault bool) targetEnvironment {
		t.Helper()
		input := environmentInput(name)
		input["isDefault"] = isDefault
		return createEnvironment(t, srv, engineer, p, input)
	}
	setDefault := func(e targetEnvironment, isDefault bool) support.Response {
		return srv.Do(t, "PATCH", environmentsPath(rights)+"/"+e.ID, engineer.AccessToken, map[string]bool{"isDefault": isDefault})
	}

	dev := create(rights, "dev", false)
	if got := defaults(rights); got != "" {
		t.Errorf("default = %q before one is chosen, want none", got)
	}
	stg := create(rights, "stg", true)
	create(billing, "prod", true)
	setDefault(dev, true).Want(t, 200, nil)
	if got := defaults(rights); got != "dev" {
		t.Errorf("default = %q, want dev alone", got)
	}
	create(rights, "uat", true)
	if got := defaults(rights); got != "uat" {
		t.Errorf("default = %q, want uat alone", got)
	}
	if got := defaults(billing); got != "prod" {
		t.Errorf("default of the other Project = %q, want prod", got)
	}

	// Simultaneous choices all succeed and leave one default.
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Go(func() {
			if res := setDefault([]targetEnvironment{dev, stg}[i%2], true); res.Status != 200 {
				t.Errorf("concurrent default = %d %s", res.Status, res.Body)
			}
		})
	}
	wg.Wait()
	got := defaults(rights)
	if got != "dev" && got != "stg" {
		t.Errorf("default = %q after concurrent choices, want dev or stg alone", got)
	}
	setDefault(map[string]targetEnvironment{"dev": dev, "stg": stg}[got], false).Want(t, 200, nil)
	if got := defaults(rights); got != "" {
		t.Errorf("default = %q after clearing it, want none", got)
	}
}

func TestTargetEnvironmentURLs(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, engineer, "rights")
	const secretInURL = "hunter2-in-the-url"
	stack.KeepSecret(secretInURL)

	for _, refused := range []string{
		"", "dev.acme.test", "ftp://dev.acme.test", "javascript:alert(1)", "https:///path",
		"https://qa:" + secretInURL + "@dev.acme.test", "https://qa@dev.acme.test",
		"https://dev.acme.test/?key=" + secretInURL, "https://dev.acme.test/#" + secretInURL, "https://dev.acme.test:70000",
		"http://localhost:3000", "http://app.localhost", "http://127.0.0.1", "http://127.1", "http://2130706433", "http://0x7f000001",
		"http://[::1]", "http://[::ffff:127.0.0.1]", "http://0.0.0.0", "http://224.0.0.1", "http://169.254.169.254/latest",
		"http://[fe80::1]", "http://[fd00:ec2::254]", "http://metadata.google.internal",
	} {
		for _, field := range []string{"webBaseUrl", "apiBaseUrl"} {
			input := environmentInput("dev")
			input[field] = refused
			t.Run(field+" "+refused, func(t *testing.T) {
				wantViolation(t, srv.Do(t, "POST", environmentsPath(p), engineer.AccessToken, input), field, secretInURL)
			})
		}
	}
	input := environmentInput(" ")
	wantViolation(t, srv.Do(t, "POST", environmentsPath(p), engineer.AccessToken, input), "name")

	stored := createEnvironment(t, srv, engineer, p, environmentInput("dev"))
	path := environmentsPath(p) + "/" + stored.ID
	wantViolation(t, srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]string{"apiBaseUrl": "http://localhost"}), "apiBaseUrl")
	for given, want := range map[string]string{
		"HTTPS://Dev.Acme.Test":        "https://dev.acme.test",
		"http://dev.acme.test:8080":    "http://dev.acme.test:8080",
		"http://10.20.0.5/app":         "http://10.20.0.5/app",
		"http://[fd12:3456::1]:4000":   "http://[fd12:3456::1]:4000",
		"http://web:3000":              "http://web:3000",
		"http://host.docker.internal":  "http://host.docker.internal",
		"https://203.0.113.7/Mixed/V1": "https://203.0.113.7/Mixed/V1",
		// Playwright resolves relative paths differently with a final slash.
		"https://dev.acme.test/app/": "https://dev.acme.test/app/",
	} {
		var changed targetEnvironment
		srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]string{"webBaseUrl": given, "apiBaseUrl": given}).Want(t, 200, &changed)
		if changed.WebBaseURL != want || changed.APIBaseURL != want {
			t.Errorf("%q stored as %q and %q, want %q", given, changed.WebBaseURL, changed.APIBaseURL, want)
		}
	}
}

// A missing environment must fail validation before reaching a UUID query.
// Project authorization still comes first, including for malformed requests.
func TestEnvironmentListAccess(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	tr := newTracker(t, srv)
	env := tr.environment(t, "permissions")
	member := tr.member(t, srv.SignIn(t, biz.RoleViewer))
	outsider := srv.NewAccount(t, biz.RoleViewer)
	branches := projectv1.NewTargetEnvironmentServiceClient(srv.GRPC)
	secrets := projectv1.NewEnvironmentSecretServiceClient(srv.GRPC)
	for _, tc := range []struct {
		name string
		by   support.Account
		id   string
		want codes.Code
	}{
		{"member", member, env.id, codes.OK},
		{"missing", member, "", codes.InvalidArgument},
		{"malformed", member, "invalid", codes.InvalidArgument},
		{"unknown", member, unknownID, codes.NotFound},
		{"outsider", outsider, env.id, codes.NotFound},
		{"outsider without ID", outsider, "", codes.NotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := support.Bearer(t.Context(), tc.by.AccessToken)
			_, err := branches.ListBranchMappings(ctx, &projectv1.ListBranchMappingsRequest{ProjectId: tr.project.ID, TargetEnvironmentId: tc.id})
			if status.Code(err) != tc.want {
				t.Errorf("branch mappings: %v, want %v", err, tc.want)
			}
			_, err = secrets.ListEnvironmentSecrets(ctx, &projectv1.ListEnvironmentSecretsRequest{ProjectId: tr.project.ID, TargetEnvironmentId: tc.id})
			if status.Code(err) != tc.want {
				t.Errorf("environment secrets: %v, want %v", err, tc.want)
			}
		})
	}
}
