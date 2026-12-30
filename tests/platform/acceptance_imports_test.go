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

type acceptanceImport struct {
	ID, ChatThreadID, ChatTurnID string
	Suggestions                  []acceptanceSuggestion
}

type acceptanceSuggestion struct {
	ID, Kind, Basis, Source, BusinessArea, Reference, Title, Description, Priority string
	Criteria                                                                       []acceptanceCriterion
	Status, RequirementID, DuplicateReference                                      string
	MissingFields                                                                  []string
}

type acceptanceImportSummary struct {
	ID, ChatThreadID                          string
	PendingCount, AppliedCount, RejectedCount int
}

const proposeTool = "propose_acceptance_requirements"

func importsPath(p project) string { return "/api/v1/projects/" + p.ID + "/acceptance-imports" }

func (c chatStage) imports(t *testing.T, thread string) []acceptanceImportSummary {
	t.Helper()
	var page struct{ Items []acceptanceImportSummary }
	c.srv.Do(t, "GET", importsPath(c.project)+"?chatThreadId="+thread, c.account.AccessToken, nil).Want(t, 200, &page)
	return page.Items
}

func (c chatStage) readImport(t *testing.T, id string) acceptanceImport {
	t.Helper()
	var read acceptanceImport
	c.srv.Do(t, "GET", importsPath(c.project)+"/"+id, c.account.AccessToken, nil).Want(t, 200, &read)
	return read
}

// propose runs a turn with an attached document and spreadsheet in which the
// agent proposes suggestions, and returns the import.
func (c chatStage) propose(t *testing.T, suggestions ...map[string]any) acceptanceImport {
	t.Helper()
	c.stack.ScriptRunner(t, fake.Script{Match: "Prepare", Turn: []fake.Step{platformTool(proposeTool, map[string]any{"suggestions": suggestions})}})
	thread := c.thread(t)
	var turn chatTurn
	c.post(t, thread.ID, c.account, "Prepare an acceptance review", map[string]any{"attachments": []map[string]any{
		{"name": "orders.md", "data": []byte("# Orders\nCustomers can cancel a paid order.\n")},
		{"name": "billing.csv", "data": []byte("reference,title\nPAY-1,Refunds\n")},
	}}).Want(t, 201, &turn)
	turn = c.await(t, turn, chatTurn.ended)
	imports := c.imports(t, thread.ID)
	if turn.Status != "completed" || len(imports) != 1 {
		t.Fatalf("turn = %+v, imports = %+v", turn, imports)
	}
	read := c.readImport(t, imports[0].ID)
	if read.ChatThreadID != thread.ID || read.ChatTurnID != turn.ID {
		t.Fatalf("import = %+v", read)
	}
	return read
}

func suggestion(kind string, fields map[string]any) map[string]any {
	s := map[string]any{"kind": kind, "basis": "documented", "source": "orders.md, Orders"}
	for name, value := range fields {
		s[name] = value
	}
	return s
}

func completeRequirement(reference, title string) map[string]any {
	return suggestion("requirement", map[string]any{"businessArea": "Order fulfilment", "reference": reference, "title": title,
		"priority": "essential", "criteria": []map[string]any{{"text": "The customer is refunded in full", "mandatory": true}}})
}

