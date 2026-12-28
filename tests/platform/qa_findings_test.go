package platform_test

import (
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

// qaFinding is a QA Finding as the API returns it.
type qaFinding struct {
	ID, ProjectID, Title, Severity, Status, Description string
	Steps                                               []string
	Environment                                         *struct{ ID, Name, WebBaseURL, APIBaseURL string }
	TestRun                                             *struct {
		ID, Mode, Status string
		Available        bool
	}
	Artifacts                        []findingArtifact
	CodeReferences                   []codeReference
	Origin, ChatThreadID, ChatTurnID string
	CreatedBy                        chatUser
	CreatedAt, UpdatedAt             time.Time
}

type findingArtifact struct {
	ID, Kind, Name string
	Available      bool
}

type codeReference struct {
	RepositoryID, RepositoryName, Branch, Commit, Path string
	StartLine, EndLine                                 int
	Excerpt                                            string
	ExcerptTruncated, Available                        bool
}

func findingsPath(p project) string { return "/api/v1/projects/" + p.ID + "/qa-findings" }

// findingInput returns a request for a finding. fields adds to it or replaces
// parts of it.
func findingInput(fields map[string]any) map[string]any {
	input := map[string]any{"title": "Login accepts an expired token", "severity": "high"}
	for name, value := range fields {
		input[name] = value
	}
	return input
}

func (tr tracker) report(t *testing.T, fields map[string]any) qaFinding {
	t.Helper()
	var f qaFinding
	tr.srv.Do(t, "POST", findingsPath(tr.project), tr.account.AccessToken, findingInput(fields)).Want(t, 201, &f)
	return f
}

func (tr tracker) finding(t *testing.T, id string) qaFinding {
	t.Helper()
	var f qaFinding
	tr.srv.Do(t, "GET", findingsPath(tr.project)+"/"+id, tr.account.AccessToken, nil).Want(t, 200, &f)
	return f
}

func (tr tracker) changeFinding(t *testing.T, id string, fields map[string]any) support.Response {
	t.Helper()
	return tr.srv.Do(t, "PATCH", findingsPath(tr.project)+"/"+id, tr.account.AccessToken, fields)
}

func (tr tracker) exportFinding(t *testing.T, id string) string {
	t.Helper()
	var export struct{ Filename, Markdown string }
	tr.srv.Do(t, "GET", findingsPath(tr.project)+"/"+id+"/export", tr.account.AccessToken, nil).Want(t, 200, &export)
	if export.Filename != "qa-finding-"+id+".md" {
		t.Errorf("filename = %q", export.Filename)
	}
	return export.Markdown
}

// Users who change different parts at the same time all succeed.
func TestQAFindingChangesDoNotOverwriteEachOther(t *testing.T) {
	t.Parallel()
	tr := newTracker(t, support.NewStack(t, nil).Start(t))
	f := tr.report(t, nil)
	var wg sync.WaitGroup
	for _, fields := range []map[string]any{
		{"title": "Renamed"}, {"description": "Explained"}, {"severity": "low"}, {"status": "dismissed"}, {"steps": []string{"Sign in"}},
	} {
		wg.Go(func() {
			if res := tr.changeFinding(t, f.ID, fields); res.Status != 200 {
				t.Errorf("change of %v = %d %s", fields, res.Status, res.Body)
			}
		})
	}
	wg.Wait()
	got := tr.finding(t, f.ID)
	want := f
	want.Title, want.Description, want.Severity, want.Status, want.Steps = "Renamed", "Explained", "low", "dismissed", []string{"Sign in"}
	want.UpdatedAt = got.UpdatedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("finding = %+v, want %+v", got, want)
	}
}

// wantFieldError requires a validation error of exactly this field.
func wantFieldError(t *testing.T, res support.Response, field string) {
	t.Helper()
	var problem struct{ Details []struct{ Field string } }
	res.Want(t, 400, &problem)
	if len(problem.Details) != 1 || problem.Details[0].Field != field {
		t.Errorf("response = %s, want an error of %s alone", res.Body, field)
	}
}

