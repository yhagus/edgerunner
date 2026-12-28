package platform_test

import (
	"net/url"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// assetCommit is a QA Asset commit as the API returns it.
type assetCommit struct {
	SHA, ParentSHA, Message, ChatThreadID, RevertedSHA string
	Author                                             userRef
}

func (c chatStage) assetCommits(t *testing.T, by support.Account) []assetCommit {
	t.Helper()
	var history struct{ Items []assetCommit }
	c.srv.Do(t, "GET", "/api/v1/projects/"+c.project.ID+"/qa-assets/commits", by.AccessToken, nil).Want(t, 200, &history)
	return history.Items
}

// What an agent makes is shared, but only the creator of the Chat Thread learns
// that it comes from there.
func TestSharedResultsHideTheChatThread(t *testing.T) {
	t.Parallel()
	const prompt, title = "Zanzibar merger plans", "Marmalade title"
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	owner := c.account
	creator := c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	c.account = creator
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), view(protocol.Answer{Title: "Shop"})}})
	stack.ScriptRunner(t, fake.Script{Match: "Zanzibar", Turn: []fake.Step{
		{Write: &fake.File{Path: "tests/api/new.spec.ts", Content: "// test\n"}},
		explore(map[string]any{"close": true, "steps": []map[string]any{{"action": "press", "key": "Enter"}}}),
		platformTool("create_qa_finding_draft", findingInput(nil)),
	}})
	thread := c.thread(t)
	c.srv.Do(t, "PATCH", c.threads()+"/"+thread.ID, creator.AccessToken, map[string]string{"title": title}).Want(t, 200, nil)
	turn := c.ask(t, thread.ID, creator, prompt)
	if turn.Status != "completed" || turn.Assets.CommitSha == "" {
		t.Fatalf("turn = %+v", turn)
	}
	// Somebody else's usage in the same Project adds to the shared totals.
	c.account = owner
	c.ask(t, c.thread(t).ID, owner, "Hello")
	c.account = creator

	run := c.runsOf(t, thread.ID)[0]
	drafts := c.draftsOf(t, thread.ID)
	if len(drafts) != 1 || drafts[0].ChatTurnID != turn.ID || run.ChatThreadID != thread.ID {
		t.Fatalf("the creator sees the finding %+v of the run %+v, want both to name the thread", drafts, run)
	}
	if commit := c.assetCommits(t, creator)[0]; commit.SHA != turn.Assets.CommitSha || commit.ChatThreadID != thread.ID || commit.Author.ID != creator.ID {
		t.Errorf("latest commit for the creator = %+v, want it to name the thread", commit)
	}
	if raw := support.Git(t, stack.Env["QA_ASSET_ROOT"]+"/"+c.project.ID, "cat-file", "commit", "main"); strings.Contains(raw, thread.ID) || strings.Contains(raw, "Zanzibar") {
		t.Errorf("the stored commit gives the conversation away:\n%s", raw)
	}

	root := "/api/v1/projects/" + c.project.ID
	runPath, findingPath := testRunsPath(c.project)+"/"+run.ID, findingsPath(c.project)+"/"+drafts[0].ID
	shared := []string{root + "/qa-assets/commits", root + "/qa-assets/commits/" + turn.Assets.CommitSha, testRunsPath(c.project), runPath, runPath + "/results",
		runPath + "/artifacts", findingsPath(c.project), findingPath, findingPath + "/export",
		"/api/v1/usage", "/api/v1/usage?groupBy=user", "/api/v1/usage?groupBy=chat_thread"}
	filtered := []string{testRunsPath(c.project) + "?chatThreadId=", testRunsPath(c.project) + "?mode=exploratory&chatThreadId=",
		"/api/v1/usage?chatThreadIds=", "/api/v1/usage?groupBy=user&chatThreadIds=", "/api/v1/usage?groupBy=chat_thread&chatThreadIds="}
	for name, other := range map[string]support.Account{
		"the Project Owner":               owner,
		"an invited administrator":        c.member(t, c.srv.NewAccount(t, biz.RoleAdmin)),
		"a viewer":                        c.member(t, c.srv.SignIn(t, biz.RoleViewer)),
		"an administrator on the outside": c.srv.SignIn(t, biz.RoleAdmin),
	} {
		for _, path := range shared {
			if strings.HasPrefix(path, "/api/v1/usage") && !strings.Contains(name, "administrator") && name != "the Project Owner" {
				continue // It takes usage:read.
			}
			got := c.srv.Do(t, "GET", path, other.AccessToken, nil)
			if got.Status != 200 {
				t.Errorf("GET %s as %s = %d %s, want the shared result", path, name, got.Status, got.Body)
			}
			for _, private := range []string{thread.ID, turn.ID, "Zanzibar", "Marmalade", "agent-transcript"} {
				if strings.Contains(string(got.Body), private) {
					t.Errorf("GET %s as %s gives %s away: %s", path, name, private, got.Body)
				}
			}
		}
		// A filter does not tell a thread of somebody else from none.
		for _, path := range filtered {
			theirs, unknown := c.srv.Do(t, "GET", path+thread.ID, other.AccessToken, nil), c.srv.Do(t, "GET", path+unknownID, other.AccessToken, nil)
			if theirs.Status != unknown.Status || string(theirs.Body) != string(unknown.Body) {
				t.Errorf("GET %s as %s = %d %s for the thread, but %d %s for an unknown one", path, name, theirs.Status, theirs.Body, unknown.Status, unknown.Body)
			}
		}
	}

	// The creator keeps the filters. Without the permission to read chats they
	// are like anybody else.
	byThread := url.Values{"groupBy": {"chat_thread"}, "chatThreadIds": {thread.ID}}
	if report := usage(t, c.srv, creator, byThread); len(report.Items) != 1 || report.Items[0].ID != thread.ID || report.Items[0].Name != title || report.Totals.Turns != 1 {
		t.Errorf("usage of the thread for its creator = %+v", report)
	}
	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, "usage:read", "test_runs:read", "qa_assets:read", "qa_findings:read")
	if report := usage(t, c.srv, creator, byThread); len(report.Items) != 0 || report.Totals.Turns != 0 {
		t.Errorf("usage without chat_threads:read = %+v, want none", report)
	}
	if runs := c.runsOf(t, thread.ID); len(runs) != 0 {
		t.Errorf("runs of the thread without chat_threads:read = %+v, want none", runs)
	}
	if commit := c.assetCommits(t, creator)[0]; commit.ChatThreadID != "" {
		t.Errorf("commit without chat_threads:read = %+v", commit)
	}
	if got := c.target().run(t, run.ID); got.ChatThreadID != "" {
		t.Errorf("run without chat_threads:read names the thread %s", got.ChatThreadID)
	}
	if got := c.finding(t, drafts[0].ID); got.ChatThreadID != "" || got.ChatTurnID != "" {
		t.Errorf("finding without chat_threads:read = %+v", got)
	}
}

