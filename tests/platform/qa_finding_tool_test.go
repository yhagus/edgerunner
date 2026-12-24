package platform_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

// draftsOf returns the findings that the agent of the thread drafted.
func (c chatStage) draftsOf(t *testing.T, thread string) []qaFinding {
	t.Helper()
	var page struct{ Items []struct{ ID string } }
	c.srv.Do(t, "GET", findingsPath(c.project)+"?status=draft&limit=100", c.account.AccessToken, nil).Want(t, 200, &page)
	var drafts []qaFinding
	for _, item := range page.Items {
		if f := c.finding(t, item.ID); f.ChatThreadID == thread {
			drafts = append(drafts, f)
		}
	}
	return drafts
}

func TestAgentDraftsQAFindings(t *testing.T) {
	t.Parallel()
	const secret = "agent-secret-value-9"
	remote := support.NewRemote(t)
	scanned := remote.Commit(t, "main", "src/login.ts", "const fallback = '"+secret+"'\nlogin(fallback)\n")
	stack := support.NewStack(t, localRemotes)
	c := newChatStage(t, stack, stack.Start(t))
	repo := c.register(t, "Shop front", remote.URL, "").ID
	c.tracker.await(t, repo, syncedAt(scanned))
	stack.KeepSecret(secret)
	c.srv.Do(t, "POST", environmentsPath(c.project)+"/"+c.environment+"/secrets", c.account.AccessToken,
		map[string]string{"key": "QA_PASSWORD", "value": secret}).Want(t, 201, nil)
	c.srv.Do(t, "POST", environmentsPath(c.project)+"/"+c.environment+"/secrets", c.account.AccessToken,
		map[string]string{"key": "QA_USER", "value": "ana"}).Want(t, 201, nil)
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{writeStep("report.json", "{}")}})
	dev := environment{tracker: c.tracker, id: c.environment}
	run := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	billing := createProject(t, c.srv, c.account, "billing")

	thread := c.thread(t)
	stack.ScriptRunner(t, fake.Script{Match: "Look", Turn: []fake.Step{{Text: "Ready."}}})
	looked := c.ask(t, thread.ID, c.account, "Look")
	if len(looked.Repositories) != 1 {
		t.Fatalf("turn = %+v", looked)
	}
	folder := looked.Repositories[0].Folder
	code := func(fields map[string]any) []any {
		r := map[string]any{"repository": folder, "path": "src/login.ts", "startLine": 1, "endLine": 2}
		for name, value := range fields {
			r[name] = value
		}
		return []any{r}
	}
	draft := func(fields map[string]any) fake.Step {
		return platformTool("create_qa_finding_draft", findingInput(fields))
	}
	stack.ScriptRunner(t, fake.Script{Match: "Report", Turn: []fake.Step{
		draft(map[string]any{"title": "Signs in with " + secret, "description": "Uses " + secret[:8] + "\x00" + secret[8:], "steps": []string{"Type " + secret + " as ana"},
			"testRunId": run.ID, "codeReferences": code(nil)}),
		draft(map[string]any{"severity": "urgent"}),
		draft(map[string]any{"codeReferences": code(map[string]any{"repository": "billing"})}),
		draft(map[string]any{"codeReferences": code(map[string]any{"path": "src/gone.ts"})}),
		draft(map[string]any{"testRunId": unknownID}),
		draft(map[string]any{"status": "open"}),
		draft(map[string]any{"projectId": billing.ID}),
	}})
	turn := c.ask(t, thread.ID, c.account, "Report")
	if turn.Status != "completed" || len(turn.Items) != 7 {
		t.Fatalf("turn = %+v", turn)
	}
	drafts := c.draftsOf(t, thread.ID)
	if len(drafts) != 1 {
		t.Fatalf("drafts = %+v, want one", drafts)
	}
	f := drafts[0]
	for i, want := range []string{f.ID, "severity: ", "codeReferences.0.repository: ", "codeReferences.0.path: ", "testRunId: ", "unknown field", "unknown field"} {
		if tool := turn.Items[i].Tool; !strings.Contains(tool.Output, want) || (tool.Status == "succeeded") != (i == 0) {
			t.Errorf("call %d = %+v, want %q", i+1, tool, want)
		}
	}
	reference := codeReference{repo, "Shop front", "main", scanned, "src/login.ts", 1, 2, "const fallback = '[REDACTED]'\nlogin(fallback)", false, true}
	if f.Origin != "agent" || f.Status != "draft" || f.ChatTurnID != turn.ID || f.CreatedBy.ID != c.account.ID ||
		f.Title != "Signs in with [REDACTED]" || f.Description != "Uses [REDACTED]" || !reflect.DeepEqual(f.Steps, []string{"Type [REDACTED] as [REDACTED]"}) ||
		f.TestRun == nil || f.TestRun.ID != run.ID || f.Environment == nil || f.Environment.ID != c.environment ||
		!reflect.DeepEqual(f.CodeReferences, []codeReference{reference}) {
		t.Errorf("draft = %+v", f)
	}
	if markdown := c.exportFinding(t, f.ID); !strings.Contains(markdown, "- **Status:** Draft, written by the agent and not reviewed yet\n") {
		t.Errorf("export does not mark the draft:\n%s", markdown)
	}

	// A user accepts it, and it survives the conversation.
	c.changeFinding(t, f.ID, map[string]any{"status": "open"}).Want(t, 200, nil)
	c.srv.Do(t, "DELETE", c.threads()+"/"+thread.ID, c.account.AccessToken, nil).Want(t, 204, nil)
	if f = c.finding(t, f.ID); f.Origin != "agent" || f.Status != "open" || f.ChatThreadID != "" || f.ChatTurnID != "" {
		t.Errorf("finding after its thread was deleted = %+v", f)
	}
}

func TestAgentDraftsAreBounded(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	step := platformTool("create_qa_finding_draft", findingInput(nil))
	stack.ScriptRunner(t, fake.Script{Match: "Report", Turn: slices.Repeat([]fake.Step{step}, 22)})
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Report")
	if drafts := c.draftsOf(t, thread.ID); len(drafts) != 20 {
		t.Errorf("%d drafts, want 20", len(drafts))
	}
	if last := turn.Items[len(turn.Items)-1].Tool; last.Status != "failed" || !strings.Contains(last.Output, "20 draft QA Findings") {
		t.Errorf("last call = %+v", last)
	}
}

// A role may allow prompts and not QA Findings.
func TestAgentNeedsThePermissionToDraftQAFindings(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, fake.Script{Match: "Report", Turn: []fake.Step{platformTool("create_qa_finding_draft", findingInput(nil))}})
	grants := slices.DeleteFunc(slices.Clone(biz.SystemRoles()[1].Permissions), func(p string) bool { return p == "qa_findings:create" })
	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, grants...)
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Report")
	if len(turn.Items) != 1 || !strings.Contains(turn.Items[0].Tool.Output, "may not create QA Findings") {
		t.Errorf("turn = %+v", turn)
	}
	if drafts := c.draftsOf(t, thread.ID); len(drafts) != 0 {
		t.Errorf("drafts = %+v, want none", drafts)
	}
}