func TestQAFindingLifecycle(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	tr := newTracker(t, srv)
	stg := tr.environment(t, "stg")
	viewer := tr.member(t, srv.SignIn(t, biz.RoleViewer))

	created := tr.report(t, map[string]any{"description": " The token\r\nworks for a day.\x1b[0m ", "steps": []string{"Sign in", "Wait an hour"}, "targetEnvironmentId": stg.id})
	if created.Status != "open" || created.Origin != "user" || created.ProjectID != tr.project.ID || created.CreatedBy.ID != tr.account.ID ||
		created.Description != "The token\nworks for a day.[0m" || !reflect.DeepEqual(created.Steps, []string{"Sign in", "Wait an hour"}) ||
		created.Environment == nil || created.Environment.Name != "stg" || created.Environment.WebBaseURL != "https://stg.acme.test" ||
		created.TestRun != nil || len(created.Artifacts)+len(created.CodeReferences) != 0 || created.ChatThreadID != "" {
		t.Errorf("created finding = %+v", created)
	}
	if read := tr.finding(t, created.ID); !reflect.DeepEqual(read, created) {
		t.Errorf("read finding = %+v, want %+v", read, created)
	}
	minor := tr.report(t, map[string]any{"title": "100% off_by one", "severity": "low", "status": "draft"})

	for _, list := range []struct {
		query string
		total int
		want  []string
	}{
		{"", 2, []string{minor.ID, created.ID}},
		{"?limit=1&page=2", 2, []string{created.ID}},
		{"?severity=high", 1, []string{created.ID}},
		{"?status=draft", 1, []string{minor.ID}},
		{"?severity=high&status=draft", 0, []string{}},
		{"?search=EXPIRED", 1, []string{created.ID}},
		{"?search=" + url.QueryEscape("% off_"), 1, []string{minor.ID}},
	} {
		var page struct {
			Items []struct{ ID string }
			Total int
		}
		srv.Do(t, "GET", findingsPath(tr.project)+list.query, viewer.AccessToken, nil).Want(t, 200, &page)
		got := []string{}
		for _, item := range page.Items {
			got = append(got, item.ID)
		}
		if !reflect.DeepEqual(got, list.want) || page.Total != list.total {
			t.Errorf("findings%s = %v of %d, want %v of %d", list.query, got, page.Total, list.want, list.total)
		}
	}

	tr.changeFinding(t, created.ID, map[string]any{"status": "resolved", "steps": []string{}, "targetEnvironmentId": ""}).Want(t, 200, nil)
	changed := tr.finding(t, created.ID)
	want := created
	want.Status, want.Steps, want.Environment, want.UpdatedAt = "resolved", []string{}, nil, changed.UpdatedAt
	if !reflect.DeepEqual(changed, want) || !changed.UpdatedAt.After(created.UpdatedAt) {
		t.Errorf("changed finding = %+v, want %+v", changed, want)
	}

	// A viewer reads and exports only.
	path := findingsPath(tr.project) + "/" + created.ID
	srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", path+"/export", viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "POST", findingsPath(tr.project), viewer.AccessToken, findingInput(nil)).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", path, viewer.AccessToken, map[string]string{"status": "open"}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "DELETE", path, viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")

	other := createProject(t, srv, tr.account, "billing")
	foreign := findingsPath(other) + "/" + created.ID
	srv.Do(t, "GET", foreign, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", foreign+"/export", tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "PATCH", foreign, tr.account.AccessToken, map[string]string{"status": "open"}).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", foreign, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	missing := findingsPath(project{ID: unknownID})
	srv.Do(t, "GET", missing, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", missing, tr.account.AccessToken, findingInput(nil)).WantError(t, 404, "NOT_FOUND")

	srv.Do(t, "DELETE", path, tr.account.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", path, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
}

func TestQAFindingValidation(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	tr := newTracker(t, srv)
	long := func(n int) string { return strings.Repeat("x", n) }
	reference := func(field string, value any) map[string]any {
		r := map[string]any{"repositoryId": unknownID, "path": "a", "startLine": 1}
		r[field] = value
		return map[string]any{"codeReferences": []any{r}}
	}
	for name, c := range map[string]struct {
		fields map[string]any
		field  string
	}{
		"no title":         {map[string]any{"title": ""}, "title"},
		"invisible title":  {map[string]any{"title": " \n\u202e"}, "title"},
		"long title":       {map[string]any{"title": long(201)}, "title"},
		"severity":         {map[string]any{"severity": "urgent"}, "severity"},
		"status":           {map[string]any{"status": "closed"}, "status"},
		"long description": {map[string]any{"description": long(10001)}, "description"},
		"blank step":       {map[string]any{"steps": []string{"Sign in", " \n "}}, "steps.1"},
		"environment":      {map[string]any{"targetEnvironmentId": unknownID}, "targetEnvironmentId"},
		"test run":         {map[string]any{"testRunId": unknownID}, "testRunId"},
		"artifact, no run": {map[string]any{"artifactIds": []string{unknownID}}, "artifactIds.0"},
		"repository":       {reference("path", "a"), "codeReferences.0.repositoryId"},
		"line":             {reference("startLine", 0), "codeReferences.0.startLine"},
		"revision":         {reference("commit", "HEAD~1"), "codeReferences.0.commit"},
	} {
		t.Run(name, func(t *testing.T) {
			wantFieldError(t, srv.Do(t, "POST", findingsPath(tr.project), tr.account.AccessToken, findingInput(c.fields)), c.field)
		})
	}
	f := tr.report(t, nil)
	wantFieldError(t, tr.changeFinding(t, f.ID, map[string]any{"title": "\u2066"}), "title")
	wantFieldError(t, tr.changeFinding(t, f.ID, map[string]any{"testRunId": "x"}), "testRunId")
}

func TestQAFindingPinsCode(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	first := remote.Commit(t, "main", "README.md", "# Start\n")
	remote.Commit(t, "deadbeef", "README.md", "# Named like a commit\n")
	source := "one\n```\n<b>three</b>\n" + strings.Repeat("filler\n", 60)
	scanned := remote.Commit(t, "feature/login", "src/log in.ts", source)
	tip := remote.Commit(t, "main", "src/app.ts", "alpha\nbeta\n")
	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Web `app`", remote.URL, "").ID
	tr.await(t, repo, syncedAt(tip))
	reference := func(path string, start, end int, fields ...string) map[string]any {
		r := map[string]any{"repositoryId": repo, "path": path, "startLine": start, "endLine": end}
		for i := 0; i < len(fields); i += 2 {
			r[fields[i]] = fields[i+1]
		}
		return r
	}

	f := tr.report(t, map[string]any{"codeReferences": []any{
		reference("src/app.ts", 2, 0),
		reference("src/log in.ts", 1, 3, "branch", "feature/login"),
		reference("src/log in.ts", 2, 60, "commit", scanned[:10]),
		reference("README.md", 1, 1, "branch", "main", "commit", first),
		reference("src/log in.ts", 1, 1, "branch", "main", "commit", scanned),
	}})
	want := []codeReference{
		{repo, "Web `app`", "main", tip, "src/app.ts", 2, 2, "beta", false, true},
		{repo, "Web `app`", "feature/login", scanned, "src/log in.ts", 1, 3, "one\n```\n<b>three</b>", false, true},
		{repo, "Web `app`", "", scanned, "src/log in.ts", 2, 60, "```\n<b>three</b>" + strings.Repeat("\nfiller", 38), true, true},
		{repo, "Web `app`", "main", first, "README.md", 1, 1, "# Start", false, true},
		{repo, "Web `app`", "", scanned, "src/log in.ts", 1, 1, "one", false, true}, // It is not on main.
	}
	if !reflect.DeepEqual(f.CodeReferences, want) {
		t.Errorf("references = %+v, want %+v", f.CodeReferences, want)
	}

	for name, c := range map[string]struct {
		reference map[string]any
		field     string
	}{
		"path":          {reference("src/gone.ts", 1, 1), "path"},
		"folder":        {reference("src", 1, 1), "path"},
		"outside":       {reference("../src/app.ts", 1, 1), "path"},
		"end of file":   {reference("src/app.ts", 2, 3), "endLine"},
		"reversed":      {reference("src/app.ts", 2, 1), "endLine"},
		"branch":        {reference("src/app.ts", 1, 1, "branch", "gone"), "branch"},
		"commit":        {reference("src/app.ts", 1, 1, "commit", strings.Repeat("a", 40)), "commit"},
		"branch as SHA": {reference("README.md", 1, 1, "commit", "deadbeef"), "commit"},
		"SHA as branch": {reference("src/app.ts", 1, 1, "branch", tip), "branch"},
	} {
		t.Run(name, func(t *testing.T) {
			response := tr.srv.Do(t, "POST", findingsPath(tr.project), tr.account.AccessToken, findingInput(map[string]any{"codeReferences": []any{c.reference}}))
			wantFieldError(t, response, "codeReferences.0."+c.field)
		})
	}

	// Another Project cannot reference the repository.
	other := createProject(t, tr.srv, tr.account, "billing")
	wantFieldError(t, tr.srv.Do(t, "POST", findingsPath(other), tr.account.AccessToken,
		findingInput(map[string]any{"codeReferences": []any{reference("src/app.ts", 1, 1)}})), "codeReferences.0.repositoryId")

	// The branch goes away, and later the repository does.
	support.Git(t, remote.Dir, "branch", "-D", "feature/login")
	moved := remote.Commit(t, "main", "src/app.ts", "rewritten\n")
	tr.sync(t, repo)
	tr.await(t, repo, syncedAt(moved))
	tr.do(t, "DELETE", "/"+repo, nil).Want(t, 204, nil)
	for i := range want {
		want[i].Available = false
	}
	if kept := tr.finding(t, f.ID); !reflect.DeepEqual(kept.CodeReferences, want) {
		t.Errorf("references after the deletion = %+v, want %+v", kept.CodeReferences, want)
	}
	markdown := tr.exportFinding(t, f.ID)
	for _, part := range []string{"``Web `app`@" + scanned + " src/log in.ts:1-3`` on branch `feature/login`", "````ts\none\n```\n<b>three</b>\n````\n"} {
		if !strings.Contains(markdown, part) {
			t.Errorf("export lacks %q:\n%s", part, markdown)
		}
	}
	if strings.Contains(markdown, "/explorer?") {
		t.Errorf("export links to a deleted repository:\n%s", markdown)
	}

	// What the finding has can stay, but nothing new can point there.
	keep := reference("src/log in.ts", 1, 3, "branch", "feature/login", "commit", scanned)
	tr.changeFinding(t, f.ID, map[string]any{"codeReferences": []any{keep}}).Want(t, 200, &f)
	if !reflect.DeepEqual(f.CodeReferences, want[1:2]) {
		t.Errorf("kept references = %+v, want %+v", f.CodeReferences, want[1:2])
	}
	keep["endLine"] = 2
	wantFieldError(t, tr.changeFinding(t, f.ID, map[string]any{"codeReferences": []any{keep}}), "codeReferences.0.repositoryId")
}

func TestQAFindingEvidence(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev, stg := tr.environment(t, "dev"), tr.environment(t, "stg")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{writeStep("report.json", "{}"), writeStep("test-results/a/shot.txt", "x")}})
	run := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	other := stg.awaitRun(t, stg.launch(t, nil).ID, finished)
	evidence, foreign := dev.artifacts(t, run.ID), stg.artifacts(t, other.ID)
	if len(evidence) < 2 || len(foreign) == 0 {
		t.Fatalf("artifacts = %+v and %+v", evidence, foreign)
	}

	f := tr.report(t, map[string]any{"testRunId": run.ID, "artifactIds": []string{evidence[1].ID, evidence[0].ID}})
	want := []findingArtifact{{evidence[1].ID, evidence[1].Kind, evidence[1].Name, true}, {evidence[0].ID, evidence[0].Kind, evidence[0].Name, true}}
	if f.TestRun == nil || f.TestRun.ID != run.ID || f.TestRun.Status != run.Status || f.TestRun.Mode != "api_only" || !f.TestRun.Available ||
		f.Environment == nil || f.Environment.ID != dev.id || !reflect.DeepEqual(f.Artifacts, want) {
		t.Errorf("finding = %+v, want artifacts %+v", f, want)
	}

	wantFieldError(t, tr.changeFinding(t, f.ID, map[string]any{"artifactIds": []string{evidence[0].ID, foreign[0].ID}}), "artifactIds.1")
	wantFieldError(t, tr.changeFinding(t, f.ID, map[string]any{"targetEnvironmentId": stg.id}), "targetEnvironmentId")
	billing := createProject(t, tr.srv, tr.account, "billing")
	for field, value := range map[string]string{"testRunId": run.ID, "targetEnvironmentId": dev.id} {
		wantFieldError(t, tr.srv.Do(t, "POST", findingsPath(billing), tr.account.AccessToken, findingInput(map[string]any{field: value})), field)
	}

	// The evidence expires and the environment is deleted. What it was stays,
	// also through an edit.
	if err := stack.Artifacts(t).Delete(t.Context(), evidence[1].ID); err != nil {
		t.Fatal(err)
	}
	tr.srv.Do(t, "DELETE", environmentsPath(tr.project)+"/"+dev.id, tr.account.AccessToken, nil).Want(t, 204, nil)
	tr.changeFinding(t, f.ID, map[string]any{"artifactIds": []string{evidence[1].ID}}).Want(t, 200, &f)
	want = want[:1]
	want[0].Available = false
	if !reflect.DeepEqual(f.Artifacts, want) || f.Environment.ID != "" || f.Environment.Name != "dev" {
		t.Errorf("finding with expired evidence = %+v", f)
	}
	markdown := tr.exportFinding(t, f.ID)
	link := "[`" + run.ID + "`](http://localhost:3000/projects/" + tr.project.ID + "/test-runs/" + run.ID + ")"
	for _, part := range []string{link, "`" + evidence[1].Name + "` (no longer stored)", "`https://dev.acme.test`"} {
		if !strings.Contains(markdown, part) {
			t.Errorf("export lacks %q:\n%s", part, markdown)
		}
	}

	// Another run takes its environment along and drops the former evidence.
	tr.changeFinding(t, f.ID, map[string]any{"testRunId": other.ID}).Want(t, 200, &f)
	if f.TestRun.ID != other.ID || f.Environment.ID != stg.id || len(f.Artifacts) != 0 {
		t.Errorf("finding with another run = %+v", f)
	}
	tr.changeFinding(t, f.ID, map[string]any{"testRunId": ""}).Want(t, 200, &f)
	if f.TestRun != nil || f.Environment.ID != stg.id {
		t.Errorf("finding without a run = %+v", f)
	}
}

// A role that cannot read code or Test Runs learns nothing about them by
// linking a finding to them.
func TestQAFindingLinksNeedTheirPermissions(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, "qa_findings:read", "qa_findings:create", "qa_findings:update")
	f := tr.report(t, nil)
	for name, link := range map[string]map[string]any{
		"code":     {"codeReferences": []any{map[string]any{"repositoryId": unknownID, "path": "a", "startLine": 1}}},
		"test run": {"testRunId": unknownID},
	} {
		t.Run(name, func(t *testing.T) {
			tr.changeFinding(t, f.ID, link).WantError(t, 403, "AUTH_FORBIDDEN")
			tr.srv.Do(t, "POST", findingsPath(tr.project), tr.account.AccessToken, findingInput(link)).WantError(t, 403, "AUTH_FORBIDDEN")
		})
	}
}