func TestAgentProposalsWaitForReview(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	libraryRequirement(t, c.srv, c.account, c.project, "PAY-1")

	read := c.propose(t,
		completeRequirement("pay-1", "Customers can cancel a paid order"),
		completeRequirement("ORD-7", "Orders are confirmed"),
		completeRequirement("ord-7", "Orders are confirmed twice"),
		suggestion("requirement", map[string]any{"basis": "inferred", "source": "", "title": "Carts are kept for a week"}),
		suggestion("exclusion", map[string]any{"description": "Gift cards"}),
	)

	type flags struct {
		Basis, Status, Duplicate string
		Missing                  []string
	}
	none := []string{}
	var got []flags
	for _, s := range read.Suggestions {
		got = append(got, flags{s.Basis, s.Status, s.DuplicateReference, s.MissingFields})
	}
	want := []flags{
		{"documented", "pending", "library", none},
		{"documented", "pending", "import", none},
		{"documented", "pending", "import", none},
		{"inferred", "pending", "", []string{"source", "businessArea", "reference", "priority", "criteria"}},
		{"documented", "pending", "", none},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("flags = %+v, want %+v", got, want)
	}
	if first := read.Suggestions[0]; first.Source != "orders.md, Orders" || first.BusinessArea != "Order fulfilment" || first.ID == "" ||
		len(first.Criteria) != 1 || !first.Criteria[0].Mandatory {
		t.Errorf("first = %+v", first)
	}

	// Nothing was added to the library.
	var library struct{ Total int }
	c.srv.Do(t, "GET", requirementsPath(c.project), c.account.AccessToken, nil).Want(t, 200, &library)
	if library.Total != 1 {
		t.Errorf("library has %d requirements, want 1", library.Total)
	}
}

func TestMalformedProposalsAreRefused(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	propose := func(suggestions ...map[string]any) fake.Step {
		return platformTool(proposeTool, map[string]any{"suggestions": suggestions})
	}
	refused := []struct {
		step fake.Step
		want string
	}{
		{propose(), "suggestions: "},
		{propose(suggestion("wish", nil)), "suggestions.0.kind: "},
		{propose(suggestion("requirement", map[string]any{"basis": "", "title": "A"})), "suggestions.0.basis: "},
		{propose(suggestion("requirement", nil)), "suggestions.0.title: "},
		{propose(suggestion("exclusion", nil)), "suggestions.0.description: "},
		{propose(completeRequirement("A-1", "A"), suggestion("requirement", map[string]any{"title": "B", "priority": "urgent"})), "suggestions.1.priority: "},
		{propose(suggestion("requirement", map[string]any{"title": "A", "result": "met"})), "unknown field"},
		{propose(suggestion("requirement", map[string]any{"title": "A", "source": strings.Repeat("s", 501)})), "suggestions.0.source: "},
		{propose(slices.Repeat([]map[string]any{suggestion("exclusion", map[string]any{"description": "x"})}, 101)...), "suggestions: "},
	}
	steps := make([]fake.Step, len(refused))
	for i, r := range refused {
		steps[i] = r.step
	}
	stack.ScriptRunner(t, fake.Script{Match: "Prepare", Turn: steps})
	thread := c.thread(t)
	turn := c.ask(t, thread.ID, c.account, "Prepare")
	if len(turn.Items) != len(refused) {
		t.Fatalf("turn = %+v", turn)
	}
	for i, r := range refused {
		if tool := turn.Items[i].Tool; tool.Status != "failed" || !strings.Contains(tool.Output, r.want) {
			t.Errorf("call %d = %+v, want %q", i+1, tool, r.want)
		}
	}
	if imports := c.imports(t, thread.ID); len(imports) != 0 {
		t.Errorf("imports = %+v, want none", imports)
	}
}

