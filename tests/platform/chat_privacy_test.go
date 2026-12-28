package platform_test

import (
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type chatRequest struct {
	method, path string
	body         any
}

// readOnly reports whether chat_threads:read is enough for the request.
func readOnly(r chatRequest) bool {
	return r.method == "GET" || strings.HasSuffix(r.path, "/event-links")
}

func everything(chatRequest) bool { return true }
func nothing(chatRequest) bool    { return false }

// chatRequests returns a request for each operation on a Chat Thread, the ones
// that change it last. They all succeed for its creator, one after another.
func (c chatStage) chatRequests(threadID, turnID string) []chatRequest {
	thread := c.threads() + "/" + threadID
	return []chatRequest{
		{"GET", thread, nil}, {"GET", thread + "/turns", nil}, {"GET", thread + "/turns/" + turnID, nil},
		{"GET", thread + "/turns/" + turnID + "?includeAttachments=true", nil},
		{"POST", thread + "/event-links", nil}, {"GET", thread + "/events", nil},
		{"POST", thread + "/turns", map[string]any{"prompt": "Go on", "authProfileId": c.profile.ID}},
		{"POST", thread + "/cancel", nil}, {"PATCH", thread, map[string]any{"title": "Mine"}}, {"DELETE", thread, nil},
	}
}

type chatThreadPage struct {
	Items         []chatThread
	NextPageToken string
}

func (c chatStage) listThreads(t *testing.T, by support.Account, query string) chatThreadPage {
	t.Helper()
	var page chatThreadPage
	c.srv.Do(t, "GET", c.threads()+query, by.AccessToken, nil).Want(t, 200, &page)
	return page
}

// wantHidden requires that by gets the same answers about a thread as about one
// that does not exist: 404 where they hold the permission of the request, as
// permitted tells, and 403 elsewhere.
func (c chatStage) wantHidden(t *testing.T, who string, by support.Account, threadID, turnID string, permitted func(chatRequest) bool) {
	t.Helper()
	missing := c.chatRequests(unknownID, turnID)
	for i, request := range c.chatRequests(threadID, turnID) {
		status, code := 404, "NOT_FOUND"
		if !permitted(request) {
			status, code = 403, "AUTH_FORBIDDEN"
		}
		hidden := c.srv.Do(t, request.method, request.path, by.AccessToken, request.body)
		unknown := c.srv.Do(t, missing[i].method, missing[i].path, by.AccessToken, missing[i].body)
		if hidden.Status != status || !strings.Contains(string(hidden.Body), code) || string(hidden.Body) != string(unknown.Body) {
			t.Errorf("%s %s as %s = %d %s, want %d as for an unknown thread %s", request.method, request.path, who, hidden.Status, hidden.Body, status, unknown.Body)
		}
	}
}

// awaitStreamEnd reads a stream until the server ends it, although its thread
// still exists.
func awaitStreamEnd(t *testing.T, stream *viewer) {
	t.Helper()
	for {
		event, ok := stream.next()
		if !ok {
			if err := stream.lines.Err(); err != nil {
				t.Errorf("the server did not end the stream: %v", err)
			}
			return
		}
		if event.Type == "deleted" {
			t.Fatal("the stream says that the thread was deleted")
		}
	}
}

func TestChatThreadIsPrivateToItsCreator(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	owner := c.account
	// The creator is a member, so that the Project Owner is somebody else.
	creator := c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	c.account = creator
	admin := c.member(t, c.srv.NewAccount(t, biz.RoleAdmin))
	viewer, overseer := c.member(t, c.srv.SignIn(t, biz.RoleViewer)), c.srv.SignIn(t, biz.RoleAdmin)

	thread := c.thread(t)
	var turn chatTurn
	c.post(t, thread.ID, creator, "Secret plans", map[string]any{
		"attachments": []map[string]any{{"name": "plan.txt", "data": []byte("the plan")}}}).Want(t, 201, &turn)
	turn = c.await(t, turn, chatTurn.ended)

	c.wantHidden(t, "the Project Owner", owner, thread.ID, turn.ID, everything)
	c.wantHidden(t, "an invited administrator", admin, thread.ID, turn.ID, everything)
	c.wantHidden(t, "a Viewer", viewer, thread.ID, turn.ID, readOnly)
	c.wantHidden(t, "an administrator outside the Project", overseer, thread.ID, turn.ID, nothing)

	// Everyone lists their own threads, and pages through nothing else.
	for _, other := range []support.Account{owner, admin, viewer} {
		if page := c.listThreads(t, other, "?limit=1"); len(page.Items) != 0 || page.NextPageToken != "" {
			t.Errorf("threads of somebody else = %+v, want none", page)
		}
	}
	c.account = owner
	between := c.thread(t)
	c.account = creator
	latest := c.thread(t)
	first := c.listThreads(t, creator, "?limit=1")
	if len(first.Items) != 1 || first.Items[0].ID != latest.ID || first.NextPageToken == "" {
		t.Fatalf("first page of the creator = %+v, want %s and more", first, latest.ID)
	}
	second := c.listThreads(t, creator, "?limit=1&pageToken="+first.NextPageToken)
	if len(second.Items) != 1 || second.Items[0].ID != thread.ID || second.NextPageToken != "" {
		t.Errorf("second page of the creator = %+v, want only %s", second, thread.ID)
	}
	// A page token of somebody else opens nothing.
	if page := c.listThreads(t, owner, "?pageToken="+first.NextPageToken); len(page.Items) != 1 || page.Items[0].ID != between.ID {
		t.Errorf("threads of the owner = %+v, want only %s", page, between.ID)
	}

	for _, request := range c.chatRequests(thread.ID, turn.ID) {
		if strings.HasSuffix(request.path, "/events") {
			c.watch(t, thread.ID, creator, "").take(t, 1)
			continue
		}
		res := c.srv.Do(t, request.method, request.path, creator.AccessToken, request.body)
		// The turn may be over before it can be cancelled.
		if strings.HasSuffix(request.path, "/cancel") {
			if res.Status != 200 {
				res.WantError(t, 409, "CHAT_THREAD_IDLE")
			}
			support.Await(t, time.Minute, func() chatThread {
				var now chatThread
				c.srv.Do(t, "GET", c.threads()+"/"+thread.ID, creator.AccessToken, nil).Want(t, 200, &now)
				return now
			}, func(now chatThread) bool { return now.ActiveTurn == nil }, func(chatThread) string { return "the turn goes on" })
			continue
		}
		if res.Status >= 300 {
			t.Errorf("%s %s as the creator = %d %s", request.method, request.path, res.Status, res.Body)
		}
		if strings.HasSuffix(request.path, "includeAttachments=true") && !strings.Contains(string(res.Body), "dGhlIHBsYW4=") {
			t.Errorf("turn = %s, want the attachment", res.Body)
		}
	}
}

// Membership is necessary, and gives back what the user had.
func TestChatThreadNeedsMembership(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	owner := c.account
	c.account = c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Hello")
	link := c.eventLink(t, thread.ID, c.account)
	stream := c.watch(t, thread.ID, c.account, "")

	c.srv.Unshare(t, c.project.ID, c.account)
	c.wantHidden(t, "a former member", c.account, thread.ID, turn.ID, everything)
	c.srv.Do(t, "GET", c.threads(), c.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	c.srv.Do(t, "GET", link, "", nil).WantError(t, 404, "NOT_FOUND")
	awaitStreamEnd(t, stream)
	c.wantHidden(t, "the Project Owner", owner, thread.ID, turn.ID, everything)

	c.srv.Share(t, c.project.ID, c.account)
	if again := c.ask(t, thread.ID, c.account, "Back again"); again.Status != "completed" || again.Number != 2 {
		t.Errorf("turn after coming back = %+v, want the conversation to go on", again)
	}
}

// A thread without a creator belongs to nobody, not even to the open
// connections and links of whoever had it. The turn that runs is finished.
func TestChatThreadWithoutCreatorIsClosed(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Work", Turn: []fake.Step{{Text: "Working"}, {WaitFor: "closed"}, {Text: "Done"}}})
	admin := c.member(t, c.srv.SignIn(t, biz.RoleAdmin))
	thread := c.thread(t)
	turn := c.send(t, thread.ID, c.account, "Work")
	c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) == 1 })
	link := c.eventLink(t, thread.ID, c.account)
	stream := c.watch(t, thread.ID, c.account, "")

	stack.State.SetChatThreadCreator(t, thread.ID, "")
	c.srv.Do(t, "GET", link, "", nil).WantError(t, 404, "NOT_FOUND")
	awaitStreamEnd(t, stream)
	for who, account := range map[string]support.Account{"the former creator": c.account, "an administrator": admin} {
		c.wantHidden(t, who, account, thread.ID, turn.ID, everything)
		if page := c.listThreads(t, account, ""); len(page.Items) != 0 {
			t.Errorf("threads of %s = %+v, want none", who, page.Items)
		}
	}

	stack.SignalRunner(t, "closed")
	stack.State.SetChatThreadCreator(t, thread.ID, c.account.ID)
	if turn = c.await(t, turn, chatTurn.ended); turn.Status != "completed" || len(turn.Items) != 2 {
		t.Errorf("turn = %+v, want it completed", turn)
	}
}

// eventLink returns the signed URL of the live events of a thread.
func (c chatStage) eventLink(t *testing.T, thread string, by support.Account) string {
	t.Helper()
	var link struct{ URL string }
	c.srv.Do(t, "POST", c.threads()+"/"+thread+"/event-links", by.AccessToken, nil).Want(t, 201, &link)
	return link.URL
}