// Usage keeps its totals: what others spent in their threads is one group per
// Project.
func TestUsageAddsUpTheThreadsOfOthers(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	owner, colleague := c.account, c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	mine := c.thread(t)
	c.ask(t, mine.ID, owner, "Mine")
	c.account = colleague
	for range 2 {
		c.ask(t, c.thread(t).ID, colleague, "Theirs")
	}
	admin := c.srv.SignIn(t, biz.RoleAdmin)

	report := usage(t, c.srv, owner, url.Values{"groupBy": {"chat_thread"}})
	if len(report.Items) != 2 || report.Total != 2 || report.Totals.Turns != 3 {
		t.Fatalf("usage by thread = %+v, want one's own and the others", report)
	}
	others, own := report.Items[0], report.Items[1] // The most tokens first.
	if others.ID != "" || others.Name != "" || others.Deleted || others.ProjectID != c.project.ID || others.Totals.Turns != 2 {
		t.Errorf("group of the others = %+v", others)
	}
	if own.ID != mine.ID || own.Name != "Mine" || own.ProjectID != c.project.ID || own.Totals.Turns != 1 {
		t.Errorf("group of one's own thread = %+v", own)
	}
	if page := usage(t, c.srv, owner, url.Values{"groupBy": {"chat_thread"}, "limit": {"1"}, "page": {"2"}}); len(page.Items) != 1 || page.Items[0].ID != mine.ID || page.Total != 2 {
		t.Errorf("second page = %+v", page)
	}
	if report := usage(t, c.srv, admin, url.Values{"groupBy": {"chat_thread"}}); len(report.Items) != 1 || report.Items[0].ID != "" || report.Totals.Turns != 3 {
		t.Errorf("usage for an administrator = %+v, want one group", report)
	}
	// A filter with a thread of somebody else leaves only one's own.
	both := url.Values{"chatThreadIds": {mine.ID, c.listThreads(t, colleague, "").Items[0].ID}}
	if report := usage(t, c.srv, owner, both); report.Totals.Turns != 1 {
		t.Errorf("usage of both threads = %+v, want only one's own", report)
	}
}

