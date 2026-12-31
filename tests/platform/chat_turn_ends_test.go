package platform_test

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/hibiken/asynq"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

// However a turn fails, the user learns why and the thread goes on.
func TestChatTurnFailures(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		env          map[string]string
		steps        []fake.Step
		status, code string
	}{
		"runner crash": {steps: []fake.Step{{Text: "Let me"}, {Crash: true}}, status: "failed", code: "RUNNER_LOST"},
		"timeout":      {env: map[string]string{"RUNNER_TURN_TIMEOUT": "2s"}, steps: []fake.Step{{Text: "Hm"}, {Hang: fake.HangUntilCancelled}}, status: "timed_out", code: "TIMED_OUT"},
		"bad token": {steps: []fake.Step{{Result: map[string]any{"subtype": "success", "is_error": true, "api_error_status": 401,
			"result": "Failed to authenticate at https://gateway.example.com/anthropic"}}}, status: "failed", code: "AUTHENTICATION_FAILED"},
		"unavailable model": {steps: []fake.Step{
			{Stdout: `{"type":"assistant","error":"model_not_found","message":{"id":"m","role":"assistant","content":[]}}`},
			{Result: map[string]any{"subtype": "success", "is_error": true, "api_error_status": 404}}}, status: "failed", code: "MODEL_NOT_FOUND"},
		"too many steps": {steps: []fake.Step{{Result: map[string]any{"subtype": "error_max_turns", "is_error": true}}}, status: "failed", code: "MAX_TURNS"},
		"early exit":     {steps: []fake.Step{{Stderr: "Segmentation fault"}, {Exit: 139}}, status: "failed", code: "CRASHED"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stack := support.NewStack(t, test.env)
			c := newChatStage(t, stack, stack.Start(t))
			stack.ScriptRunner(t, fake.Script{Match: "Go wrong", Turn: test.steps})
			thread := c.thread(t)
			turn := c.ask(t, thread.ID, c.account, "Go wrong")
			wantFailure(t, turn, test.status, test.code)
			if strings.Contains(fmt.Sprintf("%+v %+v", turn, turn.Failure), "gateway.example.com") {
				t.Errorf("the turn names the endpoint: %+v", turn)
			}
			c.wantNothingLeft(t, thread.ID)
		})
	}
}

// What changed between sending a turn and running it counts.
func TestChatTurnUsesCurrentPermissions(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t, "api")
	c := newChatStage(t, stack, srv)
	leaver, admin := srv.NewAccount(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleAdmin)
	removed := srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Share(t, c.project.ID, leaver, removed)
	other := createProfile(t, srv, sharedProfiles, admin, profileInput(stack, "Other", "chat-other-gateway-value"))

	deactivated := c.sendAs(t, c.thread(t).ID, leaver, "Too late", nil)
	uninvited := c.sendAs(t, c.thread(t).ID, removed, "Not any more", nil)
	var withoutProfile chatTurn
	c.post(t, c.thread(t).ID, c.account, "No profile", map[string]any{"authProfileId": other.ID}).Want(t, 201, &withoutProfile)
	cancelled := c.send(t, c.thread(t).ID, c.account, "Never mind")
	srv.Do(t, "POST", "/api/v1/users/"+leaver.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)
	srv.Unshare(t, c.project.ID, removed)
	srv.Do(t, "DELETE", sharedProfiles+"/"+other.ID, admin.AccessToken, nil).Want(t, 204, nil)
	var ended chatTurn
	srv.Do(t, "POST", c.threads()+"/"+cancelled.ThreadID+"/cancel", c.account.AccessToken, nil).Want(t, 200, &ended)
	if ended.Status != "cancelled" || ended.EndedAt == nil {
		t.Errorf("queued turn after cancelling = %+v", ended)
	}

	stack.Start(t, "worker")
	wantFailure(t, c.await(t, deactivated, chatTurn.ended), "failed", "NOT_ALLOWED")
	wantFailure(t, c.await(t, uninvited, chatTurn.ended), "failed", "NOT_ALLOWED")
	wantFailure(t, c.await(t, withoutProfile, chatTurn.ended), "failed", "AUTH_PROFILE_UNAVAILABLE")
	if after := c.ask(t, cancelled.ThreadID, c.account, "This instead"); after.Status != "completed" || after.Number != 2 {
		t.Errorf("turn after the cancelled one = %+v", after)
	}
	for _, request := range stack.RunnerRequests(t) {
		if request.Stdin != "This instead" {
			t.Errorf("the agent ran %q", request.Stdin)
		}
	}
}

