package platform_test

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

type reportSchedule struct {
	ID, ReviewID, ReviewName, Template, Cron, TimeZone, LatestReportID string
	Enabled                                                            bool
	Suspension                                                         *struct{ Code, Message string }
	Owner                                                              *userRef
	NextRunAt                                                          *time.Time
	LastDue                                                            *struct {
		DueAt                  time.Time
		Outcome, Code, Message string
	}
}

type scheduledReport struct {
	report
	ScheduleID   string
	ScheduledFor *time.Time
	CreatedBy    userRef
}

func reportSchedulesPath(p project) string {
	return "/api/v1/projects/" + p.ID + "/report-schedules"
}

// reporting is a Project with a confirmed review whose reports are scheduled.
type reporting struct {
	ledger
	db *sql.DB
}

func newReporting(t *testing.T, stack *support.Stack, slug string) reporting {
	t.Helper()
	db := stack.OpenDB(t)
	srv := stack.Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, slug)
	return reporting{ledger: agreedLedger(t, srv, owner, p, 1, signOffRequirements(t, srv, owner, p)), db: db}
}

func (r reporting) input(fields map[string]any) map[string]any {
	body := map[string]any{"reviewId": r.review.ID, "cron": "0 8 * * 1", "timeZone": "Asia/Jakarta"}
	for k, v := range fields {
		body[k] = v
	}
	return body
}

func (r reporting) create(by support.Account, fields map[string]any) reportSchedule {
	r.t.Helper()
	var s reportSchedule
	r.srv.Do(r.t, "POST", reportSchedulesPath(r.p), by.AccessToken, r.input(fields)).Want(r.t, 201, &s)
	return s
}

func (r reporting) schedule(id string) reportSchedule {
	r.t.Helper()
	var s reportSchedule
	r.srv.Do(r.t, "GET", reportSchedulesPath(r.p)+"/"+id, r.by.AccessToken, nil).Want(r.t, 200, &s)
	return s
}

// fire makes the schedule due at due and waits for what comes of it.
func (r reporting) fire(id string, due time.Time) reportSchedule {
	r.t.Helper()
	if _, err := r.db.ExecContext(r.t.Context(), "UPDATE report_schedules SET next_run_at = $2, last_due_at = NULL, last_outcome = '' WHERE id = $1", id, due); err != nil {
		r.t.Fatal(err)
	}
	return support.Await(r.t, testRunTimeout, func() reportSchedule { return r.schedule(id) },
		func(s reportSchedule) bool { return s.LastDue != nil && s.LastDue.DueAt.Equal(due) },
		func(s reportSchedule) string { return fmt.Sprintf("schedule stays %+v\n%s", s, r.srv.Logs()) })
}

// drafts returns the reports of the Project, the latest effective date first.
func (r reporting) drafts() []scheduledReport {
	r.t.Helper()
	var list struct{ Items []scheduledReport }
	r.srv.Do(r.t, "GET", "/api/v1/projects/"+r.p.ID+"/acceptance-reports", r.by.AccessToken, nil).Want(r.t, 200, &list)
	return list.Items
}

func (r reporting) draft(id string) scheduledReport {
	r.t.Helper()
	var got scheduledReport
	r.srv.Do(r.t, "GET", reportPath(r.p, id), r.by.AccessToken, nil).Want(r.t, 200, &got)
	return got
}

func dueNow() time.Time { return time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond) }

