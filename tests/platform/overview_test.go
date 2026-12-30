package platform_test

import (
	"net/url"
	"reflect"
	"slices"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

type figures struct {
	ReviewIDs []string
	Measures  *measures
	Areas     []struct {
		BusinessAreaName string
		Measures         measures
	}
	Priorities []struct {
		Priority string
		Measures measures
	}
	Requirements []struct{ RequirementID, Reference, ReviewID, DeliveryStatus, Outcome string }
	Conflicts    []struct {
		RequirementID, Reference string
		ReviewIDs                []string
	}
}

// total are the measures, "conflict" when there are none.
func (f figures) total() string {
	if f.Measures == nil {
		return "conflict"
	}
	return f.Measures.figures()
}

type overview struct {
	Reviews []struct {
		ID, Name, Phase, ReleaseVersion, DeliverySequence, Status, DecisionStatus string
		DeliveryOrder, AgreementRevision                                          int
		Measures                                                                  measures
		Readiness                                                                 struct{ Status string }
		Recommendation                                                            *recommendation
		CompletedAt                                                               *string
	}
	Lines []struct {
		DeliverySequence string
		ThroughOrder     int
		Figures          figures
	}
	Combined figures
}

func overviewPath(p project) string { return "/api/v1/projects/" + p.ID + "/acceptance-overview" }

func readOverview(t *testing.T, srv *support.Server, by support.Account, p project, selected ...ledger) overview {
	t.Helper()
	query := url.Values{}
	for _, l := range selected {
		query.Add("reviewIds", l.review.ID)
	}
	var got overview
	srv.Do(t, "GET", overviewPath(p)+"?"+query.Encode(), by.AccessToken, nil).Want(t, 200, &got)
	return got
}

// deliveryLedger confirms a review of ids at a place in a delivery sequence.
func deliveryLedger(t *testing.T, srv *support.Server, by support.Account, p project, sequence string, order int, ids ...string) ledger {
	t.Helper()
	draft := createReview(t, srv, by, p, map[string]any{"deliverySequence": sequence, "deliveryOrder": order,
		"phase": "Pilot", "requirementIds": ids})
	return ledger{checkout{t, srv, by, p, confirmReview(t, srv, by, p, draft)}}
}

func TestOverviewCountsTheLatestDeliveryOfEachRequirementOnce(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "payments")
	area := createArea(t, srv, qa, p, "Payments")
	pay := createRequirement(t, srv, qa, p, requirementInput(area.ID, map[string]any{"reference": "PAY-003",
		"criteria": []acceptanceCriterion{{Text: "No duplicate charge", Mandatory: true}}})).ID

	// Delivery Order decides, not the order of creation.
	latest := deliveryLedger(t, srv, qa, p, "", 3, pay)
	first := deliveryLedger(t, srv, qa, p, "", 1, pay)
	second := deliveryLedger(t, srv, qa, p, "", 2, pay)
	first.confirmAll(0, 1, "met")
	second.confirmAll(0, 1, "met")
	latest.deliver(0, 1)
	latest.confirmAll(0, 1, "failed")

	got := readOverview(t, srv, qa, p)
	if total := got.Combined.total(); total != "1 1/100 1/100 0/0" {
		t.Errorf("combined = %s", total)
	}
	if len(got.Combined.Requirements) != 1 || got.Combined.Requirements[0].ReviewID != latest.review.ID ||
		got.Combined.Requirements[0].Outcome != "changes_required" || got.Combined.Requirements[0].Reference != "PAY-003" ||
		!slices.Equal(got.Combined.ReviewIDs, []string{latest.review.ID}) {
		t.Errorf("combined = %+v", got.Combined)
	}
	if len(got.Combined.Areas) != 1 || got.Combined.Areas[0].Measures.figures() != "1 1/100 1/100 0/0" ||
		len(got.Combined.Priorities) != 3 || got.Combined.Priorities[0].Measures.figures() != "1 1/100 1/100 0/0" {
		t.Errorf("breakdown = %+v %+v", got.Combined.Areas, got.Combined.Priorities)
	}
	var rows []string
	for _, r := range got.Reviews {
		rows = append(rows, r.ID+" "+r.Phase+" "+r.Status+" "+r.Measures.figures()+" "+r.Readiness.Status+" "+r.DecisionStatus)
	}
	want := []string{
		first.review.ID + " Pilot confirmed 1 0/0 1/100 1/100 ready ",
		second.review.ID + " Pilot confirmed 1 0/0 1/100 1/100 ready ",
		latest.review.ID + " Pilot confirmed 1 1/100 1/100 0/0 not_ready ",
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("reviews = %q, want %q", rows, want)
	}

	// The earlier comparison stays available.
	earlier := readOverview(t, srv, qa, p, second)
	if total := earlier.Combined.total(); total != "1 0/0 1/100 1/100" || len(earlier.Lines) != 1 ||
		earlier.Lines[0].ThroughOrder != 2 || len(earlier.Reviews) != 3 {
		t.Errorf("through 2 = %s %+v", total, earlier.Lines)
	}

	// A recorded decision and the advice show on their review.
	s := signOff{t: t, srv: srv, by: qa, p: p, review: first.review}
	s.decide(s.assigned("Dana", "decision_maker", ""), "accepted")
	latest.recommend("not_ready").Want(t, 201, nil)
	got = readOverview(t, srv, qa, p)
	if got.Reviews[0].DecisionStatus != "accepted" || got.Reviews[2].Recommendation == nil ||
		got.Reviews[2].Recommendation.Status != "not_ready" || got.Reviews[0].Recommendation != nil {
		t.Errorf("reviews = %+v", got.Reviews)
	}
}

