package platform_test

import (
	"crypto/rand"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type report struct {
	ID, ReviewID, Type, Template, Title, PreviousReportID, EffectiveAt string
	Version                                                            int
	Commentary, Suggestions                                            struct{ Summary, BusinessImpact, Risks, NextActions string }
	EvidenceIDs                                                        []string `json:"evidenceIds"`
	EvidenceCandidates                                                 []reportEvidence
	OmittedSections                                                    []string
	Content                                                            *reportContent
}

type reportEvidence struct{ ID, Reference, Result, Observation string }

type reportContent struct {
	ReviewName, CompletedAt string
	AgreementRevision       int
	OriginalTotal           int
	Overall                 measures
	OriginalScope           []struct{ Reference string }
	Requirements            []struct {
		Reference, Outcome string
		Criteria           []struct{ State string }
	}
	Areas     []struct{ BusinessAreaName string }
	Readiness struct {
		Status  string
		Reasons []struct{ Code, Reference string }
	}
	Problems []struct{ Reference, BusinessImpact string }
	Decision struct {
		Status    string
		Decisions []struct{ DecisionMaker, Outcome string }
	}
	Commitments     []struct{ Commitment, Owner string }
	CurrentPosition struct {
		ReviewNames []string
		Measures    measures
		Readiness   struct{ Status string }
	}
	Changes *struct {
		Since    string
		Movement struct {
			Start, End  measures
			NewFailures []struct{ Reference string }
		}
	}
	Evidence []reportEvidence
}

func reportPath(p project, id string) string {
	return "/api/v1/projects/" + url.PathEscape(p.ID) + "/acceptance-reports/" + id
}

func prepare(t *testing.T, c checkout, fields map[string]any) support.Response {
	t.Helper()
	return c.srv.Do(t, "POST", c.path("/reports"), c.by.AccessToken, fields)
}

func prepared(t *testing.T, c checkout, fields map[string]any) report {
	t.Helper()
	var r report
	prepare(t, c, fields).Want(t, 201, &r)
	return r
}

func TestReportsCountChangesFromAnEarlierReportOnly(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "reports")
	l := agreedLedger(t, srv, owner, p, 1, signOffRequirements(t, srv, owner, p))
	c := l.checkout

	confirmed := time.Now().UTC().Format(time.RFC3339Nano)
	first := prepared(t, c, map[string]any{"type": "progress"})
	if first.PreviousReportID != "" || first.Content.Changes != nil || first.Template != "executive_summary" ||
		first.Content.Overall.figures() != "2 0/0 0/0 0/0" || first.Content.OriginalTotal != 2 || first.Title == "" {
		t.Fatalf("first = %+v %+v", first, first.Content)
	}
	l.deliver(0, 2)
	l.confirmAll(0, 1, "met")
	l.confirmAll(1, 2, "failed")
	second := prepared(t, c, map[string]any{"type": "progress"})
	if second.PreviousReportID != first.ID || second.Content.Changes == nil ||
		second.Content.Changes.Movement.Start.figures() != "2 0/0 0/0 0/0" ||
		second.Content.Changes.Movement.End.figures() != "2 2/100 2/100 1/50" ||
		len(second.Content.Changes.Movement.NewFailures) != 1 {
		t.Fatalf("second = %+v %+v", second, second.Content.Changes)
	}

	// A historical selection has the figures of its time and no later report to
	// compare with.
	past := prepared(t, c, map[string]any{"type": "progress", "at": confirmed})
	if past.PreviousReportID != "" || past.Content.Changes != nil || past.Content.Overall.figures() != "2 0/0 0/0 0/0" {
		t.Errorf("past = %+v %+v", past, past.Content)
	}
	other := agreedLedger(t, srv, owner, p, 2, requirements(t, srv, owner, p, "Support", "desirable", 1))
	foreign := prepared(t, other.checkout, map[string]any{"type": "progress"})
	for name, fields := range map[string]map[string]any{
		"a later report":             {"at": confirmed, "sinceReportId": second.ID},
		"a report of another review": {"sinceReportId": foreign.ID},
		"no report":                  {"sinceReportId": "01900000-0000-7000-8000-000000000000"},
		"a future date":              {"at": "2100-01-01T00:00:00Z"},
		"a date before the scope":    {"at": "2000-01-01T00:00:00Z"},
		"not a date":                 {"at": "yesterday"},
	} {
		body := map[string]any{"type": "progress"}
		for k, v := range fields {
			body[k] = v
		}
		if res := prepare(t, c, body); res.Status != 400 {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	chosen := prepared(t, c, map[string]any{"type": "acceptance", "sinceReportId": first.ID})
	if chosen.PreviousReportID != first.ID || chosen.Template != "business_acceptance" {
		t.Errorf("chosen = %+v", chosen)
	}

	var list struct {
		Items []report
		Total int
	}
	srv.Do(t, "GET", "/api/v1/projects/"+url.PathEscape(p.ID)+"/acceptance-reports?reviewId="+c.review.ID, owner.AccessToken, nil).
		Want(t, 200, &list)
	if list.Total != 4 || list.Items[len(list.Items)-1].ID != past.ID || list.Items[0].Content != nil {
		t.Errorf("list = %+v", list)
	}
}

func TestReportTemplatesAndEditsKeepTheOfficialFigures(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	viewer, outsider := srv.NewAccount(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "templates")
	srv.Share(t, p.ID, viewer)
	l := agreedLedger(t, srv, owner, p, 1, signOffRequirements(t, srv, owner, p))
	c := l.checkout
	l.deliver(0, 2)
	l.confirmAll(0, 1, "met")

	draft := prepared(t, c, map[string]any{"type": "progress", "template": "detailed_verification"})
	if len(draft.EvidenceCandidates) != 1 || len(draft.Content.Evidence) != 0 || len(draft.OmittedSections) != 0 ||
		len(draft.Content.Requirements) != 2 || len(draft.Content.Requirements[0].Criteria) == 0 {
		t.Fatalf("draft = %+v %+v", draft, draft.Content)
	}
	path := reportPath(p, draft.ID)
	for template, omitted := range map[string][]string{
		"executive_summary":   {"original_scope", "requirements", "criteria", "areas", "evidence"},
		"business_acceptance": {"criteria"},
	} {
		var got report
		srv.Do(t, "GET", path+"?template="+template, viewer.AccessToken, nil).Want(t, 200, &got)
		if got.Template != template || !slices.Equal(got.OmittedSections, omitted) ||
			got.Content.Overall.figures() != draft.Content.Overall.figures() || got.Content.OriginalTotal != 2 ||
			got.Content.Readiness.Status != draft.Content.Readiness.Status ||
			(len(got.Content.Requirements) == 0) != slices.Contains(omitted, "requirements") ||
			len(got.Content.Requirements) > 0 && len(got.Content.Requirements[0].Criteria) != 0 {
			t.Errorf("%s = %+v %+v", template, got, got.Content)
		}
	}

	edit := map[string]any{"version": 1, "title": "Week 9", "template": "business_acceptance",
		"commentary": map[string]any{"summary": "All 2 requirements are met"},
		"evidence":   map[string]any{"ids": []string{draft.EvidenceCandidates[0].ID}}}
	var edited report
	srv.Do(t, "PATCH", path, owner.AccessToken, edit).Want(t, 200, &edited)
	if edited.Version != 2 || edited.Title != "Week 9" || edited.Commentary.Summary != "All 2 requirements are met" ||
		edited.Content.Overall.figures() != draft.Content.Overall.figures() || len(edited.Content.Evidence) != 1 ||
		edited.Content.Evidence[0].Observation != "Checked" {
		t.Errorf("edited = %+v %+v", edited, edited.Content)
	}
	srv.Do(t, "PATCH", path, owner.AccessToken, edit).WantError(t, 409, "ACCEPTANCE_REPORT_CHANGED")
	srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"version": 2,
		"evidence": map[string]any{"ids": []string{"01900000-0000-7000-8000-000000000000"}}}).WantError(t, 400, "VALIDATION_FAILED")
	// Later records leave a draft as it was prepared.
	l.confirmAll(1, 2, "met")
	var later report
	srv.Do(t, "GET", path, owner.AccessToken, nil).Want(t, 200, &later)
	if later.Content.Overall.figures() != draft.Content.Overall.figures() {
		t.Errorf("later = %+v", later.Content)
	}

	srv.Do(t, "POST", c.path("/reports"), viewer.AccessToken, map[string]any{"type": "progress"}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", path, viewer.AccessToken, edit).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", path, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}

func TestAcceptanceReportKeepsAcceptanceApartFromCurrentReadiness(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "accepted")
	s := newSignOff(t, srv, owner, p, signOffRequirements(t, srv, owner, p))
	c := checkout{t, srv, owner, p, s.review}
	l := ledger{c}
	l.deliver(0, 2)
	l.confirmAll(0, 2, "met")
	s.decide(s.assigned("Dana", "decision_maker", ""), "accepted_with_conditions")
	s.complete().Want(t, 200, nil)

	var draft acceptanceReview
	srv.Do(t, "POST", s.path("/follow-ups"), owner.AccessToken, map[string]any{"name": "Duplicate charge", "deliveryOrder": 2}).
		Want(t, 201, &draft)
	f := ledger{checkout{t, srv, owner, p, confirmReview(t, srv, owner, p, draft)}}
	f.confirmAll(0, 1, "failed")

	got := prepared(t, c, map[string]any{"type": "acceptance"}).Content
	if got.CompletedAt == "" || got.Decision.Status != "accepted_with_conditions" || len(got.Decision.Decisions) != 1 ||
		got.Overall.figures() != "2 2/100 2/100 2/100" || got.Readiness.Status != "ready" || len(got.Commitments) != 1 ||
		got.CurrentPosition.Readiness.Status != "not_ready" || !slices.Equal(got.CurrentPosition.ReviewNames, []string{"Duplicate charge"}) {
		t.Errorf("report = %+v", got)
	}
	srv.Do(t, "GET", s.path("/summary"), owner.AccessToken, nil).Want(t, 200, nil)
}