// The transcript of an exploratory run belongs to the conversation.
func TestAgentTranscriptIsPrivate(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	owner := c.account
	creator := c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	c.account = creator
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{{Stdout: "1. open"}, paint("#ff0000"), view(protocol.Answer{Title: "Shop"})}})
	stack.ScriptRunner(t, fake.Script{Match: "Explore", Turn: []fake.Step{explore(map[string]any{"close": true, "steps": []map[string]any{{"action": "press", "key": "Enter"}}})}})
	thread := c.thread(t)
	if turn := c.ask(t, thread.ID, creator, "Explore"); turn.Status != "completed" {
		t.Fatalf("turn = %+v, %+v", turn, turn.Failure)
	}
	run := c.runsOf(t, thread.ID)[0]
	transcriptIn := func(by support.Account) (transcript testArtifact, others int) {
		t.Helper()
		for _, a := range c.target().as(by).artifacts(t, run.ID) {
			if a.Kind == "agent_log" {
				transcript = a
			} else {
				others++
			}
		}
		return transcript, others
	}
	transcript, others := transcriptIn(creator)
	if transcript.ID == "" || others == 0 {
		t.Fatalf("the creator lists %+v and %d more artifacts", transcript, others)
	}
	file := artifactPath(transcript.ID, transcript.Name)
	c.srv.Do(t, "GET", file, creator.AccessToken, nil).Want(t, 200, nil)
	link := createLink(t, stack, c.srv, creator, transcript.ID)
	c.srv.Do(t, "GET", link, "", nil).Want(t, 200, nil)

	wantHidden := func(who string, by support.Account) {
		t.Helper()
		if found, shared := transcriptIn(by); found.ID != "" || shared != others {
			t.Errorf("%s lists %+v and %d more artifacts, want only the %d shared ones", who, found, shared, others)
		}
		for _, request := range []struct{ method, path, unknown string }{
			{"GET", file, artifactPath(unknownID, transcript.Name)}, {"HEAD", file, artifactPath(unknownID, transcript.Name)},
			{"GET", file + "?download=true", artifactPath(unknownID, transcript.Name)},
			{"POST", "/api/v1/artifacts/" + transcript.ID + "/links", "/api/v1/artifacts/" + unknownID + "/links"},
		} {
			got, unknown := c.srv.Do(t, request.method, request.path, by.AccessToken, nil), c.srv.Do(t, request.method, request.unknown, by.AccessToken, nil)
			if got.Status != 404 || string(got.Body) != string(unknown.Body) {
				t.Errorf("%s %s as %s = %d %s, want it to be unknown", request.method, request.path, who, got.Status, got.Body)
			}
		}
	}
	wantHidden("the Project Owner", owner)
	wantHidden("an invited administrator", c.member(t, c.srv.NewAccount(t, biz.RoleAdmin)))
	wantHidden("a viewer", c.member(t, c.srv.SignIn(t, biz.RoleViewer)))
	wantHidden("an administrator on the outside", c.srv.SignIn(t, biz.RoleAdmin))

	// QA Findings are shared, so it is no evidence for one, not even for its
	// reader.
	for _, by := range []support.Account{creator, owner} {
		body := findingInput(map[string]any{"testRunId": run.ID, "artifactIds": []string{transcript.ID}})
		wantFieldError(t, c.srv.Do(t, "POST", findingsPath(c.project), by.AccessToken, body), "artifactIds.0")
	}

	// A link acts as its user may now, and nobody reads it after the thread.
	stack.State.SetChatThreadCreator(t, thread.ID, owner.ID)
	c.srv.Do(t, "GET", link, "", nil).WantError(t, 404, "NOT_FOUND")
	wantHidden("the former creator", creator)
	c.srv.Do(t, "GET", file, owner.AccessToken, nil).Want(t, 200, nil)
	c.srv.Do(t, "DELETE", c.threads()+"/"+thread.ID, owner.AccessToken, nil).Want(t, 204, nil)
	wantHidden("the last creator, after deleting the thread,", owner)
}

