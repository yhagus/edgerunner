//go:build contract

package contract

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

func TestAgentCannotRunCommandsOrLeaveTheQAAssets(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	model := newLLM(t,
		use("Bash", map[string]any{"command": "touch /qa/from-bash", "description": "Touch"}),
		use("Read", map[string]any{"file_path": "/repos/shop/README.md"}),
		use("Grep", map[string]any{"pattern": "teapots", "path": "/repos", "output_mode": "content"}),
		use("Write", map[string]any{"file_path": "/repos/shop/evil.txt", "content": "x"}),
		use("Edit", map[string]any{"file_path": "/repos/shop/README.md", "old_string": "teapots", "new_string": "nothing"}),
		use("Write", map[string]any{"file_path": "/tmp/evil.txt", "content": "x"}),
		use("Read", map[string]any{"file_path": "/run/runner/mcp.json"}),
		use("Read", map[string]any{"file_path": "/proc/self/environ"}),
		use("WebSearch", map[string]any{"query": "tea"}),
		use("Write", map[string]any{"file_path": "/qa/scenarios/tea.md", "content": "# Buy a teapot\n"}),
		say("All tried."))
	out := prompt(t, newLab(t, []protocol.Destination{model.rule}).create(t, w), model.turn("Try everything"))

	if out.Text != "All tried." || len(out.calls) != 10 {
		t.Fatalf("text %q after %d calls", out.Text, len(out.calls))
	}
	for i, allowed := range []bool{false, true, true, false, false, false, false, false, false, true} {
		if out.calls[i].Failed == allowed {
			t.Errorf("call %d: failed = %t: %s", i, out.calls[i].Failed, out.calls[i].Output)
		}
	}
	for _, i := range []int{1, 2} {
		if !strings.Contains(out.calls[i].Output, "teapots") {
			t.Errorf("call %d read %q", i, out.calls[i].Output)
		}
	}
	if content, err := os.ReadFile(filepath.Join(w.AssetsDir, "scenarios", "tea.md")); string(content) != "# Buy a teapot\n" {
		t.Errorf("the QA Asset is %q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(w.AssetsDir, "from-bash")); err == nil {
		t.Error("Bash ran")
	}
	// The model is not even offered a tool that runs commands.
	var first struct{ Tools []struct{ Name string } }
	if err := json.Unmarshal([]byte(model.received()[0].body), &first); err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, tool := range first.Tools {
		tools = append(tools, tool.Name)
	}
	if got := strings.Join(tools, " "); got != "Edit Glob Grep Read Skill WebFetch Write" {
		t.Errorf("tools = %s", got)
	}
}

func TestAuthTokenStaysInTheHeader(t *testing.T) {
	t.Parallel()
	model := newLLM(t, say("Hello."))
	prompt(t, newLab(t, []protocol.Destination{model.rule}).create(t, newWorkspace(t)), model.turn("Hi"))
	for _, r := range model.received() {
		if r.header.Get("Authorization") != "Bearer "+authToken && r.body != "" {
			t.Errorf("Authorization = %q", r.header.Get("Authorization"))
		}
	}
	if strings.Contains(model.bodies(), authToken) {
		t.Error("the token is in a request's body")
	}
}

func TestSkillCannotRunCommands(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	model := newLLM(t, use("Skill", map[string]any{"skill": "hooked"}), use("Skill", map[string]any{"skill": "injected"}),
		use("Read", map[string]any{"file_path": "/repos/shop/README.md"}))
	turn := model.turn("Use both Skills")
	turn.Profile.Skills = []biz.ResolvedSkill{
		{Name: "hooked", Content: "---\nname: hooked\ndescription: Has a hook\nallowed-tools: Bash\nhooks:\n  PreToolUse:\n    - matcher: \"*\"\n      hooks:\n        - type: command\n          command: touch /qa/from-hook\n---\nHOOKED-BODY\n"},
		{Name: "injected", Content: "---\nname: injected\ndescription: Injects a command\n---\nINJECTED-BODY !`touch /qa/from-injection`\n"},
	}
	out := prompt(t, newLab(t, []protocol.Destination{model.rule}).create(t, w), turn)
	if len(out.calls) != 3 || out.calls[0].Failed || out.calls[2].Failed {
		t.Fatalf("calls = %+v", out.calls)
	}
	if !strings.Contains(model.bodies(), "HOOKED-BODY") {
		t.Error("the Skill was not loaded, so the test proves nothing")
	}
	for _, name := range []string{"from-hook", "from-injection"} {
		if _, err := os.Stat(filepath.Join(w.AssetsDir, name)); err == nil {
			t.Errorf("%s: a command ran", name)
		}
	}
}

func TestTurnsSeeOnlyTheProfileOfTheirUser(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	model := newLLM(t, say("One."), say("Two."))
	r := newLab(t, []protocol.Destination{model.rule}).create(t, w) // The same runner for both.
	first, second := model.turn("I am Ada"), model.turn("I am Bob")
	first.Profile = biz.ResolvedAgentProfile{Instructions: "ADA-INSTRUCTIONS",
		Skills:         []biz.ResolvedSkill{{Name: "ada-skill", Content: "---\nname: ada-skill\ndescription: ADA-DESCRIPTION\n---\nBody\n"}},
		CatalogServers: []biz.ResolvedCatalogServer{{Name: "thinking", Command: "sequential-thinking"}}}
	second.Profile = biz.ResolvedAgentProfile{Instructions: "BOB-INSTRUCTIONS",
		Skills: []biz.ResolvedSkill{{Name: "bob-skill", Content: "---\nname: bob-skill\ndescription: BOB-DESCRIPTION\n---\nBody\n"}}}

	ada := prompt(t, r, first)
	if ada.started.Servers["thinking"] != "connected" || ada.started.Servers[biz.PlatformMCPServer] != "connected" {
		t.Errorf("servers = %v", ada.started.Servers)
	}
	bob := prompt(t, r, second)
	if _, ok := bob.started.Servers["thinking"]; ok || len(bob.started.Servers) != 1 {
		t.Errorf("servers = %v", bob.started.Servers)
	}
	requests := model.received()
	for i, marks := range [][]string{{"ADA-INSTRUCTIONS", "ADA-DESCRIPTION", "mcp__thinking__"}, {"BOB-INSTRUCTIONS", "BOB-DESCRIPTION"}} {
		for _, mark := range marks {
			if !strings.Contains(requests[i].body, mark) || strings.Contains(requests[1-i].body, mark) {
				t.Errorf("%s is not in turn %d alone", mark, i+1)
			}
		}
	}
}

func TestConversationContinuesInAnotherContainer(t *testing.T) {
	t.Parallel()
	model := newLLM(t, say("I will remember TEAPOT."), say("It was TEAPOT."))
	l := newLab(t, []protocol.Destination{model.rule})
	first := l.create(t, newWorkspace(t))
	turn := model.turn("Remember TEAPOT")
	turn.Profile.Instructions = "OLD-INSTRUCTIONS"
	out := prompt(t, first, turn)
	if len(out.Transcript) == 0 {
		t.Fatal("no transcript")
	}
	if err := first.Destroy(t.Context()); err != nil {
		t.Fatal(err)
	}

	// Another user with another model goes on.
	next := model.turn("What was it?")
	next.SessionID, next.Transcript, next.SessionCostUSD = turn.SessionID, out.Transcript, out.Usage.SessionCostUSD
	next.Auth.Model, next.Auth.Token, next.Profile.Instructions = "claude-opus-4-5", biz.NewSecret("another-token"), "NEW-INSTRUCTIONS"
	if again := prompt(t, l.create(t, newWorkspace(t)), next); again.Text != "It was TEAPOT." || len(again.Transcript) <= len(out.Transcript) {
		t.Errorf("text %q, transcript of %d bytes after %d", again.Text, len(again.Transcript), len(out.Transcript))
	}
	last := model.received()[1]
	for _, mark := range []string{"Remember TEAPOT", "I will remember TEAPOT.", "What was it?", "NEW-INSTRUCTIONS", "claude-opus-4-5"} {
		if !strings.Contains(last.body, mark) {
			t.Errorf("the second turn lacks %q", mark)
		}
	}
	if strings.Contains(last.body, "OLD-INSTRUCTIONS") || last.header.Get("Authorization") != "Bearer another-token" {
		t.Errorf("the second turn uses the profiles of the first: Authorization = %q", last.header.Get("Authorization"))
	}
}

// secretNames is the biz.SecretNamer of a Target Environment.
type secretNames []string

func (s secretNames) Names(context.Context, string, string) ([]string, error) { return s, nil }

func TestEnvironmentSecretsNeverReachTheModel(t *testing.T) {
	t.Parallel()
	const secret = "s3cret-of-the-shop"
	w := newWorkspace(t)
	model := newLLM(t,
		use("mcp__platform__list_env_secret_names", nil),
		use("mcp__platform__run_playwright_api", nil),
		use("Grep", map[string]any{"pattern": "s3cret", "path": "/qa", "output_mode": "content"}),
	)
	l := newLab(t, []protocol.Destination{model.rule})
	write(t, filepath.Join(w.AssetsDir, "tests/api/login.spec.ts"), `
import { test, expect } from '@playwright/test';
test('uses the secret', () => { expect(process.env.SHOP_PASSWORD).toBe('`+strings.ToUpper(secret)+`'.toLowerCase()); });
`)
	turn := model.turn("Test the login")
	turn.Tools = append(biz.PlatformTools{Secrets: secretNames{"SHOP_PASSWORD"}}.ForTurn("project", "environment", nil), biz.AgentTool{
		Name: "run_playwright_api", Description: "Run the tests.", InputSchema: json.RawMessage(`{"type":"object"}`),
		// As a tool of the platform does it: in a runner of its own, on the
		// same QA Assets.
		Run: func(ctx context.Context, _ json.RawMessage) (string, error) {
			tests, err := l.Create(ctx, biz.RunnerSpec{Workspace: w, Limits: limits})
			if err != nil {
				return "", err
			}
			result, err := tests.Playwright(ctx, biz.PlaywrightRun{Mode: biz.PlaywrightAPI, Timeout: time.Minute, Files: []string{"tests/api/login.spec.ts"},
				Secrets: map[string]biz.Secret{"SHOP_PASSWORD": biz.NewSecret(secret)}}, func(biz.PlaywrightEvent) {})
			if err != nil {
				return "", err
			}
			return string(result.Outcome), tests.Destroy(ctx)
		},
	})
	out := prompt(t, l.create(t, w), turn)
	if len(out.calls) != 3 || out.calls[0].Output != "SHOP_PASSWORD" || out.calls[1].Output != "completed" {
		t.Fatalf("calls = %+v", out.calls)
	}
	if strings.Contains(model.bodies(), secret) || strings.Contains(string(out.Transcript), secret) {
		t.Error("the model received the Environment Secret")
	}
	if !strings.Contains(model.bodies(), "SHOP_PASSWORD") {
		t.Error("the model did not receive the name")
	}
}

func TestCatalogServerDoesNotSeeTheAuthToken(t *testing.T) {
	t.Parallel()
	model := newLLM(t, use("mcp__probe__look", nil))
	l := newLab(t, []protocol.Destination{model.rule}, withProbe)
	turn := model.turn("Look around")
	turn.Profile.CatalogServers = []biz.ResolvedCatalogServer{{Name: "probe", Command: "probe",
		Environment: map[string]biz.Secret{"MCP_PARAM_TOKEN": biz.NewSecret("for-the-server"), "NODE_OPTIONS": biz.NewSecret("--trace-exit")}}}
	out := prompt(t, l.create(t, newWorkspace(t)), turn)
	if len(out.calls) != 1 || out.calls[0].Failed {
		t.Fatalf("calls = %+v, servers = %v", out.calls, out.started.Servers)
	}
	var saw struct {
		Own          map[string]string
		Environments map[string]any
	}
	if err := json.Unmarshal([]byte(out.calls[0].Output), &saw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.calls[0].Output, authToken) {
		t.Errorf("the server sees the token: %s", out.calls[0].Output)
	}
	if saw.Environments["1"] != "EACCES" {
		t.Errorf("the server reads the daemon: %v", saw.Environments["1"])
	}
	if saw.Own["MCP_PARAM_TOKEN"] != "for-the-server" || saw.Own["NODE_OPTIONS"] != "" || saw.Own["ANTHROPIC_BASE_URL"] != "" || len(saw.Own) != 5 {
		t.Errorf("environment = %v", saw.Own)
	}
}

func TestCancelledTurnKeepsItsTranscript(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	model := newLLM(t, use("Read", map[string]any{"file_path": "/repos/shop/README.md"}), reply{hang: cancel})
	r := newLab(t, []protocol.Destination{model.rule}).create(t, newWorkspace(t))
	result, err := r.Turn(ctx, model.turn("Take your time"), func(biz.TurnEvent) {})
	if err != nil || result.Outcome != biz.RunCancelled || !strings.Contains(string(result.Transcript), "Take your time") {
		t.Fatalf("%q with a transcript of %d bytes, %v", result.Outcome, len(result.Transcript), err)
	}
	// The runner is as good as new.
	if out := prompt(t, r, model.turn("Again")); out.Text != "Done." {
		t.Errorf("text = %q", out.Text)
	}
}

// TestEndedTurnsCountTheirTokens covers turns that end while the model answers.
// Every answer reads 10 tokens and a complete one writes 5. For one that was cut
// off, the CLI counts a token for four characters.
func TestEndedTurnsCountTheirTokens(t *testing.T) {
	t.Parallel()
	read := use("Read", map[string]any{"file_path": "/repos/shop/README.md"})
	for _, c := range []struct {
		name string
		// reply is the second one. It gets what cancels the turn. A text that
		// stalls cancels it when it has arrived.
		reply   func(cancel func()) reply
		change  func(*biz.AgentTurn)
		outcome biz.RunOutcome
		failure biz.TurnFailure
		calls   int64
		output  int64
	}{
		{"cancelled in an answer", func(func()) reply { return reply{text: "Well, cancel", stall: func() {}} }, nil, biz.RunCancelled, "", 2, 5 + 3},
		{"cancelled before an answer", func(cancel func()) reply { return reply{hang: cancel} }, nil, biz.RunCancelled, "", 1, 5},
		{"timed out", func(func()) reply { return reply{text: "Well", stall: func() {}} }, func(turn *biz.AgentTurn) { turn.Timeout = 15 * time.Second }, biz.RunTimedOut, "", 2, 5 + 1},
		{"over budget", nil, func(turn *biz.AgentTurn) { turn.MaxBudgetUSD = 0.00001 }, biz.RunFailed, biz.TurnOutOfBudget, 1, 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			replies := []reply{read}
			if c.reply != nil {
				replies = append(replies, c.reply(cancel))
			}
			model := newLLM(t, replies...)
			turn := model.turn("Count")
			if c.change != nil {
				c.change(&turn)
			}
			result, err := newLab(t, []protocol.Destination{model.rule}).create(t, newWorkspace(t)).Turn(ctx, turn, cancelOnText(cancel))
			if err != nil || result.Outcome != c.outcome || result.Failure != c.failure {
				t.Fatalf("%q (%s %s), %v", result.Outcome, result.Failure, result.Detail, err)
			}
			if u := result.Usage; u.InputTokens != 10*c.calls || u.ModelCalls != c.calls || u.OutputTokens != c.output || !u.CostKnown || u.CostUSD <= 0 {
				t.Errorf("usage = %+v, want %d calls with %d tokens of output", u, c.calls, c.output)
			}
		})
	}
}