func TestTheAgentSuggestsExplanationsWithoutChangingTheReport(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	c := checkout{t, a.srv, a.account, a.project, a.review}
	draft := prepared(t, c, map[string]any{"type": "progress"})
	thread := a.thread(t)
	a.selectFocus(t, thread.ID, nil)

	call := func(name string, input map[string]any) (string, string) {
		prompt := "Explain " + rand.Text()
		a.stack.ScriptRunner(t, fake.Script{Match: prompt, Turn: []fake.Step{platformTool(name, input)}})
		turn := a.ask(t, thread.ID, a.account, prompt)
		if turn.Status != "completed" || len(turn.Items) != 1 {
			t.Fatalf("turn = %+v", turn)
		}
		return turn.Items[0].Tool.Status, turn.Items[0].Tool.Output
	}
	status, output := call("get_acceptance_report", map[string]any{})
	var read struct{ ID string }
	if status != "succeeded" || json.Unmarshal([]byte(output), &read) != nil || read.ID != draft.ID || !strings.Contains(output, "PAY-001") {
		t.Fatalf("get = %s %s", status, output)
	}
	status, output = call("suggest_report_explanations", map[string]any{"reportId": draft.ID, "summary": "Nothing is verified yet"})
	if status != "succeeded" {
		t.Fatalf("suggest = %s %s", status, output)
	}
	var got report
	a.srv.Do(t, "GET", reportPath(a.project, draft.ID), a.account.AccessToken, nil).Want(t, 200, &got)
	if got.Suggestions.Summary != "Nothing is verified yet" || got.Commentary.Summary != "" || got.Version != 1 ||
		got.Content.Overall.figures() != draft.Content.Overall.figures() {
		t.Errorf("report = %+v", got)
	}
}