func TestOverviewNeverResolvesParallelDeliveriesByItself(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "parallel")
	ids := requirements(t, srv, qa, p, "Payments", "essential", 4)

	shop := deliveryLedger(t, srv, qa, p, "Shop", 1, ids[0])
	shop.confirmAll(0, 1, "met")
	mobile := deliveryLedger(t, srv, qa, p, "Mobile", 1, ids[1], ids[2], ids[3])

	// Reviews of uneven sizes weigh by requirement, not by review.
	got := readOverview(t, srv, qa, p)
	if total := got.Combined.total(); total != "4 0/0 1/25 1/25" || len(got.Lines) != 2 ||
		got.Lines[0].DeliverySequence != "Mobile" || got.Lines[0].Figures.total() != "3 0/0 0/0 0/0" ||
		got.Lines[1].Figures.total() != "1 0/0 1/100 1/100" {
		t.Errorf("uneven = %s %+v", total, got.Lines)
	}

	// A requirement in two lines has no one delivery, however new one is.
	till := deliveryLedger(t, srv, qa, p, "till", 7, ids[0])
	got = readOverview(t, srv, qa, p)
	if got.Combined.total() != "conflict" || len(got.Combined.Areas) != 0 || len(got.Combined.Conflicts) != 1 ||
		got.Combined.Conflicts[0].RequirementID != ids[0] ||
		!slices.Equal(got.Combined.Conflicts[0].ReviewIDs, []string{shop.review.ID, till.review.ID}) {
		t.Errorf("overlap = %+v", got.Combined)
	}
	// The requirements listed are those that the lines count.
	var listed []string
	for _, q := range got.Combined.Requirements {
		listed = append(listed, q.ReviewID)
	}
	counted := 0
	for _, line := range got.Lines {
		counted += len(line.Figures.Requirements)
	}
	if len(listed) != counted || !slices.Contains(listed, till.review.ID) || !slices.Contains(listed, shop.review.ID) {
		t.Errorf("listed %d of %d counted: %v", len(listed), counted, listed)
	}
	// Each parallel release is selected on its own.
	for name, want := range map[string]struct {
		selected []ledger
		total    string
	}{
		"shop":            {[]ledger{shop}, "1 0/0 1/100 1/100"},
		"till":            {[]ledger{till}, "1 0/0 0/0 0/0"},
		"shop and mobile": {[]ledger{shop, mobile}, "4 0/0 1/25 1/25"},
		"shop and till":   {[]ledger{shop, till}, "conflict"},
	} {
		if total := readOverview(t, srv, qa, p, want.selected...).Combined.total(); total != want.total {
			t.Errorf("%s = %s, want %s", name, total, want.total)
		}
	}

	// Two reviews with one order need the choice too, within their line.
	tie := deliveryLedger(t, srv, qa, p, "shop", 1, ids[0])
	got = readOverview(t, srv, qa, p, shop, tie)
	if len(got.Lines) != 1 || got.Lines[0].Figures.total() != "conflict" || got.Combined.total() != "conflict" {
		t.Errorf("tie = %+v", got.Lines)
	}
	if total := readOverview(t, srv, qa, p, shop).Combined.total(); total != "1 0/0 1/100 1/100" {
		t.Errorf("chosen = %s", total)
	}
	if total := readOverview(t, srv, qa, p, tie).Combined.total(); total != "1 0/0 0/0 0/0" {
		t.Errorf("chosen = %s", total)
	}
}

func TestOverviewWithoutScopeAndAcrossProjects(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	empty := createProject(t, srv, qa, "empty")
	other := createProject(t, srv, qa, "other")
	ids := requirements(t, srv, qa, other, "Payments", "essential", 1)
	theirs := deliveryLedger(t, srv, qa, other, "", 1, ids[0])

	createReview(t, srv, qa, empty, map[string]any{"deliveryOrder": 1})
	got := readOverview(t, srv, qa, empty)
	if total := got.Combined.total(); total != "0 0/- 0/- 0/-" || len(got.Lines) != 0 || len(got.Reviews) != 1 ||
		got.Reviews[0].Status != "draft" || got.Reviews[0].Measures.figures() != "0 0/- 0/- 0/-" ||
		got.Reviews[0].Readiness.Status != "insufficient_evidence" {
		t.Errorf("zero scope = %s %+v", total, got)
	}

	srv.Do(t, "GET", overviewPath(empty)+"?reviewIds="+theirs.review.ID, qa.AccessToken, nil).Want(t, 400, nil)
	outsider := srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Do(t, "GET", overviewPath(other), outsider.AccessToken, nil).Want(t, 404, nil)
}

func TestOverviewAtADateHasOnlyWhatExistedThen(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "as-of")
	ids := requirements(t, srv, qa, p, "Payments", "essential", 1)
	first := deliveryLedger(t, srv, qa, p, "", 1, ids...)
	between := time.Now().UTC().Format(time.RFC3339Nano)
	srv.Do(t, "POST", first.path("/complete"), qa.AccessToken,
		map[string]any{"agreementRevision": first.review.AgreementRevision}).Want(t, 200, nil)
	deliveryLedger(t, srv, qa, p, "", 2, ids...)

	read := func(query string) overview {
		t.Helper()
		var got overview
		srv.Do(t, "GET", overviewPath(p)+query, qa.AccessToken, nil).Want(t, 200, &got)
		return got
	}
	if got := read(""); len(got.Reviews) != 2 || got.Reviews[0].CompletedAt == nil || got.Reviews[1].CompletedAt != nil {
		t.Errorf("now = %+v", got.Reviews)
	}
	if got := read("?" + url.Values{"at": {between}}.Encode()); len(got.Reviews) != 1 || got.Reviews[0].ID != first.review.ID ||
		got.Reviews[0].CompletedAt != nil {
		t.Errorf("then = %+v", got.Reviews)
	}
}