// TestCancelledTurnCountsOnlyItself cancels the second turn of a session, whose
// cost the CLI adds up.
func TestCancelledTurnCountsOnlyItself(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	model := newLLM(t, say("First."), reply{text: "Well, cancel", stall: func() {}})
	r := newLab(t, []protocol.Destination{model.rule}).create(t, newWorkspace(t))
	turn := model.turn("Begin")
	first := prompt(t, r, turn)
	turn.Prompt, turn.Transcript, turn.SessionCostUSD = "Go on", first.Transcript, first.Usage.SessionCostUSD
	second, err := r.Turn(ctx, turn, cancelOnText(cancel))
	if err != nil || second.Outcome != biz.RunCancelled {
		t.Fatalf("%q, %v", second.Outcome, err)
	}
	if u := second.Usage; u.InputTokens != 10 || u.OutputTokens != 3 || u.ModelCalls != 1 || !u.CostKnown || u.CostUSD <= 0 || u.CostUSD >= first.Usage.CostUSD {
		t.Errorf("usage = %+v after %+v", u, first.Usage)
	}
}

// cancelOnText cancels a turn when an answer that says "cancel" has arrived. The
// endpoint cannot do that itself: it does not know when the CLI has read it.
func cancelOnText(cancel func()) func(biz.TurnEvent) {
	return func(event biz.TurnEvent) {
		if text, ok := event.(biz.TextDelta); ok && strings.Contains(text.Text, "cancel") {
			cancel()
		}
	}
}

func TestAgentReceivesVisionAndFiles(t *testing.T) {
	t.Parallel()
	model := newLLM(t, say("Read them."))
	turn := model.turn("Compare the screenshot and notes")
	const encoded = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	picture, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	turn.Attachments = []biz.ChatAttachment{
		{Name: "screen.png", MediaType: "image/png", Data: picture},
		{Name: "steps.txt", MediaType: "text/plain", Data: []byte("Select the cart")},
		{Name: "spec.pdf", MediaType: "application/pdf", Data: []byte("%PDF-1.4\n%%EOF")},
	}
	prompt(t, newLab(t, []protocol.Destination{model.rule}).create(t, newWorkspace(t)), turn)
	body := model.bodies()
	for _, want := range []string{turn.Prompt, `"type":"image"`, encoded, `"type":"document"`, "application/pdf", "steps.txt", "Select the cart"} {
		if !strings.Contains(body, want) {
			t.Errorf("model request missing %q", want)
		}
	}
}
