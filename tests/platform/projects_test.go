package platform_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// project is a Project as the API returns it.
type project struct{ ID, Slug, Name, Description string }

func TestProjectLifecycle(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)

	var created project
	srv.Do(t, "POST", "/api/v1/projects", engineer.AccessToken, map[string]string{
		"slug": "rights-engine", "name": " Rights Engine ", "description": "Royalties",
	}).Want(t, 201, &created)
	want := project{ID: created.ID, Slug: "rights-engine", Name: "Rights Engine", Description: "Royalties"}
	if created != want || created.ID == "" {
		t.Errorf("created project = %+v, want %+v", created, want)
	}
	assets := filepath.Join(stack.Env["QA_ASSET_ROOT"], created.ID)
	if got := support.Git(t, assets, "symbolic-ref", "HEAD"); got != "refs/heads/main" {
		t.Errorf("HEAD of the QA Asset repository = %q, want refs/heads/main", got)
	}

	srv.Share(t, created.ID, viewer)
	path := "/api/v1/projects/" + created.ID
	srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]string{"slug": "rights", "description": ""}).Want(t, 200, nil)
	want.Slug, want.Description = "rights", ""
	var read project
	srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, &read)
	list := listProjects(t, srv, viewer)
	if read != want || len(list) != 1 || list[0].project != want {
		t.Errorf("project = %+v, list = %+v, want %+v in both", read, list, want)
	}

	srv.Do(t, "DELETE", path, engineer.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", path, viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]string{"name": "Gone"}).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", path, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	if _, err := os.Stat(assets); !os.IsNotExist(err) {
		t.Errorf("QA Asset repository after deletion: %v, want it gone", err)
	}
}

// TestFormerOwnerChangesNothing updates and deletes a Project while a transfer
// makes its owner a member.
func TestFormerOwnerChangesNothing(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	owner, next := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	for method, body := range map[string]any{"PATCH": map[string]string{"name": "Taken back"}, "DELETE": nil} {
		t.Run(method, func(t *testing.T) {
			p := createProject(t, srv, owner, "rights-"+strings.ToLower(method))
			path, answer := "/api/v1/projects/"+p.ID, make(chan support.Response, 1)
			stack.State.During(t, func() { answer <- srv.Do(t, method, path, owner.AccessToken, body) },
				`WITH former AS (INSERT INTO project_members(project_id, user_id) SELECT id, owner_id FROM projects WHERE id = $1)
				UPDATE projects SET owner_id = $2 WHERE id = $1`, p.ID, next.ID)
			(<-answer).WantError(t, 403, "AUTH_FORBIDDEN")
			var kept project
			srv.Do(t, "GET", path, next.AccessToken, nil).Want(t, 200, &kept)
			if kept != p {
				t.Errorf("project = %+v, want %+v", kept, p)
			}
		})
	}
}

func TestProjectSlugs(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)
	create := func(slug string) support.Response {
		return srv.Do(t, "POST", "/api/v1/projects", admin.AccessToken, map[string]string{"slug": slug, "name": "Any"})
	}
	for _, slug := range []string{"", "a", "Rights", "rights_engine", "-rights", "rights-", "rights--engine", "../rights"} {
		create(slug).WantError(t, 400, "VALIDATION_FAILED")
	}
	create("rights").Want(t, 201, nil)
	create("rights").WantError(t, 409, "PROJECT_SLUG_TAKEN")
	var other project
	create("billing").Want(t, 201, &other)
	srv.Do(t, "PATCH", "/api/v1/projects/"+other.ID, admin.AccessToken, map[string]string{"slug": "rights"}).WantError(t, 409, "PROJECT_SLUG_TAKEN")

	_, err := projectv1.NewProjectServiceClient(srv.GRPC).CreateProject(support.Bearer(t.Context(), admin.AccessToken),
		&projectv1.CreateProjectRequest{Slug: "rights", Name: "Any"})
	if status.Code(err) != codes.AlreadyExists {
		t.Errorf("duplicate slug over gRPC = %v, want AlreadyExists", err)
	}
}

// TestProjectNeedsItsAssetRepository makes the storage unwritable, so the QA
// Asset repository cannot be created.
func TestProjectNeedsItsAssetRepository(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)
	if err := os.RemoveAll(stack.Env["QA_ASSET_ROOT"]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stack.Env["QA_ASSET_ROOT"], nil, 0o600); err != nil {
		t.Fatal(err)
	}
	srv.Do(t, "POST", "/api/v1/projects", admin.AccessToken, map[string]string{"slug": "rights", "name": "Rights"}).WantError(t, 500, "INTERNAL_ERROR")
	if list := listProjects(t, srv, admin); len(list) != 0 {
		t.Errorf("projects = %+v, want none", list)
	}
}