func TestOnlySelectedSuggestionsEnterTheDraft(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	read := c.propose(t,
		completeRequirement("ORD-7", "Orders are confirmed"),
		completeRequirement("ORD-8", "Orders are archived"),
		suggestion("exclusion", map[string]any{"description": "Gift cards"}),
		completeRequirement("ORD-9", "Never decided"),
	)
	review := createReview(t, c.srv, c.account, c.project, nil)
	at := importsPath(c.project) + "/" + read.ID
	ids := func(i int) string { return read.Suggestions[i].ID }

	c.srv.Do(t, "POST", at+"/reject", c.account.AccessToken, map[string]any{"suggestionIds": []string{ids(1)}}).Want(t, 200, nil)

	selected := func(suggestion, reference string) map[string]any {
		return map[string]any{"suggestionId": suggestion, "businessArea": "order FULFILMENT", "reference": reference, "title": "Orders are confirmed by email",
			"description": "Edited by QA", "priority": "important", "criteria": []map[string]any{{"text": "An email arrives", "mandatory": true}}}
	}
	apply := func(body map[string]any) support.Response {
		input := map[string]any{"reviewId": review.ID, "draftVersion": review.DraftVersion}
		for name, value := range body {
			input[name] = value
		}
		return c.srv.Do(t, "POST", at+"/apply", c.account.AccessToken, input)
	}

	// Refused requests store nothing.
	apply(nil).WantError(t, 400, "VALIDATION_FAILED")
	apply(map[string]any{"requirements": []any{selected(ids(2), "X-1")}}).WantError(t, 400, "VALIDATION_FAILED")
	apply(map[string]any{"requirements": []any{selected(ids(0), "X-1"), selected(ids(0), "X-2")}}).WantError(t, 400, "VALIDATION_FAILED")
	apply(map[string]any{"requirements": []any{selected(ids(1), "X-1")}}).WantError(t, 409, "ACCEPTANCE_IMPORT_CHANGED")
	apply(map[string]any{"requirements": []any{selected(ids(0), "X-1"), selected(ids(3), "x-1")}}).WantError(t, 409, "REQUIREMENT_REFERENCE_TAKEN")
	apply(map[string]any{"draftVersion": review.DraftVersion + 1, "requirements": []any{selected(ids(0), "X-1")}}).WantError(t, 409, "ACCEPTANCE_REVIEW_CHANGED")

	var areas []businessArea
	c.srv.Do(t, "GET", areasPath(c.project), c.account.AccessToken, nil).Want(t, 200, &areas)
	if len(areas) != 0 {
		t.Fatalf("areas after refusals = %+v, want none", areas)
	}

	var applied acceptanceImport
	apply(map[string]any{"requirements": []any{selected(ids(0), "")},
		"exclusions": []any{map[string]any{"suggestionId": ids(2), "description": "Gift cards and vouchers"}}}).Want(t, 200, &applied)

	var statuses []string
	for _, s := range applied.Suggestions {
		statuses = append(statuses, s.Status)
	}
	if want := []string{"applied", "rejected", "applied", "pending"}; !slices.Equal(statuses, want) {
		t.Errorf("statuses = %v, want %v", statuses, want)
	}
	draft := readReview(t, c.srv, c.account, c.project, review)
	if draft.Status != "draft" || len(draft.Scope.Requirements) != 1 || len(draft.Scope.Exclusions) != 1 ||
		draft.Scope.Exclusions[0].Description != "Gift cards and vouchers" {
		t.Fatalf("draft = %+v", draft)
	}
	got := draft.Scope.Requirements[0]
	var stored struct{ Source, Basis string }
	c.srv.Do(t, "GET", requirementsPath(c.project)+"/"+got.RequirementID, c.account.AccessToken, nil).Want(t, 200, &stored)
	suggested := applied.Suggestions[0]
	if suggested.Source == "" || got.Source != suggested.Source || got.Basis != suggested.Basis ||
		stored.Source != suggested.Source || stored.Basis != suggested.Basis {
		t.Errorf("source = %q/%q draft, %q/%q library, want %q/%q", got.Source, got.Basis, stored.Source, stored.Basis,
			suggested.Source, suggested.Basis)
	}
	if got.RequirementID != applied.Suggestions[0].RequirementID || got.Reference != "REQ-001" || got.BusinessAreaName != "order FULFILMENT" ||
		got.Title != "Orders are confirmed by email" || got.Description != "Edited by QA" || got.Priority != "important" ||
		len(got.Criteria) != 1 || got.Criteria[0].Text != "An email arrives" {
		t.Errorf("requirement = %+v", got)
	}
	if imports := c.imports(t, read.ChatThreadID); imports[0] != (acceptanceImportSummary{read.ID, read.ChatThreadID, 1, 2, 1}) {
		t.Errorf("summary = %+v", imports[0])
	}

	// A decision is final, and the existing area is used again.
	review = draft
	apply(map[string]any{"requirements": []any{selected(ids(0), "X-9")}}).WantError(t, 409, "ACCEPTANCE_IMPORT_CHANGED")
	c.srv.Do(t, "POST", at+"/reject", c.account.AccessToken, map[string]any{"suggestionIds": []string{ids(0)}}).WantError(t, 409, "ACCEPTANCE_IMPORT_CHANGED")
	apply(map[string]any{"requirements": []any{selected(ids(3), "ORD-9")}}).Want(t, 200, nil)
	c.srv.Do(t, "GET", areasPath(c.project), c.account.AccessToken, nil).Want(t, 200, &areas)
	if len(areas) != 1 {
		t.Errorf("areas = %+v, want one", areas)
	}

	// An agreed scope takes no suggestions.
	review = readReview(t, c.srv, c.account, c.project, review)
	review = confirmReview(t, c.srv, c.account, c.project, review)
	other := c.propose(t, completeRequirement("ORD-10", "Too late"))
	c.srv.Do(t, "POST", importsPath(c.project)+"/"+other.ID+"/apply", c.account.AccessToken, map[string]any{
		"reviewId": review.ID, "draftVersion": review.DraftVersion, "requirements": []any{selected(other.Suggestions[0].ID, "ORD-10")},
	}).WantError(t, 409, "ACCEPTANCE_REVIEW_CONFIRMED")
}

