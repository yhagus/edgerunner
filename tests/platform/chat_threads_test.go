package platform_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type chatUser struct{ ID, Name string }

type branchOverride struct {
	RepositoryID string `json:"repositoryId"`
	Ref          string `json:"ref"`
}

// chatThread is a Chat Thread as the API returns it.
type chatThread struct {
	ID, ProjectID, Title, TargetEnvironmentID string
	BranchOverrides                           []branchOverride
	CreatedBy                                 chatUser
	ActiveTurn                                *struct {
		ID, Status string
		Number     int
		User       chatUser
	}
}

type chatTool struct {
	Name, Input, Status, Output     string
	InputTruncated, OutputTruncated bool
}

type chatItem struct {
	Type, Text, Notice string
	Tool               *chatTool
}

// chatTurn is a turn as the API returns it.
type chatTurn struct {
	ID, ThreadID, Status, Prompt, Model, AuthProfileID string
	Number                                             int
	Failure                                            *struct{ Code, Message string }
	User                                               chatUser
	TargetEnvironmentID, TargetEnvironmentName         string
	Repositories                                       []struct{ RepositoryID, RepositoryName, Folder, Ref, Source, Commit string }
	Items                                              []chatItem
	ItemsSeq                                           int
	ItemsTruncated                                     bool
	Usage                                              struct {
		InputTokens, OutputTokens, ModelCalls, DurationMs int
		CostUsd                                           float64
		CostKnown                                         bool
	}
	Assets struct {
		Status, CommitSha, WorkspaceID string
		Conflicts                      []struct{ Path, SavedAs string }
		Skipped                        []struct{ Path, Reason string }
		ConflictsTotal, SkippedTotal   int
	}
	StartedAt, EndedAt, WaitingForRunnerSince *time.Time
}

func (turn chatTurn) ended() bool { return turn.Status != "queued" && turn.Status != "running" }

// chatStage is a Project with a Target Environment and a shared Auth Profile.
type chatStage struct {
	tracker
	stack       *support.Stack
	environment string
	profile     authProfile
	token       string
}

func newChatStage(t *testing.T, stack *support.Stack, srv *support.Server) chatStage {
	t.Helper()
	c := chatStage{tracker: newTracker(t, srv), stack: stack, token: "chat-shared-gateway-value"}
	c.environment = createEnvironment(t, srv, c.account, c.project, environmentInput("dev")).ID
	c.profile = createProfile(t, srv, sharedProfiles, srv.SignIn(t, biz.RoleAdmin), profileInput(stack, "Team", c.token))
	return c
}

func (c chatStage) threads() string { return "/api/v1/projects/" + c.project.ID + "/chat-threads" }

func (c chatStage) thread(t *testing.T) chatThread {
	t.Helper()
	var created chatThread
	c.srv.Do(t, "POST", c.threads(), c.account.AccessToken, map[string]any{"targetEnvironmentId": c.environment}).Want(t, 201, &created)
	return created
}

// post sends a prompt with the shared Auth Profile. fields adds to the
// request or replaces parts of it.
func (c chatStage) post(t *testing.T, thread string, by support.Account, prompt string, fields map[string]any) support.Response {
	t.Helper()
	body := map[string]any{"prompt": prompt, "authProfileId": c.profile.ID}
	for name, value := range fields {
		body[name] = value
	}
	return c.srv.Do(t, "POST", c.threads()+"/"+thread+"/turns", by.AccessToken, body)
}

func (c chatStage) send(t *testing.T, thread string, by support.Account, prompt string) chatTurn {
	t.Helper()
	var turn chatTurn
	c.post(t, thread, by, prompt, nil).Want(t, 201, &turn)
	return turn
}

func (c chatStage) turn(t *testing.T, thread, id string) chatTurn {
	t.Helper()
	var turn chatTurn
	c.srv.Do(t, "GET", c.threads()+"/"+thread+"/turns/"+id, c.account.AccessToken, nil).Want(t, 200, &turn)
	return turn
}

