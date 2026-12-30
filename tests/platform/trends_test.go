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

type checkpoint struct {
	Date      string `json:"date"`
	Delivered int    `json:"delivered"`
	Verified  int    `json:"verified"`
	Met       int    `json:"met"`
}

type deliveryPlan struct {
	Version     int
	TargetDate  string
	Checkpoints []checkpoint
	RecordedBy  struct{ Name string }
	RecordedAt  string
}

type deliveryPlans struct {
	Current *deliveryPlan
	History []deliveryPlan
}

// day is n days from today as YYYY-MM-DD.
func day(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly) }

func (l ledger) plan(version int, targetDate string, checkpoints ...checkpoint) support.Response {
	l.t.Helper()
	return l.srv.Do(l.t, "POST", l.path("/plan"), l.by.AccessToken,
		map[string]any{"version": version, "targetDate": targetDate, "checkpoints": checkpoints})
}

func (l ledger) plans() deliveryPlans {
	l.t.Helper()
	var got deliveryPlans
	l.srv.Do(l.t, "GET", l.path("/plan"), l.by.AccessToken, nil).Want(l.t, 200, &got)
	return got
}

func TestDeliveryPlanKeepsEveryRevision(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "plans")
	l := deliveryLedger(t, srv, qa, p, "", 1, requirements(t, srv, qa, p, "Payments", "essential", 1)...)

	if got := l.plans(); got.Current != nil || len(got.History) != 0 {
		t.Fatalf("before any plan = %+v", got)
	}
	// Checkpoints come back by date.
	l.plan(0, day(30), checkpoint{day(20), 100, 90, 80}, checkpoint{day(10), 50, 40, 30}).Want(t, 201, nil)
	l.plan(1, "").Want(t, 201, nil)
	got := l.plans()
	if len(got.History) != 2 || got.Current == nil || got.Current.Version != 2 || got.Current.TargetDate != "" ||
		len(got.Current.Checkpoints) != 0 || got.History[0].TargetDate != day(30) || got.History[0].RecordedBy.Name == "" ||
		!slices.Equal(got.History[0].Checkpoints, []checkpoint{{day(10), 50, 40, 30}, {day(20), 100, 90, 80}}) {
		t.Errorf("plans = %+v", got)
	}

	// A change that starts from an earlier plan is refused.
	l.plan(1, day(40)).WantError(t, 409, "DELIVERY_PLAN_CHANGED")
	l.plan(2, "next week").WantError(t, 400, "VALIDATION_FAILED")
	l.plan(2, "", checkpoint{"2026-13-01", 1, 1, 1}).WantError(t, 400, "VALIDATION_FAILED")
	l.plan(2, "", checkpoint{day(1), 1, 1, 1}, checkpoint{day(1), 2, 2, 2}).WantError(t, 400, "VALIDATION_FAILED")
	l.plan(2, "", checkpoint{day(1), 101, 1, 1}).WantError(t, 400, "VALIDATION_FAILED")

	viewer, outsider := srv.NewAccount(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Share(t, p.ID, viewer)
	srv.Do(t, "POST", l.path("/plan"), viewer.AccessToken, map[string]any{"version": 2}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", l.path("/plan"), viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "GET", l.path("/plan"), outsider.AccessToken, nil).Want(t, 404, nil)
}

type criterionEvent struct {
	At, RequirementID, Reference, Title, Priority, CriterionText, Kind, Reason, BusinessImpact string
}

type requirementRef struct{ RequirementID, Reference, Title, Priority string }

type trend struct {
	ReviewID, From, To string
	Plan               *deliveryPlan
	Points             []struct {
		At                string
		AgreementRevision int
		Measures          measures
	}
	Checkpoints []struct {
		Planned checkpoint
		Actual  *measures
	}
	Movement struct {
		Start, End measures
		Changes    []struct {
			RequirementID, Measure string
			Added                  bool
		}
		ScopeChanges []struct {
			AgreementRevision       int
			Added, Removed, Revised []requirementRef
		}
		WithdrawnEvidence, Regressions, Recoveries, NewFailures []criterionEvent
		Problems                                                []struct {
			RequirementID, Priority, CriterionText, Status, BusinessImpact, Since string
			Regressions                                                           int
		}
		Summary struct {
			OutstandingRequirementIds, RestoredRequirementIds, RecurringRequirementIds, AffectedEssentialRequirementIds []string
		}
	}
}

func (l ledger) trend(query url.Values) trend {
	l.t.Helper()
	var got trend
	l.srv.Do(l.t, "GET", l.path("/trend")+"?"+query.Encode(), l.by.AccessToken, nil).Want(l.t, 200, &got)
	return got
}

// about are the events as "reference criterion".
func about(events []criterionEvent) []string {
	var texts []string
	for _, e := range events {
		texts = append(texts, e.RequirementID+" "+e.Kind)
	}
	return texts
}

func TestTrendExplainsScopeGrowthApartFromLostFunctionality(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "trend")
	ids := requirements(t, srv, qa, p, "Payments", "essential", 3)
	a, b, c := ids[0], ids[1], ids[2]
	l := deliveryLedger(t, srv, qa, p, "", 1, a, b)
	l.deliver(0, 2)
	l.confirmAll(0, 2, "met")
	history := l.progress().History
	previousUpdate := history[len(history)-1].At
	before := l.trend(url.Values{"to": {previousUpdate}})

	l.plan(0, day(20), checkpoint{day(10), 100, 100, 100}, checkpoint{day(-1), 10, 0, 0}, checkpoint{day(0), 100, 90, 80}).Want(t, 201, nil)

	// The scope grows, one capability breaks and comes back twice, another
	// stays broken, and evidence is withdrawn.
	change := propose(t, srv, qa, p, l.review, map[string]any{"additions": []string{c}})
	decide(t, srv, qa, p, l.review, change, "approved").Want(t, 200, nil)
	l.review = readReview(t, srv, qa, p, l.review)
	l.confirmAll(0, 1, "failed")
	l.confirmAll(0, 1, "met")
	l.confirmAll(0, 1, "failed")
	l.confirmAll(0, 1, "met")
	var broken attempt
	srv.Do(t, "POST", l.path("/verification-attempts"), qa.AccessToken, l.input(1, map[string]any{"result": "failed",
		"observer": "Dana", "observedOn": "2026-03-03", "observation": "Checked", "businessImpact": "No refunds"})).Want(t, 201, &broken)
	l.confirm(broken).Want(t, 200, nil)
	restored := l.trend(url.Values{"from": {previousUpdate}}).Movement.Summary.RestoredRequirementIds
	if !slices.Equal(restored, []string{a}) {
		t.Errorf("restored = %q, want %q", restored, a)
	}
	// Withdrawn evidence no longer shows a capability as restored.
	l.reverify(0).Want(t, 201, nil)

	got := l.trend(url.Values{"from": {previousUpdate}})
	m := got.Movement
	if m.Start.figures() != "2 2/100 2/100 2/100" || m.End.figures() != "3 2/66.7 1/33.3 0/0" {
		t.Errorf("moved from %s to %s", m.Start.figures(), m.End.figures())
	}
	if n := len(got.Points); n < 3 || got.Points[0].At != previousUpdate || got.Points[0].Measures.figures() != m.Start.figures() ||
		got.Points[n-1].At != got.To || got.Points[n-1].Measures.figures() != m.End.figures() {
		t.Errorf("points = %+v", got.Points)
	}
	if len(m.ScopeChanges) != 1 || m.ScopeChanges[0].AgreementRevision != 2 || len(m.ScopeChanges[0].Added) != 1 ||
		m.ScopeChanges[0].Added[0].RequirementID != c || m.ScopeChanges[0].Added[0].Reference == "" ||
		len(m.ScopeChanges[0].Removed)+len(m.ScopeChanges[0].Revised) != 0 {
		t.Errorf("scope changes = %+v", m.ScopeChanges)
	}
	if want := []string{a + " regression", a + " regression", b + " regression"}; !slices.Equal(about(m.Regressions), want) {
		t.Errorf("regressions = %q, want %q", about(m.Regressions), want)
	}
	if want := []string{a + " regression", a + " regression"}; !slices.Equal(about(m.Recoveries), want) {
		t.Errorf("recoveries = %q, want %q", about(m.Recoveries), want)
	}
	if len(m.WithdrawnEvidence) != 1 || m.WithdrawnEvidence[0].RequirementID != a ||
		m.WithdrawnEvidence[0].Reason != "The provider changed" || len(m.NewFailures) != 0 {
		t.Errorf("withdrawn = %+v, new = %+v", m.WithdrawnEvidence, m.NewFailures)
	}
	if len(m.Problems) != 1 || m.Problems[0].RequirementID != b || m.Problems[0].Status != "previously_working" ||
		m.Problems[0].Priority != "essential" || m.Problems[0].BusinessImpact != "No refunds" ||
		m.Problems[0].Regressions != 1 || m.Problems[0].Since != m.Regressions[2].At {
		t.Errorf("problems = %+v", m.Problems)
	}
	s := m.Summary
	if !slices.Equal(s.OutstandingRequirementIds, []string{b}) || len(s.RestoredRequirementIds) != 0 ||
		!slices.Equal(s.RecurringRequirementIds, []string{a}) || !slices.Equal(s.AffectedEssentialRequirementIds, []string{a, b}) {
		t.Errorf("summary = %+v", s)
	}

	// A later period has nothing restored since its start.
	later := l.trend(url.Values{"from": {got.To}}).Movement
	if len(later.Regressions)+len(later.Recoveries)+len(later.ScopeChanges)+len(later.Changes) != 0 ||
		len(later.Summary.RestoredRequirementIds) != 0 || len(later.Problems) != 1 {
		t.Errorf("later = %+v", later)
	}

	// Plan beside actuals: nothing was agreed yesterday, and a future date has
	// no actual.
	if len(got.Checkpoints) != 3 || got.Plan == nil || got.Plan.TargetDate != day(20) ||
		got.Checkpoints[0].Actual == nil || got.Checkpoints[0].Actual.figures() != "0 0/- 0/- 0/-" ||
		got.Checkpoints[1].Actual == nil || got.Checkpoints[1].Actual.figures() != m.End.figures() ||
		got.Checkpoints[1].Planned != (checkpoint{day(0), 100, 90, 80}) || got.Checkpoints[2].Actual != nil {
		t.Errorf("checkpoints = %+v, plan = %+v", got.Checkpoints, got.Plan)
	}

	// An earlier date keeps its figures, without the plan recorded later.
	again := l.trend(url.Values{"to": {previousUpdate}})
	if !reflect.DeepEqual(again, before) || again.Plan != nil || len(again.Checkpoints) != 0 {
		t.Errorf("earlier = %+v, want %+v", again, before)
	}

	l.srv.Do(t, "GET", l.path("/trend")+"?from=yesterday", qa.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
	l.srv.Do(t, "GET", l.path("/trend")+"?"+url.Values{"from": {got.To}, "to": {previousUpdate}}.Encode(), qa.AccessToken, nil).
		WantError(t, 400, "VALIDATION_FAILED")
}

func TestOverviewKeepsEarlierFiguresOfParallelDeliveries(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "dated")
	ids := requirements(t, srv, qa, p, "Payments", "essential", 2)
	shop := deliveryLedger(t, srv, qa, p, "Shop", 1, ids[0])
	shop.confirmAll(0, 1, "met")
	mobile := deliveryLedger(t, srv, qa, p, "Mobile", 1, ids[1])
	history := mobile.progress().History
	then := history[len(history)-1].At

	// Later records: a failure, a decision and advice.
	shop.confirmAll(0, 1, "failed")
	s := signOff{t: t, srv: srv, by: qa, p: p, review: shop.review}
	s.decide(s.assigned("Dana", "decision_maker", ""), "changes_required")
	mobile.recommend("insufficient_evidence").Want(t, 201, nil)

	at := func(selected ...ledger) overview {
		t.Helper()
		query := url.Values{"at": {then}}
		for _, l := range selected {
			query.Add("reviewIds", l.review.ID)
		}
		var got overview
		srv.Do(t, "GET", overviewPath(p)+"?"+query.Encode(), qa.AccessToken, nil).Want(t, 200, &got)
		return got
	}
	got := at()
	if got.Combined.total() != "2 0/0 1/50 1/50" || got.Reviews[0].Recommendation != nil || got.Reviews[1].DecisionStatus != "" {
		t.Errorf("then = %s %+v", got.Combined.total(), got.Reviews)
	}
	if total := at(shop).Combined.total(); total != "1 0/0 1/100 1/100" {
		t.Errorf("shop then = %s", total)
	}
	now := readOverview(t, srv, qa, p)
	if now.Combined.total() != "2 0/0 1/50 0/0" || now.Reviews[0].Recommendation == nil ||
		now.Reviews[1].DecisionStatus != "changes_required" {
		t.Errorf("now = %s %+v", now.Combined.total(), now.Reviews)
	}
	srv.Do(t, "GET", overviewPath(p)+"?at=yesterday", qa.AccessToken, nil).WantError(t, 400, "VALIDATION_FAILED")
}