func TestReportScheduleLifecycle(t *testing.T) {
	t.Parallel()
	r := newReporting(t, support.NewStack(t, nil), "report-schedules")
	srv, path := r.srv, reportSchedulesPath(r.p)
	viewer := srv.NewAccount(t, biz.RoleViewer)
	srv.Share(t, r.p.ID, viewer)

	s := r.create(r.by, nil)
	if s.ReviewID != r.review.ID || s.ReviewName != r.review.Name || s.Template != "executive_summary" || !s.Enabled ||
		s.Owner == nil || s.Owner.ID != r.by.ID || s.LastDue != nil || s.LatestReportID != "" {
		t.Errorf("new schedule = %+v", s)
	}
	if next := s.NextRunAt; next == nil || next.UTC().Weekday() != time.Monday || next.UTC().Hour() != 1 || time.Until(*next) <= 0 {
		t.Errorf("next run = %v, want the next Monday 08:00 in Jakarta", s.NextRunAt)
	}
	srv.Do(t, "POST", path, r.by.AccessToken, r.input(nil)).WantError(t, 409, "REPORT_SCHEDULE_EXISTS")

	patch := func(fields map[string]any) reportSchedule {
		t.Helper()
		var changed reportSchedule
		srv.Do(t, "PATCH", path+"/"+s.ID, r.by.AccessToken, fields).Want(t, 200, &changed)
		return changed
	}
	if got := patch(map[string]any{"cron": "0 8 1 * *", "timeZone": "UTC", "template": "detailed_verification"}); got.NextRunAt.UTC().Day() != 1 ||
		got.NextRunAt.UTC().Hour() != 8 || got.Template != "detailed_verification" {
		t.Errorf("changed schedule = %+v", got)
	}
	if got := patch(map[string]any{"enabled": false}); got.Enabled || got.NextRunAt != nil || got.Suspension != nil {
		t.Errorf("stopped schedule = %+v", got)
	}
	if got := patch(map[string]any{"enabled": true}); !got.Enabled || got.NextRunAt == nil {
		t.Errorf("enabled schedule = %+v", got)
	}

	draft := createReview(t, srv, r.by, r.p, map[string]any{"name": "Draft", "deliveryOrder": 2})
	srv.Do(t, "POST", path, r.by.AccessToken, r.input(map[string]any{"reviewId": draft.ID})).
		WantError(t, 409, "ACCEPTANCE_REVIEW_NOT_CONFIRMED")
	for field, value := range map[string]any{"cron": "* * * *", "timeZone": "Mars/Olympus", "template": "other",
		"reviewId": "01900000-0000-7000-8000-000000000000"} {
		srv.Do(t, "POST", path, r.by.AccessToken, r.input(map[string]any{field: value})).WantError(t, 400, "VALIDATION_FAILED")
	}

	var list []reportSchedule
	srv.Do(t, "GET", path+"?reviewId="+r.review.ID, viewer.AccessToken, nil).Want(t, 200, &list)
	if len(list) != 1 || list[0].ID != s.ID {
		t.Errorf("schedules = %+v", list)
	}
	srv.Do(t, "GET", path+"?reviewId="+draft.ID, viewer.AccessToken, nil).Want(t, 200, &list)
	if len(list) != 0 {
		t.Errorf("schedules of another review = %+v", list)
	}

	elsewhere := createProject(t, srv, r.by, "report-elsewhere")
	for _, op := range []struct {
		method string
		body   any
	}{{"GET", nil}, {"PATCH", map[string]any{"enabled": false}}, {"DELETE", nil}} {
		srv.Do(t, op.method, reportSchedulesPath(elsewhere)+"/"+s.ID, r.by.AccessToken, op.body).WantError(t, 404, "NOT_FOUND")
		if op.method != "GET" {
			srv.Do(t, op.method, path+"/"+s.ID, viewer.AccessToken, op.body).WantError(t, 403, "AUTH_FORBIDDEN")
		}
	}
	srv.Do(t, "POST", path, viewer.AccessToken, r.input(nil)).WantError(t, 403, "AUTH_FORBIDDEN")

	srv.Do(t, "DELETE", path+"/"+s.ID, r.by.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", path+"/"+s.ID, r.by.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}

func TestDueReportSchedulePreparesOneDraft(t *testing.T) {
	t.Parallel()
	r := newReporting(t, support.NewStack(t, nil), "report-due")
	s := r.create(r.by, nil)

	due := dueNow()
	got := r.fire(s.ID, due)
	if got.LastDue.Outcome != "prepared" || got.LastDue.Code != "" || got.LatestReportID == "" || got.NextRunAt == nil || time.Until(*got.NextRunAt) <= 0 {
		t.Fatalf("schedule = %+v %+v", got, got.LastDue)
	}
	first := r.draft(got.LatestReportID)
	if first.Type != "progress" || first.Template != "executive_summary" || first.ScheduleID != s.ID || first.ScheduledFor == nil ||
		!first.ScheduledFor.Equal(due) || first.CreatedBy.ID != r.by.ID || first.PreviousReportID != "" || first.Content.Changes != nil {
		t.Errorf("first draft = %+v %+v", first, first.Content)
	}

	// The same occurrence comes again.
	if got := r.fire(s.ID, due); got.LastDue.Outcome != "prepared" || got.LatestReportID != first.ID {
		t.Errorf("repeated trigger = %+v %+v", got, got.LastDue)
	}
	if n := len(r.drafts()); n != 1 {
		t.Fatalf("%d drafts after a repeated trigger, want 1", n)
	}

	r.deliver(0, 2)
	r.confirmAll(0, 1, "met")
	r.confirmAll(1, 2, "failed")
	got = r.fire(s.ID, dueNow())
	second := r.draft(got.LatestReportID)
	if second.PreviousReportID != first.ID || second.Content.Changes == nil ||
		len(second.Content.Changes.Movement.NewFailures) != 1 || len(second.Content.Readiness.Reasons) == 0 {
		t.Errorf("second draft = %+v %+v", second, second.Content)
	}

	// The draft is resumed like any other.
	r.srv.Do(t, "PATCH", reportPath(r.p, second.ID), r.by.AccessToken,
		map[string]any{"version": second.Version, "commentary": map[string]string{"summary": "On track."}}).Want(t, 200, nil)

	// The drafts outlive their schedule.
	r.srv.Do(t, "DELETE", reportSchedulesPath(r.p)+"/"+s.ID, r.by.AccessToken, nil).Want(t, 204, nil)
	if n := len(r.drafts()); n != 2 {
		t.Errorf("%d drafts after deleting the schedule, want 2", n)
	}
}

func TestReportScheduleNeedsCurrentAccess(t *testing.T) {
	t.Parallel()
	r := newReporting(t, support.NewStack(t, nil), "report-access")
	srv := r.srv
	admin, qa := srv.SignIn(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Share(t, r.p.ID, qa)
	s := r.create(qa, nil)

	expect := func(code string) {
		t.Helper()
		got := r.fire(s.ID, dueNow())
		if got.LastDue.Outcome != "failed" || got.LastDue.Code != code || got.LastDue.Message == "" || !got.Enabled {
			t.Errorf("due time = %+v %+v, want %s", got, got.LastDue, code)
		}
	}
	srv.Do(t, "POST", "/api/v1/users/"+qa.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)
	expect("OWNER_DEACTIVATED")
	srv.Do(t, "POST", "/api/v1/users/"+qa.ID+"/reactivate", admin.AccessToken, nil).Want(t, 200, nil)
	if _, err := r.db.ExecContext(t.Context(), "UPDATE user_roles SET role_id = (SELECT id FROM roles WHERE name = 'viewer') WHERE user_id = $1", qa.ID); err != nil {
		t.Fatal(err)
	}
	expect("OWNER_NOT_PERMITTED")

	// Losing the Project suspends the schedule, and coming back does not end that.
	srv.Do(t, "DELETE", membersPath(r.p.ID)+"/"+qa.ID, r.by.AccessToken, nil).Want(t, 204, nil)
	srv.Share(t, r.p.ID, qa)
	if got := r.schedule(s.ID); got.Enabled || got.NextRunAt != nil || got.Suspension == nil || got.Suspension.Code != "OWNER_REMOVED" {
		t.Errorf("schedule of a removed member = %+v", got)
	}
	if n := len(r.drafts()); n != 0 {
		t.Errorf("%d drafts without access, want none", n)
	}

	// Enabling it takes it over.
	var changed reportSchedule
	srv.Do(t, "PATCH", reportSchedulesPath(r.p)+"/"+s.ID, r.by.AccessToken, map[string]any{"enabled": true}).Want(t, 200, &changed)
	if !changed.Enabled || changed.Suspension != nil || changed.Owner == nil || changed.Owner.ID != r.by.ID {
		t.Errorf("enabled schedule = %+v", changed)
	}
}