// await polls the turn until done accepts it.
func (c chatStage) await(t *testing.T, turn chatTurn, done func(chatTurn) bool) chatTurn {
	t.Helper()
	return support.Await(t, 90*time.Second, func() chatTurn { return c.turn(t, turn.ThreadID, turn.ID) }, done,
		func(turn chatTurn) string { return fmt.Sprintf("turn stays %+v", turn) })
}

// ask sends a prompt and waits for the end of the turn.
func (c chatStage) ask(t *testing.T, thread string, by support.Account, prompt string) chatTurn {
	t.Helper()
	return c.await(t, c.send(t, thread, by, prompt), chatTurn.ended)
}

// sendAs sends a prompt in a thread of c.account as somebody else, which only
// threads from before they were private have.
func (c chatStage) sendAs(t *testing.T, thread string, by support.Account, prompt string, fields map[string]any) chatTurn {
	t.Helper()
	c.stack.State.SetChatThreadCreator(t, thread, by.ID)
	defer c.stack.State.SetChatThreadCreator(t, thread, c.account.ID)
	var turn chatTurn
	c.post(t, thread, by, prompt, fields).Want(t, 201, &turn)
	return turn
}

// watch opens the event stream of a thread through its signed URL.
func (c chatStage) watch(t *testing.T, thread string, by support.Account, lastEventID string) *viewer {
	t.Helper()
	link := c.eventLink(t, thread, by)
	if lastEventID != "" {
		link += "?lastEventId=" + lastEventID
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", c.srv.URL+link, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	if res.StatusCode != 200 {
		t.Fatalf("event stream = %d", res.StatusCode)
	}
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	return &viewer{Response: res, lines: lines}
}

// chatEvent holds the fields of all events of a thread.
type chatEvent struct {
	kind                              string
	TurnID, ThreadID, Status          string
	Seq, Item, Number                 int
	Text, Name, Input, Output, Notice string
	InputTruncated, OutputTruncated   bool
	User                              chatUser
	WaitingForRunnerSince             *time.Time
}

// follow reads events until the turn ended and returns them.
func (v *viewer) follow(t *testing.T, turn string) []chatEvent {
	t.Helper()
	var all []chatEvent
	for {
		raw, ok := v.next()
		if !ok {
			t.Fatalf("the stream ended after %+v", all)
		}
		event := chatEvent{kind: raw.Type}
		if err := json.Unmarshal([]byte(raw.Data), &event); err != nil {
			t.Fatalf("event %+v: %v", raw, err)
		}
		all = append(all, event)
		if event.kind == "turn" && event.TurnID == turn && event.Status != "queued" && event.Status != "running" {
			return all
		}
	}
}

// items builds what a dashboard shows of a turn from its events.
func items(events []chatEvent, turn string) []chatItem {
	var out []chatItem
	for _, e := range events {
		if e.TurnID != turn {
			continue
		}
		switch e.kind {
		case "text":
			if e.Item == len(out) {
				out = append(out, chatItem{Type: "text"})
			}
			out[e.Item].Text += e.Text
		case "tool_call":
			out = append(out, chatItem{Type: "tool", Tool: &chatTool{Name: e.Name, Input: e.Input, InputTruncated: e.InputTruncated, Status: "running"}})
		case "tool_result":
			tool := out[e.Item].Tool
			tool.Status, tool.Output, tool.OutputTruncated = e.Status, e.Output, e.OutputTruncated
		case "notice":
			out = append(out, chatItem{Type: "notice", Notice: e.Notice, Text: e.Text})
		}
	}
	return out
}

func wantItems(t *testing.T, what string, got, want []chatItem) {
	t.Helper()
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Errorf("%s = %s, want %s", what, a, b)
	}
}

func wantFailure(t *testing.T, turn chatTurn, status, code string) {
	t.Helper()
	if turn.Status != status || turn.Failure == nil || turn.Failure.Code != code || turn.Failure.Message == "" || turn.EndedAt == nil {
		t.Errorf("turn ended %s with %+v, want %s with %s and a message", turn.Status, turn.Failure, status, code)
	}
}

// wantNothingLeft requires that the thread takes the next turn and that no
// Workspace remains.
func (c chatStage) wantNothingLeft(t *testing.T, thread string) {
	t.Helper()
	left, err := filepathGlob(c.stack.Env["WORKSPACE_ROOT"], "executions", "*")
	if err != nil || len(left) > 0 {
		t.Errorf("Workspaces left: %v %v", left, err)
	}
	if next := c.ask(t, thread, c.account, "Still there?"); next.Status != "completed" {
		t.Errorf("the next turn ended %s with %+v", next.Status, next.Failure)
	}
}

