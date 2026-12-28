package platform_test

import (
	"net/url"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

func TestProjectPages(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	member, colleague := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	// Every other Project belongs to a colleague who shares it, and between
	// them are private ones that must not count.
	want := []string{"app-1", "app-2", "app-3", "app-4", "app-5"}
	for i, slug := range want {
		if i%2 == 0 {
			createProject(t, srv, member, slug)
		} else {
			srv.Share(t, createProject(t, srv, colleague, slug).ID, member)
		}
		createProject(t, srv, colleague, slug+"-private")
	}

	var got []string
	for _, page := range []string{"1", "2", "3"} {
		found := findProjects(t, srv, member, "?limit=2&page="+page)
		if found.Total != 5 || found.Limit != 2 {
			t.Errorf("page %s = total %d, limit %d, want 5 and 2", page, found.Total, found.Limit)
		}
		got = append(got, found.slugs()...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("projects on three pages = %q, want %q", got, want)
	}
	if past := findProjects(t, srv, member, "?limit=2&page=4"); len(past.Items) != 0 || past.Total != 5 || past.Page != 4 {
		t.Errorf("page after the last = %+v, want it empty with the total", past)
	}
	if first := findProjects(t, srv, member, ""); first.Page != 1 || first.Limit != 20 {
		t.Errorf("default page and limit = %d and %d, want 1 and 20", first.Page, first.Limit)
	}
	for _, query := range []string{"?page=0", "?limit=0", "?limit=101"} {
		srv.Do(t, "GET", "/api/v1/projects"+query, member.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	}
}

func TestProjectScopes(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	admin, outsider := srv.SignIn(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Share(t, createProject(t, srv, engineer, "a-engineer").ID, viewer, admin)
	srv.Share(t, createProject(t, srv, admin, "b-admin").ID, engineer, viewer)
	createProject(t, srv, admin, "c-admin-private")
	// The engineer was a member before owning this one, and still has the row.
	transferred := createProject(t, srv, admin, "d-transferred")
	srv.Share(t, transferred.ID, engineer)
	stack.State.ChangeOwner(t, transferred.ID, engineer, func() {})

	type entry struct{ slug, relationship string }
	for _, tt := range []struct {
		name, query string
		by          support.Account
		want        []entry
	}{
		{"engineer by default", "", engineer, []entry{{"a-engineer", "owner"}, {"b-admin", "member"}, {"d-transferred", "owner"}}},
		{"engineer accessible", "?scope=accessible", engineer, []entry{{"a-engineer", "owner"}, {"b-admin", "member"}, {"d-transferred", "owner"}}},
		{"engineer owned", "?scope=owned", engineer, []entry{{"a-engineer", "owner"}, {"d-transferred", "owner"}}},
		{"engineer shared", "?scope=shared", engineer, []entry{{"b-admin", "member"}}},
		{"viewer owned", "?scope=owned", viewer, nil},
		{"viewer shared", "?scope=shared", viewer, []entry{{"a-engineer", "member"}, {"b-admin", "member"}}},
		{"outsider by default", "", outsider, nil},
		{"outsider shared", "?scope=shared", outsider, nil},
		{"administrator by default", "", admin, []entry{{"a-engineer", "member"}, {"b-admin", "owner"}, {"c-admin-private", "owner"}}},
		{"administrator accessible", "?scope=accessible", admin, []entry{{"a-engineer", "member"}, {"b-admin", "owner"}, {"c-admin-private", "owner"}}},
		{"administrator owned", "?scope=owned", admin, []entry{{"b-admin", "owner"}, {"c-admin-private", "owner"}}},
		{"administrator shared", "?scope=shared", admin, []entry{{"a-engineer", "member"}}},
		{"administrator all", "?scope=all", admin, []entry{
			{"a-engineer", "member"}, {"b-admin", "owner"}, {"c-admin-private", "owner"}, {"d-transferred", "administrator"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			found := findProjects(t, srv, tt.by, tt.query)
			var got []entry
			for _, item := range found.Items {
				got = append(got, entry{item.Slug, item.Access.Relationship})
			}
			if !slices.Equal(got, tt.want) || found.Total != len(tt.want) {
				t.Errorf("projects = %v, total %d, want %v", got, found.Total, tt.want)
			}
		})
	}

	all := findProjects(t, srv, admin, "?scope=all&limit=1&page=4")
	if len(all.Items) != 1 || all.Total != 4 || all.Items[0].Owner == nil || all.Items[0].Owner.ID != engineer.ID ||
		slices.Contains(all.Items[0].Access.Permissions, "projects:update") {
		t.Errorf("last project of all = %+v, want that of the engineer, read-only", all)
	}

	for _, account := range []support.Account{engineer, viewer, outsider} {
		srv.Do(t, "GET", "/api/v1/projects?scope=all", account.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	}
	_, err := projectv1.NewProjectServiceClient(srv.GRPC).ListProjects(support.Bearer(t.Context(), engineer.AccessToken),
		&projectv1.ListProjectsRequest{Scope: "all"})
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("all projects over gRPC = %v, want PermissionDenied", err)
	}
	srv.Do(t, "GET", "/api/v1/projects?scope=everything", admin.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
}

func TestProjectSearch(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	member, colleague := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	admin := srv.SignIn(t, biz.RoleAdmin)
	create := func(by support.Account, slug, name string) project {
		var p project
		srv.Do(t, "POST", "/api/v1/projects", by.AccessToken, map[string]string{"slug": slug, "name": name}).Want(t, 201, &p)
		return p
	}
	// These have one name, so only their IDs order them, and these ascend.
	create(member, "rights-web", "Rights Engine")
	create(member, "rights-api", "Rights Engine")
	srv.Share(t, create(colleague, "royalty", "Rights Engine").ID, member)
	create(colleague, "secret", "Rights Engine")
	create(member, "billing", "50% off_peak")

	for _, tt := range []struct {
		search, more string
		by           support.Account
		want         []string
		total        int
	}{
		{"RIGHTS eng", "", member, []string{"rights-web", "rights-api", "royalty"}, 3},
		{"rights eng", "&limit=2", member, []string{"rights-web", "rights-api"}, 3},
		{"rights eng", "&limit=2&page=2", member, []string{"royalty"}, 3},
		{"rights eng", "&scope=owned", member, []string{"rights-web", "rights-api"}, 2},
		{"rights eng", "&scope=shared", member, []string{"royalty"}, 1},
		{"Rights-A", "", member, []string{"rights-api"}, 1},
		{"% off_", "", member, []string{"billing"}, 1},
		{"%", "", member, []string{"billing"}, 1},
		{"_", "", member, []string{"billing"}, 1},
		{"secret", "", member, []string{}, 0},
		{"secret", "", admin, []string{}, 0},
		{"secret", "&scope=all", admin, []string{"secret"}, 1},
		{"rights eng", "&scope=all&limit=3&page=2", admin, []string{"secret"}, 4},
	} {
		t.Run(tt.search+tt.more, func(t *testing.T) {
			found := findProjects(t, srv, tt.by, "?search="+url.QueryEscape(tt.search)+tt.more)
			if got := found.slugs(); !slices.Equal(got, tt.want) || found.Total != tt.total {
				t.Errorf("projects = %q, total %d, want %q, total %d", got, found.Total, tt.want, tt.total)
			}
		})
	}
}
