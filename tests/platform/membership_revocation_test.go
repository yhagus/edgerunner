package platform_test

import (
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// revoke ends the membership of account as the owner of the Project does.
func revoke(t *testing.T, srv *support.Server, owner support.Account, projectID string, account support.Account) {
	t.Helper()
	srv.Do(t, "DELETE", membersPath(projectID)+"/"+account.ID, owner.AccessToken, nil).Want(t, 204, nil)
}

func TestRevocationSuspendsSchedules(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	owner := dev.account
	theirs := dev.as(dev.member(t, dev.srv.NewAccount(t, biz.RoleQAEngineer)))
	preset := dev.preset(t, "API", nil)
	hourly := map[string]any{"cron": "0 * * * *"}
	kept := dev.schedule(t, preset, "Of the owner", hourly)
	active := theirs.schedule(t, preset, "Active", hourly)
	paused := theirs.schedule(t, preset, "Paused", map[string]any{"enabled": false})
	elsewhere := tracker{srv: dev.srv, account: owner, project: createProject(t, dev.srv, owner, "elsewhere")}.environment(t, "dev")
	elsewhere.member(t, theirs.account)
	other := elsewhere.as(theirs.account).schedule(t, elsewhere.preset(t, "API", nil), "Elsewhere", hourly)

	revoke(t, dev.srv, owner, dev.project.ID, theirs.account)
	suspended := dev.scheduled(t, active.ID)
	if s := suspended; s.Enabled || s.NextRunAt != nil || s.Suspension == nil || s.Suspension.Code != "OWNER_REMOVED" || s.Suspension.Message == "" ||
		s.Owner == nil || s.Owner.ID != theirs.account.ID {
		t.Errorf("schedule of the removed member = %+v %+v, want it suspended", s, s.Suspension)
	}
	if s := dev.scheduled(t, paused.ID); s.Enabled || s.Suspension != nil {
		t.Errorf("schedule that was paused before = %+v, want no suspension", s)
	}
	if s := dev.scheduled(t, kept.ID); !s.Enabled || s.Suspension != nil {
		t.Errorf("schedule of the owner = %+v, want it untouched", s)
	}
	if s := elsewhere.scheduled(t, other.ID); !s.Enabled || s.Suspension != nil {
		t.Errorf("schedule in another Project = %+v, want it untouched", s)
	}

	// Coming back starts nothing.
	invite(t, dev.srv, owner, dev.project.ID, theirs.account.ID).Want(t, 201, nil)
	if s := theirs.scheduled(t, active.ID); s.Enabled || s.Suspension == nil {
		t.Errorf("schedule after the user came back = %+v, want it to stay suspended", s)
	}
	path := schedulesPath(dev.project) + "/" + active.ID
	var changed scheduledRun
	dev.srv.Do(t, "PATCH", path, theirs.account.AccessToken, map[string]any{"name": "Renamed"}).Want(t, 200, &changed)
	if changed.Enabled || changed.Suspension == nil {
		t.Errorf("schedule after another change = %+v, want it to stay suspended", changed)
	}
	dev.srv.Do(t, "PATCH", path, theirs.account.AccessToken, map[string]any{"enabled": true}).Want(t, 200, &changed)
	if !changed.Enabled || changed.Suspension != nil || changed.NextRunAt == nil {
		t.Errorf("schedule after it was enabled = %+v, want it to go on", changed)
	}
	due := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	makeDue(t, db, active.ID, due)
	launched := dev.awaitSchedule(t, active.ID, func(s scheduledRun) bool { return s.LastDue != nil && s.LastDue.DueAt.Equal(due) })
	if launched.LastDue.Outcome != "launched" {
		t.Errorf("due time = %+v, want a run", launched.LastDue)
	}
	// Pausing it by hand is no suspension.
	dev.srv.Do(t, "PATCH", path, theirs.account.AccessToken, map[string]any{"enabled": false}).Want(t, 200, &changed)
	if changed.Enabled || changed.Suspension != nil {
		t.Errorf("schedule after a manual pause = %+v", changed)
	}
}

// A change that was admitted before the revocation cannot leave a schedule that
// goes on once the user comes back.
func TestScheduleSavedDuringRevocationIsSuspended(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t, "api")).environment(t, "dev")
	theirs := dev.as(dev.member(t, dev.srv.NewAccount(t, biz.RoleQAEngineer)))
	s := theirs.schedule(t, dev.preset(t, "API", nil), "Nightly", map[string]any{"enabled": false})
	stack.State.RemoveMember(t, dev.project.ID, theirs.account, func() {
		theirs.srv.Do(t, "PATCH", schedulesPath(dev.project)+"/"+s.ID, theirs.account.AccessToken, map[string]any{"enabled": true})
	})
	if s = dev.scheduled(t, s.ID); s.Enabled || s.Suspension == nil {
		t.Errorf("schedule = %+v, want it suspended", s)
	}
}