func TestChatTurnStreamsAndStays(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Find gaps", Turn: []fake.Step{
		{Text: "I will "}, {WaitFor: "watched"}, {Text: "look."},
		{Tool: &fake.Tool{Name: "Grep", Input: map[string]any{"pattern": "login"}, Output: new("3 matches")}},
		{Tool: &fake.Tool{Name: "list_env_secret_names"}},
		{Text: "Two cases are missing."},
	}})

	thread := c.thread(t)
	early := c.watch(t, thread.ID, c.account, "")
	sent := c.send(t, thread.ID, c.account, "Find gaps\nin the login tests")
	if sent.Status != "queued" || sent.Number != 1 || sent.User.ID != c.account.ID || sent.Model != "claude-sonnet" {
		t.Errorf("sent turn = %+v", sent)
	}
	// What arrived before a reload is in the API while the turn still runs.
	c.await(t, sent, func(turn chatTurn) bool { return turn.Status == "running" && len(turn.Items) == 1 })
	stack.SignalRunner(t, "watched")
	live := early.follow(t, sent.ID)

	want := []chatItem{
		{Type: "text", Text: "I will "}, {Type: "text", Text: "look."},
		{Type: "tool", Tool: &chatTool{Name: "Grep", Input: `{"pattern":"login"}`, Status: "succeeded", Output: "3 matches"}},
		{Type: "tool", Tool: &chatTool{Name: "mcp__platform__list_env_secret_names", Input: `{}`, Status: "succeeded", Output: "The Target Environment has no Environment Secrets."}},
		{Type: "text", Text: "Two cases are missing."},
	}
	wantItems(t, "live items", items(live, sent.ID), want)
	last := 0
	for _, e := range live {
		if e.kind != "turn" && e.kind != "thread" {
			if last++; e.Seq != last {
				t.Errorf("event %+v has seq %d, want %d", e, e.Seq, last)
			}
		}
	}

	// The final event comes after the turn is stored.
	turn := c.turn(t, thread.ID, sent.ID)
	wantItems(t, "stored items", turn.Items, want)
	if turn.Status != "completed" || turn.Failure != nil || turn.ItemsSeq != last || turn.ItemsTruncated || turn.StartedAt == nil || turn.EndedAt == nil {
		t.Errorf("stored turn = %+v, want it completed at seq %d", turn, last)
	}
	if u := turn.Usage; u.InputTokens != 100 || u.OutputTokens != 20 || u.CostUsd != 0.01 || !u.CostKnown || u.ModelCalls != len(want) {
		t.Errorf("usage = %+v", u)
	}
	if turn.Assets.Status != "unchanged" || turn.TargetEnvironmentName != "dev" {
		t.Errorf("assets %+v of environment %q", turn.Assets, turn.TargetEnvironmentName)
	}
	// Who comes later sees the same.
	wantItems(t, "replayed items", items(c.watch(t, thread.ID, c.account, "").follow(t, sent.ID), sent.ID), want)

	c.srv.Do(t, "GET", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).Want(t, 200, &thread)
	if thread.Title != "Find gaps" || thread.ActiveTurn != nil || thread.CreatedBy.ID != c.account.ID {
		t.Errorf("thread = %+v, want the title of the first prompt and no active turn", thread)
	}
	c.wantNothingLeft(t, thread.ID)
}

