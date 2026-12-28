package platform_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

// A turn sees the commits its user chose, says which ones, and refuses to
// start without one.
func TestChatTurnPinsTheCode(t *testing.T) {
	t.Parallel()
	shop, api := support.NewRemote(t), support.NewRemote(t)
	main := shop.Commit(t, "main", "src/login.ts", "main\n")
	feature := shop.Commit(t, "feature/login", "src/login.ts", "feature\n")
	apiMain := api.Commit(t, "main", "main.go", "package main\n")
	stack := support.NewStack(t, localRemotes)
	c := newChatStage(t, stack, stack.Start(t))
	shopRepo, apiRepo := c.register(t, "Shop Frontend", shop.URL, ""), c.register(t, "API", api.URL, "")
	c.tracker.await(t, shopRepo.ID, syncedAt(main))
	c.tracker.await(t, apiRepo.ID, syncedAt(apiMain))
	unsynced := c.register(t, "Legacy", "file:///does/not/exist", "")
	thread := c.thread(t)
	overrides := func(repositoryID, ref string) map[string]any {
		return map[string]any{"branchOverrides": []branchOverride{{repositoryID, ref}}}
	}

	var refused struct {
		Details []struct {
			Field  string
			Errors []string
		}
	}
	res := c.post(t, thread.ID, c.account, "Scan", overrides(shopRepo.ID, "nowhere"))
	res.WantError(t, 409, "REPOSITORY_REFS_UNRESOLVED")
	if err := json.Unmarshal(res.Body, &refused); err != nil {
		t.Fatal(err)
	}
	if d := refused.Details; len(d) != 2 || d[0].Field != "Legacy" || d[1].Field != "Shop Frontend" || !strings.Contains(d[1].Errors[0], `"nowhere"`) {
		t.Errorf("details = %+v, want both repositories by name with a reason", refused.Details)
	}
	c.do(t, "DELETE", "/"+unsynced.ID, nil).Want(t, 204, nil)

	stack.ScriptRunner(t, fake.Script{Match: "Scan", Turn: []fake.Step{
		{Tool: &fake.Tool{Name: "git_log", Input: map[string]any{"repository": "shop-frontend", "limit": 1}}}, {Text: "See shop-frontend/src/login.ts:1"}}})
	var turn chatTurn
	c.post(t, thread.ID, c.account, "Scan", overrides(shopRepo.ID, "feature/login")).Want(t, 201, &turn)
	turn = c.await(t, turn, chatTurn.ended)
	if turn.Status != "completed" || len(turn.Repositories) != 2 {
		t.Fatalf("turn = %+v", turn)
	}
	if r := turn.Repositories[1]; r.RepositoryID != shopRepo.ID || r.Folder != "shop-frontend" || r.Ref != "feature/login" || r.Source != "override" || r.Commit != feature {
		t.Errorf("repository = %+v, want folder shop-frontend at the feature commit", r)
	}
	if r := turn.Repositories[0]; r.Folder != "api" || r.Commit != apiMain || r.Source != "default_branch" {
		t.Errorf("repository = %+v, want folder api at its default branch", r)
	}
	if output := turn.Items[0].Tool.Output; !strings.Contains(output, feature) {
		t.Errorf("git_log shows %q, want the feature commit", output)
	}
	if text := stack.RunnerRequests(t)[0].Files["instructions.md"]; !strings.Contains(text, "/repos/shop-frontend") ||
		!strings.Contains(text, "<folder>/<path>:<first>-<last>") {
		t.Errorf("instructions do not explain citations: %s", text)
	}

	// The override stays with the thread until it is taken back.
	c.srv.Do(t, "GET", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).Want(t, 200, &thread)
	if len(thread.BranchOverrides) != 1 || thread.BranchOverrides[0].Ref != "feature/login" {
		t.Errorf("overrides of the thread = %+v", thread.BranchOverrides)
	}
	if next := c.ask(t, thread.ID, c.account, "Again"); next.Repositories[1].Commit != feature {
		t.Errorf("the next turn saw %+v, want the feature commit", next.Repositories[1])
	}
	c.srv.Do(t, "PATCH", c.threads()+"/"+thread.ID, c.account.AccessToken, map[string]any{"branchOverrides": []branchOverride{}}).Want(t, 200, nil)
	if last := c.ask(t, thread.ID, c.account, "Default"); last.Repositories[1].Commit != main || last.Repositories[1].Source != "default_branch" {
		t.Errorf("without overrides the turn saw %+v, want the main commit", last.Repositories[1])
	}
	c.post(t, thread.ID, c.account, "Elsewhere", overrides(unknownID, "main")).WantError(t, 400, "VALIDATION_FAILED")

	// An override of a deleted repository does not block the thread.
	c.srv.Do(t, "PATCH", c.threads()+"/"+thread.ID, c.account.AccessToken, overrides(apiRepo.ID, "main")).Want(t, 200, nil)
	c.do(t, "DELETE", "/"+apiRepo.ID, nil).Want(t, 204, nil)
	if turn := c.ask(t, thread.ID, c.account, "Without it"); turn.Status != "completed" || len(turn.Repositories) != 1 {
		t.Errorf("turn = %+v, want it with the remaining repository", turn)
	}
}

