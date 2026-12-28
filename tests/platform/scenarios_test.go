package platform_test

import (
	"net/url"
	"reflect"
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// The index as the API returns it.
type (
	linkedAsset struct {
		Path   string
		Exists bool
	}
	scenario struct {
		Path, Title     string
		Classifications []string
		Cases           []struct {
			Title, Classification string
			Line                  int
		}
		TestSpecs []linkedAsset
		Problems  []string
	}
	testSpec struct {
		Path, Kind string
		Tags       []string
		Tests      []struct {
			Title    string
			Line     int
			Tags     []string
			Computed bool
		}
		TestCount int
		Scenarios []linkedAsset
		Problems  []string
	}
	testTag struct {
		Tag                      string
		Platform                 bool
		TestSpecCount, TestCount int
	}
	indexPage[T any] struct {
		Items     []T
		Total     int
		CommitSHA string
	}
)

// index lists the files of one kind that match query.
func index[T any](t *testing.T, w *assetWorkspace, srv *support.Server, by support.Account, resource, query string) indexPage[T] {
	t.Helper()
	var page indexPage[T]
	srv.Do(t, "GET", "/api/v1/projects/"+w.projectID+"/"+resource+query, by.AccessToken, nil).Want(t, 200, &page)
	return page
}

func TestIndexFollowsEveryChange(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	w := startTurn(t, stack, srv, engineer, nil)
	srv.Share(t, w.projectID, viewer)

	// The files of a new Project.
	scenarios := index[scenario](t, w, srv, viewer, "scenarios", "")
	if len(scenarios.Items) != 1 || scenarios.CommitSHA != w.base || !slices.Equal(scenarios.Items[0].Classifications, []string{"positive"}) || len(scenarios.Items[0].Cases) != 2 ||
		!slices.Equal(scenarios.Items[0].TestSpecs, []linkedAsset{{"tests/api/availability.spec.ts", true}, {"tests/browser/availability.spec.ts", true}}) {
		t.Errorf("scenarios of a new Project = %+v", scenarios)
	}
	specs := index[testSpec](t, w, srv, viewer, "test-specs", "?kind=api")
	if len(specs.Items) != 1 || specs.Items[0].Path != "tests/api/availability.spec.ts" || specs.Items[0].Kind != "api" || !slices.Equal(specs.Items[0].Tags, []string{"@smoke"}) ||
		!slices.Equal(specs.Items[0].Scenarios, []linkedAsset{{"scenarios/availability.md", true}}) {
		t.Errorf("Test Specs of a new Project = %+v", specs)
	}

	// An edit in the dashboard.
	var edit assetChange
	srv.Do(t, "POST", w.files, engineer.AccessToken, map[string]string{"path": "scenarios/login.md", "content": "# Login\n## Rejects (negative)\nSee tests/api/gone.spec.ts\n"}).Want(t, 201, &edit)
	scenarios = index[scenario](t, w, srv, viewer, "scenarios", "?classification=negative")
	if scenarios.Total != 1 || scenarios.CommitSHA != edit.CommitSHA || scenarios.Items[0].Title != "Login" || !slices.Equal(scenarios.Items[0].TestSpecs, []linkedAsset{{"tests/api/gone.spec.ts", false}}) {
		t.Errorf("scenarios after an edit = %+v", scenarios)
	}

	// A turn of the agent.
	w.write(t, "tests/api/gone.spec.ts", "test('rejects', { tag: ['@edge', '@team-a'] }, async () => {});")
	turn := w.commit(t, t.Context())
	if got := index[scenario](t, w, srv, viewer, "scenarios", "?tags=%40edge"); got.Total != 1 || got.CommitSHA != turn.CommitID || !got.Items[0].TestSpecs[0].Exists {
		t.Errorf("scenarios after a turn = %+v", got)
	}
	var tags []testTag
	srv.Do(t, "GET", "/api/v1/projects/"+w.projectID+"/test-tags", viewer.AccessToken, nil).Want(t, 200, &tags)
	want := []testTag{{"@smoke", true, 2, 2}, {"@regression", true, 0, 0}, {"@uat", true, 0, 0}, {"@edge", true, 1, 1}, {"@api", true, 0, 0}, {"@ui", true, 0, 0}, {"@team-a", false, 1, 1}}
	if !reflect.DeepEqual(tags, want) {
		t.Errorf("tags = %+v, want %+v", tags, want)
	}

	// A revert.
	srv.Do(t, "POST", "/api/v1/projects/"+w.projectID+"/qa-assets/commits/"+turn.CommitID+"/revert", engineer.AccessToken, nil).Want(t, 200, nil)
	if got := index[testSpec](t, w, srv, viewer, "test-specs", ""); got.Total != 2 {
		t.Errorf("Test Specs after a revert = %+v", got)
	}
}

func TestIndexFiltersAndToleratesAnyFile(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer := srv.SignIn(t, biz.RoleQAEngineer)
	w := startTurn(t, stack, srv, engineer, nil)
	w.write(t, "scenarios/pay/card.md", "# Card\n## Cases\n### Pays (positive)\n### Too much (edge)\n")
	w.write(t, "scenarios/pay/notes.txt", "# Not a Scenario (edge)")
	w.write(t, "scenarios/empty.md", "")
	w.write(t, "scenarios/binary.md", "# x\x00")
	w.write(t, "tests/browser/pay.spec.ts", "// Scenario: scenarios/pay/card.md\ntest('pays by Card @uat', f); test(name, f);")
	w.write(t, "tests/browser/broken.test.js", "test('unfinished @uat")
	w.write(t, "tests/browser/large.spec.ts", "test('a @uat', f);"+largeComment())
	w.write(t, "conflicts/1/tests/api/pay.spec.ts", "test('old @uat', f);")
	w.commit(t, t.Context())

	paths := func(resource string, query url.Values) []string {
		t.Helper()
		var names []string
		for _, item := range index[struct{ Path string }](t, w, srv, engineer, resource, "?"+query.Encode()).Items {
			names = append(names, item.Path)
		}
		return names
	}
	for _, tt := range []struct {
		resource string
		query    url.Values
		want     []string
	}{
		{"scenarios", nil, []string{"scenarios/availability.md", "scenarios/binary.md", "scenarios/empty.md", "scenarios/pay/card.md"}},
		{"scenarios", url.Values{"classification": {"edge"}}, []string{"scenarios/pay/card.md"}},
		{"scenarios", url.Values{"classification": {"security"}}, nil},
		{"scenarios", url.Values{"tags": {"@uat", "@none"}}, []string{"scenarios/pay/card.md"}},
		{"scenarios", url.Values{"search": {" TOO much "}}, []string{"scenarios/pay/card.md"}},
		{"scenarios", url.Values{"limit": {"1"}, "page": {"4"}}, []string{"scenarios/pay/card.md"}},
		{"scenarios", url.Values{"page": {"9"}}, nil},
		{"test-specs", url.Values{"kind": {"browser"}}, []string{"tests/browser/availability.spec.ts", "tests/browser/broken.test.js", "tests/browser/large.spec.ts", "tests/browser/pay.spec.ts"}},
		{"test-specs", url.Values{"tags": {"@uat"}}, []string{"tests/browser/broken.test.js", "tests/browser/pay.spec.ts"}},
		{"test-specs", url.Values{"search": {"by card"}}, []string{"tests/browser/pay.spec.ts"}},
	} {
		if got := paths(tt.resource, tt.query); !slices.Equal(got, tt.want) {
			t.Errorf("%s with %v = %q, want %q", tt.resource, tt.query, got, tt.want)
		}
	}
	problems := map[string][]string{}
	for _, s := range index[scenario](t, w, srv, engineer, "scenarios", "").Items {
		problems[s.Path] = s.Problems
	}
	for _, s := range index[testSpec](t, w, srv, engineer, "test-specs", "").Items {
		problems[s.Path] = s.Problems
	}
	for path, want := range map[string][]string{"scenarios/binary.md": {"unreadable"}, "scenarios/empty.md": {"no_title"}, "scenarios/pay/card.md": {},
		"tests/browser/large.spec.ts": {"unreadable"}, "tests/browser/pay.spec.ts": {"computed_titles"}} {
		if !slices.Equal(problems[path], want) {
			t.Errorf("problems of %s = %q, want %q", path, problems[path], want)
		}
	}

	base := "/api/v1/projects/" + w.projectID
	srv.Do(t, "GET", base+"/scenarios?classification=happy", engineer.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	srv.Do(t, "GET", base+"/test-specs?tags=smoke", engineer.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	for _, resource := range []string{"scenarios", "test-specs", "test-tags"} {
		srv.Do(t, "GET", "/api/v1/projects/01930000-0000-7000-8000-000000000000/"+resource, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	}
}

// largeComment is more than the index reads of one file.
func largeComment() string {
	line := "// " + string(slices.Repeat([]byte("x"), 1020)) + "\n"
	return string(slices.Repeat([]byte(line), 1100))
}