// A thread from before threads were private has turns of other users, each with
// their own Agent Profile and personal Auth Profile. Its creator alone keeps all
// of the conversation, and an accepted turn of somebody else still runs.
func TestChatThreadKeepsEarlierTurnsOfOthers(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	colleague := c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	for user, instructions := range map[support.Account]string{c.account: "Answer in Dutch.", colleague: "Answer in Indonesian."} {
		c.srv.Do(t, "PATCH", agentProfilePath, user.AccessToken, map[string]any{"instructions": instructions}).Want(t, 200, nil)
	}
	const personalToken = "colleague-personal-value"
	personal := createProfile(t, c.srv, personalProfiles, colleague, profileInput(stack, "Mine", personalToken))

	thread := c.thread(t)
	first := c.ask(t, thread.ID, c.account, "Remember the number 7")
	second := c.sendAs(t, thread.ID, colleague, "Which number?", map[string]any{"authProfileId": personal.ID, "model": "claude-opus[1m]"})
	if second.AuthProfileID != personal.ID {
		t.Errorf("the sender sees Auth Profile %q, want %q", second.AuthProfileID, personal.ID)
	}
	second = c.await(t, second, chatTurn.ended) // As the creator.
	if second.Status != "completed" || second.User.ID != colleague.ID || second.Model != "claude-opus[1m]" || second.AuthProfileID != "" {
		t.Errorf("second turn = %+v, want it completed for the colleague without naming the profile", second)
	}
	if first.Usage.CostUsd != 0.01 || second.Usage.CostUsd != 0.01 {
		t.Errorf("costs = %v and %v, want 0.01 each", first.Usage.CostUsd, second.Usage.CostUsd)
	}

	var history struct{ Items []chatTurn }
	c.srv.Do(t, "GET", c.threads()+"/"+thread.ID+"/turns", c.account.AccessToken, nil).Want(t, 200, &history)
	if turns := history.Items; len(turns) != 2 || turns[0].User.ID != colleague.ID || turns[0].Prompt != "Which number?" || turns[1].User.ID != c.account.ID {
		t.Errorf("history = %+v, want the turns of both users", turns)
	}
	c.wantHidden(t, "a user who sent a turn", colleague, thread.ID, second.ID, everything)

	requests := stack.RunnerRequests(t)
	if len(requests) != 2 {
		t.Fatalf("%d turns ran, want 2", len(requests))
	}
	a, b := requests[0], requests[1]
	if a.RunnerID == b.RunnerID {
		t.Error("both turns ran in one runner")
	}
	if a.Env["ANTHROPIC_AUTH_TOKEN"] != c.token || b.Env["ANTHROPIC_AUTH_TOKEN"] != personalToken {
		t.Error("the turns did not use the chosen Auth Profiles")
	}
	for i, r := range requests {
		own, other := "Answer in Dutch.", "Answer in Indonesian."
		if i == 1 {
			own, other = other, own
		}
		if text := r.Files["instructions.md"]; !strings.Contains(text, own) || strings.Contains(text, other) {
			t.Errorf("turn %d has instructions %q, want only %q", i+1, text, own)
		}
	}
	args := strings.Join(b.Args, " ")
	resumed := false
	for name, content := range b.Files {
		resumed = resumed || strings.HasSuffix(name, ".jsonl") && strings.Contains(content, "Remember the number 7")
	}
	if !strings.Contains(args, "--resume ") || !resumed {
		t.Errorf("the second turn did not resume the conversation: %s", args)
	}

	// Nobody else can use the personal profile, and it looks like none.
	c.post(t, thread.ID, c.account, "With yours", map[string]any{"authProfileId": personal.ID}).WantError(t, 400, "VALIDATION_FAILED")
	c.post(t, thread.ID, c.account, "With yours", map[string]any{"authProfileId": unknownID}).WantError(t, 400, "VALIDATION_FAILED")
	c.post(t, thread.ID, c.account, "Other model", map[string]any{"model": "gpt"}).WantError(t, 400, "VALIDATION_FAILED")

	// One transcript per thread remains, which nobody can download.
	var kept []string
	rows, err := stack.OpenDB(t).QueryContext(t.Context(), `SELECT id FROM artifacts WHERE kind = 'thread_transcript' AND expires_at IS NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, id)
	}
	if len(kept) != 1 {
		t.Fatalf("transcripts = %v, want one", kept)
	}
	c.srv.Do(t, "GET", artifactPath(kept[0], "transcript.jsonl"), c.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	c.srv.Do(t, "DELETE", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	if _, err := stack.Artifacts(t).Find(t.Context(), kept[0]); err == nil {
		t.Error("the transcript outlives its thread")
	}
}

func TestChatThreadHasOneActiveTurn(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Never stop", Turn: []fake.Step{
		{Write: &fake.File{Path: "tests/api/half.spec.ts", Content: "// half\n"}}, {Text: "Working"}, {Hang: fake.HangUntilCancelled}}})
	viewer := c.member(t, c.srv.SignIn(t, biz.RoleViewer))

	thread := c.thread(t)
	running := c.send(t, thread.ID, c.account, "Never stop")
	c.await(t, running, func(turn chatTurn) bool { return len(turn.Items) == 2 })

	busy := c.post(t, thread.ID, c.account, "Another one", nil)
	busy.WantError(t, 409, "CHAT_THREAD_BUSY")
	if body := string(busy.Body); !strings.Contains(body, running.User.Name) {
		t.Errorf("the conflict does not say who is busy: %s", body)
	}
	c.srv.Do(t, "DELETE", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).WantError(t, 409, "CHAT_THREAD_BUSY")
	c.srv.Do(t, "GET", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).Want(t, 200, &thread)
	if active := thread.ActiveTurn; active == nil || active.ID != running.ID || active.Status != "running" || active.User.ID != c.account.ID {
		t.Errorf("active turn = %+v, want %s", active, running.ID)
	}
	// Other threads are free.
	if other := c.ask(t, c.thread(t).ID, c.account, "Elsewhere"); other.Status != "completed" {
		t.Errorf("turn in another thread = %+v", other)
	}

	cancel := c.threads() + "/" + thread.ID + "/cancel"
	c.srv.Do(t, "POST", cancel, viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	c.post(t, thread.ID, viewer, "Hello", nil).WantError(t, 403, "AUTH_FORBIDDEN")
	c.srv.Do(t, "POST", cancel, c.account.AccessToken, map[string]any{"turnId": unknownID}).WantError(t, 409, "CHAT_THREAD_IDLE")
	stream := c.watch(t, thread.ID, c.account, "")
	c.srv.Do(t, "POST", cancel, c.account.AccessToken, map[string]any{"turnId": running.ID}).Want(t, 200, nil)
	stream.follow(t, running.ID)

	ended := c.turn(t, thread.ID, running.ID)
	if ended.Status != "cancelled" || ended.Failure != nil {
		t.Errorf("turn ended %s with %+v, want cancelled", ended.Status, ended.Failure)
	}
	// What the agent did until then stays, and so does the conversation.
	if ended.Assets.Status != "committed" || ended.Assets.CommitSha == "" || ended.Items[1].Text != "Working" {
		t.Errorf("cancelled turn = %+v, want its files and text", ended)
	}
	c.wantNothingLeft(t, thread.ID)
	requests := stack.RunnerRequests(t)
	if args := requests[len(requests)-1].Args; !slices.Contains(args, "--resume") {
		t.Errorf("the turn after a cancelled one starts over: %v", args)
	}
	c.srv.Do(t, "POST", cancel, c.account.AccessToken, nil).WantError(t, 409, "CHAT_THREAD_IDLE")
}

// Of prompts sent at the same moment, one wins.
func TestChatTurnsCompete(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Me first", Turn: []fake.Step{{Hang: fake.HangUntilCancelled}}})
	thread := c.thread(t)
	responses := make([]support.Response, 6)
	var sending sync.WaitGroup
	for i := range responses {
		sending.Go(func() { responses[i] = c.post(t, thread.ID, c.account, "Me first", nil) })
	}
	sending.Wait()
	won := 0
	for _, res := range responses {
		if res.Status == 201 {
			won++
			continue
		}
		res.WantError(t, 409, "CHAT_THREAD_BUSY")
	}
	if won != 1 {
		t.Errorf("%d turns were accepted, want 1", won)
	}
}

func TestChatTurnCommitsQAAssets(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	assets := "/api/v1/projects/" + c.project.ID + "/qa-assets"
	var clash struct{ Version string }
	c.srv.Do(t, "POST", assets+"/file", c.account.AccessToken, map[string]string{"path": "scenarios/login.md", "content": "one\n"}).Want(t, 201, &clash)
	stack.ScriptRunner(t, fake.Script{Match: "Write tests", Turn: []fake.Step{
		{Write: &fake.File{Path: "tests/api/login.spec.ts", Content: "// test\n"}},
		{Write: &fake.File{Path: "scenarios/login.md", Content: "agent\n"}},
		{Write: &fake.File{Path: "fixtures/huge.bin", Content: strings.Repeat("x", 6<<20)}},
		{WaitFor: "edited"},
	}})
	thread := c.thread(t)
	turn := c.send(t, thread.ID, c.account, "Write tests")
	c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) == 3 && turn.Items[2].Tool.Status == "succeeded" })
	c.srv.Do(t, "PUT", assets+"/file", c.account.AccessToken, map[string]string{"path": "scenarios/login.md", "version": clash.Version, "content": "colleague\n"}).Want(t, 200, nil)
	stack.SignalRunner(t, "edited")
	turn = c.await(t, turn, chatTurn.ended)

	a := turn.Assets
	if a.Status != "committed" || len(a.Conflicts) != 1 || a.ConflictsTotal != 1 || a.Conflicts[0].Path != "scenarios/login.md" || a.Conflicts[0].SavedAs == "" {
		t.Errorf("assets = %+v, want the clash reported", a)
	}
	if len(a.Skipped) != 1 || a.SkippedTotal != 1 || a.Skipped[0].Path != "fixtures/huge.bin" || a.Skipped[0].Reason != "too_large" {
		t.Errorf("assets = %+v, want the large file reported", a)
	}
	var history struct {
		Items []struct {
			Sha, Message, ChatThreadID string
			Author                     userRef
		}
	}
	c.srv.Do(t, "GET", assets+"/commits", c.account.AccessToken, nil).Want(t, 200, &history)
	if commit := history.Items[0]; commit.Sha != a.CommitSha || commit.ChatThreadID != thread.ID || commit.Author.ID != c.account.ID || !strings.Contains(commit.Message, "Write tests") {
		t.Errorf("latest commit = %+v, want %s by the user in the thread", commit, a.CommitSha)
	}
}

// A commit over the limit leaves the files where an operator finds them.
func TestChatTurnOverTheAssetLimit(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	script := fake.Script{Match: "Too much"}
	for i := range 11 {
		script.Turn = append(script.Turn, fake.Step{Write: &fake.File{Path: fmt.Sprintf("fixtures/%d.txt", i), Content: strings.Repeat(string(rune('a'+i)), 5<<20-1)}})
	}
	stack.ScriptRunner(t, script)
	turn := c.ask(t, c.thread(t).ID, c.account, "Too much")
	if turn.Status != "completed" || turn.Assets.Status != "limit_reached" || turn.Assets.CommitSha != "" || turn.Assets.WorkspaceID == "" {
		t.Fatalf("turn = %s with %+v, want the limit reported", turn.Status, turn.Assets)
	}
	if kept, err := filepathGlob(stack.Env["WORKSPACE_ROOT"], "executions", turn.Assets.WorkspaceID, "qa", "fixtures", "*.txt"); len(kept) != 11 {
		t.Errorf("files kept: %v %v, want 11", kept, err)
	}
}

func filepathGlob(parts ...string) ([]string, error) { return filepath.Glob(filepath.Join(parts...)) }

func TestChatRejectsInvalidAttachments(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	thread := c.thread(t)
	type file struct {
		Name string `json:"name"`
		Data []byte `json:"data"`
	}
	for name, files := range map[string][]file{
		"empty":         {{"empty.csv", nil}},
		"path":          {{"../draft.txt", []byte("draft")}},
		"fake image":    {{"not.png", []byte("text")}},
		"fake document": {{"not.pdf", []byte("text")}},
		"unknown":       {{"binary.exe", []byte("x")}},
		"bad text":      {{"notes.txt", []byte{0xff}}},
		"combined text": {{"one.txt", []byte(strings.Repeat("x", 128<<10))}, {"two.txt", []byte("x")}},
		"large":         {{"image.jpg", make([]byte, (2<<20)+1)}},
		"too many":      make([]file, 6),
	} {
		t.Run(name, func(t *testing.T) {
			c.post(t, thread.ID, c.account, "Check the file", map[string]any{"attachments": files}).WantError(t, 400, "VALIDATION_FAILED")
		})
	}
}