// A turn whose worker stops or dies ends with a reason, never runs again and
// keeps its files.
func TestChatTurnSurvivesItsWorker(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*testing.T, *support.Server){
		"stopped": func(t *testing.T, worker *support.Server) { worker.Stop(t) },
		"killed":  func(t *testing.T, worker *support.Server) { worker.Kill(t) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// The next turn needs the slot of the interrupted one.
			stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "1"})
			c := newChatStage(t, stack, stack.Start(t, "api"))
			worker := stack.Start(t, "worker")
			stack.ScriptRunner(t, fake.Script{Match: "Work on", Turn: []fake.Step{
				{Text: "Started"}, {Write: &fake.File{Path: "tests/api/half.spec.ts", Content: "// half\n"}}, {Hang: fake.HangUntilCancelled}}})
			thread := c.thread(t)
			turn := c.send(t, thread.ID, c.account, "Work on it")
			c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) == 2 && turn.Items[1].Tool.Status == "succeeded" })
			end(t, worker)
			if name == "killed" {
				ageInterruptedTurn(t, stack, turn.ID)
			}
			stack.Start(t, "worker")

			turn = c.await(t, turn, chatTurn.ended)
			wantFailure(t, turn, "failed", "INTERRUPTED")
			if turn.Assets.Status != "committed" || len(turn.Items) < 2 || turn.Items[0].Text != "Started" {
				t.Errorf("interrupted turn = %+v, want its text and files", turn)
			}
			// Only a worker that stops in good order saves the conversation.
			if lost := len(turn.Items) == 3 && turn.Items[2].Notice == "conversation_not_saved"; lost != (name == "killed") {
				t.Errorf("items of the interrupted turn = %+v", turn.Items)
			}
			c.wantNothingLeft(t, thread.ID)
			if requests := stack.RunnerRequests(t); len(requests) != 2 {
				t.Errorf("the agent ran %d times, want once for each turn", len(requests))
			}
		})
	}
}

// Nothing a turn shows, stores or logs has a credential in it, even when the
// agent got hold of one.
func TestChatTurnHidesSecrets(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	const secret = `pa"ss-word-9f3a`
	stack.KeepSecret(secret)
	c.srv.Do(t, "POST", environmentsPath(c.project)+"/"+c.environment+"/secrets", c.account.AccessToken,
		map[string]string{"key": "QA_PASSWORD", "value": secret}).Want(t, 201, nil)
	stack.ScriptRunner(t, fake.Script{Match: "Leak", Turn: []fake.Step{
		{Text: "The token is " + c.token + ", the password " + secret + "."},
		// In pieces, as a model streams it.
		{Stdout: `{"type":"stream_event","event":{"type":"message_start","message":{"id":"m9"}}}`},
		{Stdout: `{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"text","text":""}}}`},
		{Stdout: `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Again: ` + c.token[:9] + `"}}}`},
		{WaitFor: "shown"},
		{Stdout: `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"` + c.token[9:] + `!"}}}`},
		{Tool: &fake.Tool{Name: "Read", Input: map[string]any{"file_path": secret}, Output: new(secret + c.token)}},
		{Tool: &fake.Tool{Name: "list_env_secret_names"}},
		{Result: map[string]any{"subtype": "success", "is_error": true, "api_error_status": 401, "result": "Bad token " + c.token}},
	}})
	thread := c.thread(t)
	stream := c.watch(t, thread.ID, c.account, "")
	turn := c.send(t, thread.ID, c.account, "Leak")
	c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) == 2 })
	stack.SignalRunner(t, "shown")
	live := stream.follow(t, turn.ID)
	turn = c.turn(t, thread.ID, turn.ID)
	want := []chatItem{
		{Type: "text", Text: "The token is [REDACTED], the password [REDACTED]."},
		{Type: "text", Text: "Again: [REDACTED]!"},
		{Type: "tool", Tool: &chatTool{Name: "Read", Input: `{"file_path":"[REDACTED]"}`, Status: "succeeded", Output: "[REDACTED][REDACTED]"}},
		{Type: "tool", Tool: &chatTool{Name: "mcp__platform__list_env_secret_names", Input: "{}", Status: "succeeded", Output: "QA_PASSWORD"}},
	}
	wantItems(t, "stored items", turn.Items, want)
	wantItems(t, "live items", items(live, turn.ID), want)
	wantFailure(t, turn, "failed", "AUTHENTICATION_FAILED")
	for _, e := range live {
		if text := fmt.Sprintf("%+v", e); strings.Contains(text, c.token[:9]) {
			t.Errorf("event shows a part of the token: %s", text)
		}
	}
	request := stack.RunnerRequests(t)[0]
	if everything := fmt.Sprintf("%v %v %v %v", request.Env, request.Args, request.Files, request.Stdin); strings.Contains(everything, "ss-word-9f3a") {
		t.Error("the agent got the Environment Secret")
	}
}