func TestImportsArePrivate(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	c := newChatStage(t, stack, stack.Start(t))
	read := c.propose(t, completeRequirement("ORD-7", "Orders are confirmed"))
	admin := c.srv.SignIn(t, biz.RoleAdmin)
	colleague := c.srv.NewAccount(t, biz.RoleQAEngineer)
	c.srv.Share(t, c.project.ID, colleague)
	billing := createProject(t, c.srv, c.account, "billing")
	at := importsPath(c.project) + "/" + read.ID
	reject := map[string]any{"suggestionIds": []string{read.Suggestions[0].ID}}

	c.srv.Do(t, "GET", at, admin.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
	var page struct{ Total int }
	c.srv.Do(t, "GET", importsPath(c.project), colleague.AccessToken, nil).Want(t, 200, &page)
	if page.Total != 0 {
		t.Errorf("%d imports listed to a colleague, want none", page.Total)
	}
	c.srv.Do(t, "GET", at, colleague.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	c.srv.Do(t, "POST", at+"/reject", colleague.AccessToken, reject).WantError(t, 404, "NOT_FOUND")
	// The caller's own other Project does not reach it.
	c.srv.Do(t, "GET", importsPath(billing)+"/"+read.ID, c.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	c.srv.Do(t, "POST", importsPath(billing)+"/"+read.ID+"/reject", c.account.AccessToken, reject).WantError(t, 404, "NOT_FOUND")
	// Nor does a review of another Project.
	foreign := createReview(t, c.srv, c.account, billing, nil)
	c.srv.Do(t, "POST", at+"/apply", c.account.AccessToken, map[string]any{"reviewId": foreign.ID, "draftVersion": foreign.DraftVersion,
		"exclusions": []any{map[string]any{"suggestionId": read.Suggestions[0].ID, "description": "x"}}}).WantError(t, 404, "NOT_FOUND")

	// The import outlives its Chat Thread.
	c.srv.Do(t, "DELETE", c.threads()+"/"+read.ChatThreadID, c.account.AccessToken, nil).Want(t, 204, nil)
	if kept := c.readImport(t, read.ID); kept.ChatThreadID != "" || len(kept.Suggestions) != 1 {
		t.Errorf("import after its thread was deleted = %+v", kept)
	}
}