// Findings from before transcripts were private may have one as evidence.
func TestFindingsDropPrivateEvidence(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	f := tr.report(t, nil)
	if _, err := stack.OpenDB(t).ExecContext(t.Context(), `UPDATE qa_findings SET test_run = jsonb_build_object('id', $2::text),
		artifacts = jsonb_build_array(jsonb_build_object('id', $2::text, 'kind', 'agent_log', 'name', 'agent-transcript.txt'),
		jsonb_build_object('id', $2::text, 'kind', 'log', 'name', 'run.log')) WHERE id = $1`, f.ID, unknownID); err != nil {
		t.Fatal(err)
	}
	if got := tr.finding(t, f.ID); len(got.Artifacts) != 1 || got.Artifacts[0].Name != "run.log" {
		t.Errorf("evidence = %+v, want only the log", got.Artifacts)
	}
	if markdown := tr.exportFinding(t, f.ID); strings.Contains(markdown, "transcript") || !strings.Contains(markdown, "run.log") {
		t.Errorf("export:\n%s", markdown)
	}
	var page struct{ Items []struct{ ArtifactCount int } }
	tr.srv.Do(t, "GET", findingsPath(tr.project), tr.account.AccessToken, nil).Want(t, 200, &page)
	if len(page.Items) != 1 || page.Items[0].ArtifactCount != 1 {
		t.Errorf("findings = %+v, want one artifact", page.Items)
	}
}

// Commits used to quote the prompt and name the thread. They stay as they are,
// and nobody gets to read that.
func TestEarlierAgentCommitsAreNeutral(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	p := revertProject{srv: srv, by: srv.SignIn(t, biz.RoleQAEngineer)}
	var path string
	path, p.repository = createAssetProject(t, stack, srv, p.by)
	p.api = path + "/qa-assets"
	p.edit(t, "POST", "notes/a.md", "one\n")
	plain := p.edit(t, "PUT", "notes/a.md", "two\n")
	const prompt = "Zanzibar merger plans"
	// commit stores a commit with the files of another one, as an earlier version
	// of the platform wrote it.
	commit := func(files, message, trailers string) string {
		t.Helper()
		id := support.Git(t, p.repository, "commit-tree", files+"^{tree}", "-p", "main", "-m", message, "-m", "Actor-Id: "+p.by.ID+"\n"+trailers)
		support.Git(t, p.repository, "update-ref", "refs/heads/main", id)
		return id
	}
	before := support.Git(t, p.repository, "rev-parse", "main^")
	turn := commit(before, "Agent turn 3: "+prompt, "Chat-Thread-Id: "+turnThread)
	reverted := commit(plain, `Revert "Agent turn 3: `+prompt+`"`, "Reverts-Commit: "+turn)
	again := commit(before, `Revert "Revert "Agent turn 3: `+prompt+`""`, "Reverts-Commit: "+reverted)
	stored := support.Git(t, p.repository, "rev-list", "main")
	var latest assetCommit
	p.revert(t, again).Want(t, 200, &latest)
	if want := `Revert "Revert "Revert "Agent turn"""`; latest.Message != want || strings.Contains(support.Git(t, p.repository, "cat-file", "commit", "main"), prompt) {
		t.Errorf("new revert = %+v, want %s", latest, want)
	}

	want := map[string]string{turn: "Agent turn", reverted: `Revert "Agent turn"`, again: `Revert "Revert "Agent turn""`, plain: "Update notes/a.md"}
	history := srv.Do(t, "GET", p.api+"/commits", p.by.AccessToken, nil)
	var page struct{ Items []assetCommit }
	history.Want(t, 200, &page)
	seen := map[string]string{}
	for _, item := range page.Items {
		seen[item.SHA] = item.Message
	}
	for id, message := range want {
		one := srv.Do(t, "GET", p.api+"/commits/"+id, p.by.AccessToken, nil)
		var detail struct{ Commit assetCommit }
		one.Want(t, 200, &detail)
		if seen[id] != message || detail.Commit.Message != message || detail.Commit.Author.ID != p.by.ID {
			t.Errorf("message = %q in the history and %+v alone, want %q", seen[id], detail.Commit, message)
		}
		for _, body := range []string{string(history.Body), string(one.Body)} {
			if strings.Contains(body, "Zanzibar") || strings.Contains(body, turnThread) {
				t.Errorf("the API gives the conversation away: %s", body)
			}
		}
	}
	if got := support.Git(t, p.repository, "rev-list", "main~1"); got != stored {
		t.Errorf("the stored history changed:\n%s\nwant\n%s", got, stored)
	}
}