// A turn that shows a lot stays small, and its answer survives.
func TestChatTurnActivityIsBounded(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	script := fake.Script{Match: "Talk a lot"}
	for range 6 {
		script.Turn = append(script.Turn, fake.Step{Text: strings.Repeat("wörd ", 10_000)},
			fake.Step{Tool: &fake.Tool{Name: "Read", Output: new(strings.Repeat("é", 10_000))}})
	}
	script.Turn = append(script.Turn, fake.Step{Result: map[string]any{"result": "In short: done."}})
	stack.ScriptRunner(t, script)
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Talk a lot")
	size := 0
	for _, item := range turn.Items {
		size += len(item.Text)
		if item.Tool != nil && (len(item.Tool.Output) > 8<<10 || !item.Tool.OutputTruncated || strings.Trim(item.Tool.Output, "é") != "") {
			t.Errorf("tool output has %d bytes, truncated %v", len(item.Tool.Output), item.Tool.OutputTruncated)
		}
	}
	if last := turn.Items[len(turn.Items)-1]; !turn.ItemsTruncated || size > 257<<10 || last.Text != "In short: done." {
		t.Errorf("kept %d bytes, truncated %v, ending with %q", size, turn.ItemsTruncated, last.Text)
	}

	// The history stays readable in pages.
	for range 2 {
		c.ask(t, thread.ID, c.account, "Next")
	}
	var numbers []int
	path := c.threads() + "/" + thread.ID + "/turns?limit=2"
	for page := ""; ; {
		var list struct {
			Items         []chatTurn
			NextPageToken string
		}
		c.srv.Do(t, "GET", path+page, c.account.AccessToken, nil).Want(t, 200, &list)
		for _, turn := range list.Items {
			numbers = append(numbers, turn.Number)
		}
		if list.NextPageToken == "" {
			break
		}
		page = "&pageToken=" + list.NextPageToken
	}
	if fmt.Sprint(numbers) != "[3 2 1]" {
		t.Errorf("turns = %v, want 3, 2 and 1", numbers)
	}
	c.srv.Do(t, "GET", path+"&pageToken=x", c.account.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
}

// Transcripts disappear with everything that refers to them.
func TestUnusedChatTranscriptsAreDeleted(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	used := c.thread(t)
	c.ask(t, used.ID, c.account, "Keep this")
	artifacts, db := stack.Artifacts(t), stack.OpenDB(t)
	store, err := data.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	lost, err := artifacts.Put(t.Context(), biz.NewArtifact{Kind: biz.ArtifactThreadTranscript, Name: "transcript.jsonl", Keep: true,
		Owner: biz.ArtifactOwner{Type: biz.ChatTranscriptOwner, ID: unknownID}}, strings.NewReader("{}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `UPDATE artifacts SET created_at = created_at - interval '2 hours'`); err != nil {
		t.Fatal(err)
	}
	runner := &biz.ChatTurnRunner{Repo: store, Transcripts: artifacts}
	if err := runner.CleanUpJob().Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := artifacts.Find(t.Context(), lost.ID); err == nil {
		t.Error("the transcript of a deleted thread remains")
	}
	if turn := c.ask(t, used.ID, c.account, "And go on"); turn.Status != "completed" {
		t.Errorf("the conversation is broken: %+v", turn.Failure)
	}
}

// A turn that the queue lost is found again.
func TestLostChatTurnIsQueuedAgain(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t, "api"))
	turn := c.send(t, c.thread(t).ID, c.account, "Are you there?")
	db, err := strconv.Atoi(stack.Env["REDIS_DB"])
	if err != nil {
		t.Fatal(err)
	}
	queue := asynq.NewInspector(asynq.RedisClientOpt{Addr: stack.Env["REDIS_ADDR"], DB: db})
	defer queue.Close()
	if err := queue.DeleteTask("chat", turn.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := stack.OpenDB(t).ExecContext(t.Context(), `UPDATE chat_turns SET created_at = created_at - interval '1 minute'`); err != nil {
		t.Fatal(err)
	}
	stack.Start(t, "worker")
	if turn = c.await(t, turn, chatTurn.ended); turn.Status != "completed" {
		t.Errorf("turn = %+v, want it completed", turn)
	}
}

// TestChatSaysThatAConversationWasNotSaved covers turns that the agent will not
// remember, because its runner crashed or its transcript could not be stored.
func TestChatSaysThatAConversationWasNotSaved(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Crash", Turn: []fake.Step{{Text: "Let me"}, {WaitFor: "shown"}, {Crash: true}}})
	stack.ScriptRunner(t, fake.Script{Match: "Lose it", Turn: []fake.Step{{Text: "Noted."}, {WaitFor: "storage broken"}}})
	const lost = "The conversation of this turn could not be saved, so the agent will not remember it. "
	notSaved := func(next string) chatItem {
		return chatItem{Type: "notice", Notice: "conversation_not_saved", Text: lost + next}
	}

	thread := c.thread(t)
	c.ask(t, thread.ID, c.account, "Remember seven")
	live := c.watch(t, thread.ID, c.account, "")
	crashed := c.send(t, thread.ID, c.account, "Crash")
	c.await(t, crashed, func(turn chatTurn) bool { return len(turn.Items) > 0 })
	stack.SignalRunner(t, "shown")
	want := []chatItem{{Type: "text", Text: "Let me"}, notSaved("The next turn goes on after turn 1.")}
	wantItems(t, "live items", items(live.follow(t, crashed.ID), crashed.ID), want)
	wantItems(t, "stored items", c.turn(t, thread.ID, crashed.ID).Items, want)
	c.ask(t, thread.ID, c.account, "Which number?")
	requests := stack.RunnerRequests(t)
	transcript := fmt.Sprint(requests[len(requests)-1].Files)
	if !strings.Contains(transcript, "Remember seven") || strings.Contains(transcript, `"prompt":"Crash"`) {
		t.Errorf("the next turn continues %s, want the first turn alone", transcript)
	}

	other := c.thread(t)
	turn := c.send(t, other.ID, c.account, "Lose it")
	c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) > 0 })
	if err := os.RemoveAll(stack.Env["ARTIFACT_ROOT"]); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stack.Env["ARTIFACT_ROOT"], nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stack.SignalRunner(t, "storage broken")
	turn = c.await(t, turn, chatTurn.ended)
	wantItems(t, "items without storage", turn.Items, []chatItem{{Type: "text", Text: "Noted."}, notSaved("The next turn starts a new conversation.")})
	if turn.Status != "completed" {
		t.Errorf("turn = %+v, want it completed", turn)
	}
}

// Make only the interrupted turn old enough for recovery. Its lease must
// still expire and the replacement worker must recover it on a real tick.
func ageInterruptedTurn(t *testing.T, stack *support.Stack, id string) {
	t.Helper()
	result, err := stack.OpenDB(t).ExecContext(t.Context(), "UPDATE chat_turns SET created_at = created_at - interval '1 minute' WHERE id = $1 AND ended_at IS NULL", id)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		t.Fatalf("aged %d interrupted turns: %v", n, err)
	}
}