func TestQAFindingExport(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "src/login.ts", "function login() {\n  return true\n}\n")
	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	stg := tr.environment(t, "stg")
	repo := tr.register(t, "web-app", remote.URL, "").ID
	tr.await(t, repo, syncedAt(commit))
	dashboard := "http://localhost:3000/projects/" + tr.project.ID

	plain := tr.report(t, map[string]any{"description": "Any token works.\nEven an old one.\n\nExpected: 401.", "steps": []string{"Open /login", "Send an old token"},
		"targetEnvironmentId": stg.id, "codeReferences": []any{map[string]any{"repositoryId": repo, "path": "src/login.ts", "startLine": 1, "endLine": 2}}})
	want := strings.Join([]string{
		"# Login accepts an expired token",
		"",
		"- **Severity:** High",
		"- **Status:** Open",
		"- **Environment:** stg (web `https://stg.acme.test`, API `https://api.stg.acme.test/v1`)",
		"- **QA Finding:** [`" + plain.ID + "`](" + dashboard + "/qa-findings/" + plain.ID + ")",
		"",
		"## Description",
		"",
		"Any token works.  ",
		"Even an old one.",
		"",
		"Expected: 401.",
		"",
		"## Steps to reproduce",
		"",
		"1. Open /login",
		"2. Send an old token",
		"",
		"## Code",
		"",
		"[`web-app@" + commit + " src/login.ts:1-2`](" + dashboard + "/explorer?line=1-2&path=src%2Flogin.ts&ref=" + commit + "&repo=" + repo + ") on branch `main`",
		"",
		"```ts",
		"function login() {",
		"  return true",
		"```",
		"",
	}, "\n")
	if got := tr.exportFinding(t, plain.ID); got != want {
		t.Errorf("export =\n%s\nwant\n%s", got, want)
	}

	// None of this may become a heading, a link, an image, HTML, a list, a
	// table, a code block or a mention of a user in the issue tracker.
	hostile := tr.report(t, map[string]any{
		"title": "Broken\n# [x](javascript:alert(1)) <img src=x> `a`",
		"description": strings.Join([]string{"```", "# Heading", "<script>alert(1)</script>\r> quote", "---", "=", "- item", "+ item", "12) item", "    code",
			"![i](http://evil.test/a_b) www.evil.test &lt; $x$ @octocat, @smoke/x a@b.c", "", "", "| a | b |"}, "\n"),
		"steps": []string{"one\n\n2. two\n# three", "~~~\n*bold* \\` _x_"},
	})
	want = strings.Join([]string{
		`# Broken # \[x\](javascript:alert(1)) \<img src=x\> \` + "`a\\`",
		"",
		"- **Severity:** High",
		"- **Status:** Open",
		"- **QA Finding:** [`" + hostile.ID + "`](" + dashboard + "/qa-findings/" + hostile.ID + ")",
		"",
		"## Description",
		"",
		"\\`\\`\\`  ",
		`\# Heading  `,
		`\<script\>alert(1)\</script\>  `,
		`\> quote  `,
		`\---  `,
		`\=  `,
		`\- item  `,
		`\+ item  `,
		`12\) item  `,
		`code  `,
		"!\\[i\\](http\\://evil.test/a\\_b) www\\.evil.test \\&lt; \\$x\\$ `@octocat`, `@smoke/x` a@b.c",
		"",
		`\| a \| b \|`,
		"",
		"## Steps to reproduce",
		"",
		"1. one",
		"",
		`   2\. two  `,
		`   \# three`,
		`2. \~\~\~  `,
		"   \\*bold\\* \\\\\\` \\_x\\_",
		"",
	}, "\n")
	if got := tr.exportFinding(t, hostile.ID); got != want {
		t.Errorf("export =\n%s\nwant\n%s", got, want)
	}
}