// A thread is reachable through its own Project only.
func TestChatThreadsBelongToTheirProject(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Secret plans")
	other := createProject(t, c.srv, c.account, "other")
	foreign := createEnvironment(t, c.srv, c.account, other, environmentInput("dev"))
	elsewhere := "/api/v1/projects/" + other.ID + "/chat-threads/" + thread.ID

	for _, request := range []struct {
		method, path string
		body         any
	}{
		{"GET", "", nil}, {"PATCH", "", map[string]any{"title": "Mine"}}, {"DELETE", "", nil},
		{"GET", "/turns", nil}, {"GET", "/turns/" + turn.ID, nil}, {"POST", "/turns", map[string]any{"prompt": "Hi", "authProfileId": c.profile.ID}},
		{"POST", "/cancel", nil}, {"POST", "/event-links", nil}, {"GET", "/events", nil},
	} {
		c.srv.Do(t, request.method, elsewhere+request.path, c.account.AccessToken, request.body).WantError(t, 404, "NOT_FOUND")
	}
	// Nor is a turn through another thread.
	c.srv.Do(t, "GET", c.threads()+"/"+c.thread(t).ID+"/turns/"+turn.ID, c.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	c.post(t, thread.ID, c.account, "There", map[string]any{"targetEnvironmentId": foreign.ID}).WantError(t, 400, "VALIDATION_FAILED")
	c.srv.Do(t, "POST", c.threads(), c.account.AccessToken, map[string]any{"targetEnvironmentId": foreign.ID}).WantError(t, 400, "VALIDATION_FAILED")
	c.srv.Do(t, "GET", "/api/v1/projects/"+unknownID+"/chat-threads", c.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	events := c.threads() + "/" + thread.ID + "/events"
	c.srv.Do(t, "GET", events, "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	var link struct{ URL string }
	c.srv.Do(t, "POST", c.threads()+"/"+thread.ID+"/event-links", c.account.AccessToken, nil).Want(t, 201, &link)
	c.srv.Do(t, "GET", strings.Replace(link.URL, thread.ID, c.thread(t).ID, 1), "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")

	// The threads go with their Project.
	c.srv.Do(t, "DELETE", "/api/v1/projects/"+c.project.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	c.srv.Do(t, "GET", events, c.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}

func TestManageChatThreads(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	since := support.AuditClock()
	first, second, third := c.thread(t), c.thread(t), c.thread(t)
	viewer := c.member(t, c.srv.SignIn(t, biz.RoleViewer))

	stream := c.watch(t, first.ID, viewer, "")
	c.srv.Do(t, "PATCH", c.threads()+"/"+first.ID, c.account.AccessToken, map[string]any{"title": "  Login review "}).Want(t, 200, &first)
	if first.Title != "Login review" {
		t.Errorf("title = %q", first.Title)
	}
	if event := stream.take(t, 1)[0]; event.Type != "thread" {
		t.Errorf("event = %+v, want the change of the thread", event)
	}
	c.srv.Do(t, "PATCH", c.threads()+"/"+first.ID, c.account.AccessToken, map[string]any{"title": "  "}).WantError(t, 400, "VALIDATION_FAILED")
	c.ask(t, second.ID, c.account, "A question")
	c.ask(t, first.ID, c.account, "Keeps its title")

	// The latest activity comes first, over several pages.
	var ids, titles []string
	for page := ""; ; {
		var list struct {
			Items         []chatThread
			NextPageToken string
		}
		c.srv.Do(t, "GET", c.threads()+"?limit=2"+page, viewer.AccessToken, nil).Want(t, 200, &list)
		for _, thread := range list.Items {
			ids, titles = append(ids, thread.ID), append(titles, thread.Title)
		}
		if list.NextPageToken == "" {
			break
		}
		page = "&pageToken=" + list.NextPageToken
	}
	if !slices.Equal(ids, []string{first.ID, second.ID, third.ID}) || !slices.Equal(titles, []string{"Login review", "A question", ""}) {
		t.Errorf("threads = %v %q, want the latest first", ids, titles)
	}
	c.srv.Do(t, "GET", c.threads()+"?pageToken=x", viewer.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")

	for _, body := range []map[string]any{
		{}, {"targetEnvironmentId": "x"},
		{"targetEnvironmentId": c.environment, "branchOverrides": []branchOverride{{unknownID, "main"}}},
		{"targetEnvironmentId": c.environment, "branchOverrides": []branchOverride{{unknownID, "main"}, {unknownID, "dev"}}},
	} {
		c.srv.Do(t, "POST", c.threads(), c.account.AccessToken, body).WantError(t, 400, "VALIDATION_FAILED")
	}
	c.post(t, first.ID, c.account, " \n ", nil).WantError(t, 400, "VALIDATION_FAILED")
	c.post(t, first.ID, c.account, strings.Repeat("x", 200_001), nil).WantError(t, 400, "VALIDATION_FAILED")

	// A thread outlives its Target Environment and asks for another one.
	c.srv.Do(t, "DELETE", environmentsPath(c.project)+"/"+c.environment, c.account.AccessToken, nil).Want(t, 204, nil)
	c.post(t, first.ID, c.account, "Where?", nil).WantError(t, 400, "VALIDATION_FAILED")
	next := createEnvironment(t, c.srv, c.account, c.project, environmentInput("stg"))
	var turn chatTurn
	c.post(t, first.ID, c.account, "There", map[string]any{"targetEnvironmentId": next.ID}).Want(t, 201, &turn)
	if turn = c.await(t, turn, chatTurn.ended); turn.Status != "completed" || turn.TargetEnvironmentName != "stg" {
		t.Errorf("turn = %+v, want it in the new environment", turn)
	}

	// Viewers of a deleted thread learn that it is over.
	stream = c.watch(t, first.ID, viewer, "")
	c.srv.Do(t, "DELETE", c.threads()+"/"+first.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	for last := ""; last != "deleted"; {
		event, ok := stream.next()
		if !ok {
			t.Fatal("the stream ended without the final event")
		}
		last = event.Type
	}
	stream.wantEnd(t)
	c.srv.Do(t, "GET", c.threads()+"/"+first.ID, viewer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	var actions []string
	for _, event := range stack.State.AuditEvents(t, since) {
		if !strings.HasPrefix(event.Action, "chat_") || event.Outcome != "success" {
			continue
		}
		actions = append(actions, event.Action)
		if event.Actor != c.account.ID || event.TargetType != "chat_thread" || strings.Contains(event.Details, "question") {
			t.Errorf("audit event = %+v, want the user on a chat thread without the prompt", event)
		}
	}
	want := []string{"chat_thread.create", "chat_thread.create", "chat_thread.create", "chat_thread.update",
		"chat_turn.send", "chat_turn.send", "chat_turn.send", "chat_thread.delete"}
	if !slices.Equal(actions, want) {
		t.Errorf("audited %v, want %v", actions, want)
	}
}
