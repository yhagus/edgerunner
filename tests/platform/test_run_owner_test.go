package platform_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

// as returns the environment as account uses it.
func (e environment) as(account support.Account) environment {
	e.account = account
	return e
}

// wantNoControl tries everything that controls the run as account, with the ID
// of a takeover, and wants each refused like this.
func (e environment) wantNoControl(t *testing.T, runID string, account support.Account, takeoverID string, status int, code string) {
	t.Helper()
	path := testRunsPath(e.project) + "/" + runID
	for _, request := range []struct {
		method, suffix string
		body           any
	}{
		{"POST", "/cancel", nil},
		{"POST", "/takeover", nil},
		{"PUT", "/takeover", map[string]string{"takeoverId": takeoverID}},
		{"POST", "/takeover/release", map[string]string{"takeoverId": takeoverID}},
		{"POST", "/auth-states", map[string]string{"label": "theirs"}},
		{"POST", "/auth-states", map[string]string{"label": "theirs", "takeoverId": takeoverID}},
	} {
		if got := e.srv.Do(t, request.method, path+request.suffix, account.AccessToken, request.body); got.Status != status || !strings.Contains(string(got.Body), code) {
			t.Errorf("%s %s = %d %s, want %d %s", request.method, request.suffix, got.Status, got.Body, status, code)
		}
	}
}

// wantReadable reads everything about the run as account.
func (e environment) wantReadable(t *testing.T, runID string, account support.Account) {
	t.Helper()
	path := testRunsPath(e.project) + "/" + runID
	for suffix, method := range map[string]string{"": "GET", "/results": "GET", "/artifacts": "GET", "/takeover": "GET", "/event-links": "POST", "/preview-links": "POST"} {
		if got := e.srv.Do(t, method, path+suffix, account.AccessToken, nil); got.Status >= 300 {
			t.Errorf("%s %s = %d %s, want it to be readable", method, suffix, got.Status, got.Body)
		}
	}
	for _, artifact := range e.as(account).artifacts(t, runID) {
		e.srv.Do(t, "GET", "/api/v1/artifacts/"+artifact.ID+"/files/"+artifact.Name, account.AccessToken, nil).Want(t, http.StatusOK, nil)
	}
}

// wantCanControl compares what the run and the list of runs tell account.
func (e environment) wantCanControl(t *testing.T, runID string, account support.Account, want bool) {
	t.Helper()
	var page struct{ Items []testRun }
	e.srv.Do(t, "GET", testRunsPath(e.project), account.AccessToken, nil).Want(t, http.StatusOK, &page)
	i := slices.IndexFunc(page.Items, func(r testRun) bool { return r.ID == runID })
	if i < 0 {
		t.Fatalf("run %s is not listed", runID)
	}
	if one := e.as(account).run(t, runID); one.CanControl != want || page.Items[i].CanControl != want {
		t.Errorf("canControl = %t, in the list %t, want %t", one.CanControl, page.Items[i].CanControl, want)
	}
}

func TestOnlyItsOwnerControlsATestRun(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	p.stack.ScriptRunner(t, fake.Script{AuthState: json.RawMessage(signedInState), Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	projectOwner, outsider := p.account, p.api.NewAccount(t, biz.RoleQAEngineer)
	owner := p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer))
	observers := map[string]support.Account{
		"the Project Owner":               projectOwner,
		"another engineer":                p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer)),
		"an administrator":                p.member(t, p.api.NewAccount(t, biz.RoleAdmin)),
		"an administrator on the outside": p.api.SignIn(t, biz.RoleAdmin),
		"a viewer":                        p.member(t, p.api.SignIn(t, biz.RoleViewer)),
	}
	p.environment = p.as(owner)
	run := p.launchLive(t)
	if run.LaunchedBy == nil || run.LaunchedBy.ID != owner.ID {
		t.Fatalf("launched by %+v, want the requester", run.LaunchedBy)
	}

	// Report preview needs membership even where administrative oversight can read the run.
	previewPath := p.path(run) + "/report-preview"
	for name, observer := range observers {
		want := http.StatusOK
		if name == "an administrator on the outside" {
			want = http.StatusForbidden
		}
		p.api.Do(t, "GET", previewPath, observer.AccessToken, nil).Want(t, want, nil)
	}
	p.api.Do(t, "GET", previewPath, outsider.AccessToken, nil).Want(t, http.StatusNotFound, nil)
	p.api.Do(t, "GET", previewPath, "", nil).Want(t, http.StatusUnauthorized, nil)

	p.wantCanControl(t, run.ID, owner, true)
	tab := p.api.OpenPreview(t, p.path(run), owner)
	screen := support.WatchScreen(t, tab)
	var watching []*support.Screen
	for name, observer := range observers {
		t.Logf("%s (%s)", name, observer.ID)
		p.wantReadable(t, run.ID, observer)
		p.wantCanControl(t, run.ID, observer, false)
		p.wantNoControl(t, run.ID, observer, uuid.NewString(), http.StatusForbidden, "AUTH_FORBIDDEN")
		watched := support.WatchScreen(t, p.api.OpenPreview(t, p.path(run), observer))
		watched.Await(t, "red", support.Shows(1, 1, red))
		watching = append(watching, watched)
	}
	p.wantNoControl(t, run.ID, outsider, uuid.NewString(), http.StatusNotFound, "NOT_FOUND")

	// Nor do they during a takeover, even with its ID.
	held := p.claim(t, run, owner, tab.ViewerID)
	p.awaitControl(t, screen)
	for _, observer := range observers {
		p.wantNoControl(t, run.ID, observer, held.TakeoverID, http.StatusForbidden, "AUTH_FORBIDDEN")
	}
	p.wantNoControl(t, run.ID, outsider, held.TakeoverID, http.StatusNotFound, "NOT_FOUND")
	for _, watched := range watching {
		send(t, watched, keyEvent('w', true), pointerEvent(1, 100, 100))
	}
	send(t, screen, keyEvent('o', true))
	p.awaitInput(t, "the key of the holder", contains(fake.Input{Key: 'o', Down: true}))
	if got := p.takeover(t, run, projectOwner); got.Holder == nil || got.Holder.User.ID != owner.ID {
		t.Errorf("after the attempts = %+v, want the owner to have control", got)
	}
	p.save(t, run, owner, map[string]any{"label": "mine", "takeoverId": held.TakeoverID}).Want(t, http.StatusCreated, nil)
	p.release(t, run, owner, held.TakeoverID)

	p.api.Do(t, "POST", p.path(run)+"/cancel", owner.AccessToken, nil).Want(t, http.StatusOK, nil)
	if run = p.awaitRun(t, run.ID, finished); run.Status != "cancelled" {
		t.Errorf("run = %+v", run)
	}
	for _, input := range p.input(t) {
		if input.Key == 'w' || input.X == 100 {
			t.Errorf("the browser got %+v from an observer", input)
		}
	}
	for _, watched := range watching {
		support.WantClosed(t, watched.AwaitEnd(t), websocket.CloseNormalClosure, "ended")
	}
	var summary struct {
		Status, FailureCode string
		Counts              testCounts
	}
	p.api.Do(t, "GET", previewPath, owner.AccessToken, nil).Want(t, http.StatusOK, &summary)
	if summary.Status != "cancelled" || summary.FailureCode != "CANCELLED" {
		t.Errorf("cancelled preview = %+v", summary)
	}
	for _, observer := range observers {
		p.wantReadable(t, run.ID, observer)
		p.wantNoControl(t, run.ID, observer, held.TakeoverID, http.StatusForbidden, "AUTH_FORBIDDEN")
	}
}

// Previews and the worker decide by the same rule who has control, for a
// takeover that no claim refused, such as one from before an upgrade.
func TestTakeoverOfSomebodyElseHasNoEffect(t *testing.T) {
	t.Parallel()
	p := newPreviewStage(t)
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
	run := p.awaitPreview(t, p.launch(t, map[string]any{"mode": "ui_live"}), "live")
	other := p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer))
	tab := p.api.OpenPreview(t, p.path(run), other)
	screen := support.WatchScreen(t, tab)
	screen.Await(t, "red", support.Shows(1, 1, red))
	by := holder("Somebody else")
	by.User.ID, by.ViewerID = other.ID, tab.ViewerID
	if err := p.stack.OpenDB(t).QueryRowContext(t.Context(), "SELECT id FROM sessions WHERE user_id = $1", other.ID).Scan(&by.SessionID); err != nil {
		t.Fatal(err)
	}
	// It would last much longer than the worker takes to look.
	takeovers := &data.Takeovers{Redis: openRedis(t, p.stack, p.stack.Env["REDIS_ADDR"]), TTL: time.Minute}
	claim(t, takeovers, run.ID, by)
	support.Eventually(t, "the takeover ends", func() bool {
		send(t, screen, keyEvent('s', true))
		takeover, err := takeovers.Current(t.Context(), run.ID)
		return err == nil && takeover.Holder == nil && takeover.Ended != nil && takeover.Ended.Reason == biz.TakeoverAccessLost
	})
	if input := p.input(t); len(input) > 0 {
		t.Errorf("the browser got %+v", input)
	}
}

func TestTestRunWithoutItsOwnerIsReadOnly(t *testing.T) {
	t.Parallel()
	p := newTakeoverStage(t)
	p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), {WaitFor: "over"}}})
	projectOwner, admin := p.account, p.member(t, p.api.SignIn(t, biz.RoleAdmin))
	run := previewStage{environment: p.as(p.member(t, p.api.NewAccount(t, biz.RoleQAEngineer))), stack: p.stack, api: p.api}.launchLive(t)
	p.api.Do(t, "DELETE", "/api/v1/users/"+run.LaunchedBy.ID, admin.AccessToken, nil).Want(t, http.StatusNoContent, nil)

	if got := p.run(t, run.ID); got.LaunchedBy != nil || got.Status != "running" {
		t.Errorf("run after its owner was deleted = %+v, want it to go on without one", got)
	}
	for _, observer := range []support.Account{projectOwner, admin} {
		p.wantCanControl(t, run.ID, observer, false)
		p.wantNoControl(t, run.ID, observer, uuid.NewString(), http.StatusForbidden, "AUTH_FORBIDDEN")
		p.wantReadable(t, run.ID, observer)
	}
	p.stack.SignalRunner(t, "over")
	p.awaitRun(t, run.ID, finished)
	p.wantReadable(t, run.ID, projectOwner)
}

// Everybody controls what they launch from a preset that somebody else made.
func TestPresetRunBelongsToItsRequester(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{{Hang: fake.HangUntilCancelled}}})
	preset := dev.preset(t, "Smoke", nil)
	requester := dev.member(t, dev.srv.NewAccount(t, biz.RoleQAEngineer))
	var run testRun
	dev.srv.Do(t, "POST", presetsPath(dev.project)+"/"+preset.ID+"/launch", requester.AccessToken, nil).Want(t, http.StatusCreated, &run)
	if run.LaunchedBy == nil || run.LaunchedBy.ID != requester.ID || !run.CanControl {
		t.Errorf("launched run = %+v, want it to be the requester's", run)
	}
	cancel := testRunsPath(dev.project) + "/" + run.ID + "/cancel"
	dev.srv.Do(t, "POST", cancel, dev.account.AccessToken, nil).WantError(t, http.StatusForbidden, "AUTH_FORBIDDEN")
	dev.srv.Do(t, "POST", cancel, requester.AccessToken, nil).Want(t, http.StatusOK, nil)
	dev.awaitRun(t, run.ID, finished)
}

// Who last saved a schedule owns the runs that it launches from then on, and
// none that it launched before.
func TestScheduledRunBelongsToTheLastSaver(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{{Hang: fake.HangUntilCancelled}}})
	creator, editor := dev.account, dev.member(t, dev.srv.NewAccount(t, biz.RoleQAEngineer))
	s := dev.schedule(t, dev.preset(t, "API", nil), "Hourly", map[string]any{"cron": "0 * * * *"})
	launched := func() testRun {
		t.Helper()
		due := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
		makeDue(t, db, s.ID, due)
		got := dev.awaitSchedule(t, s.ID, func(s scheduledRun) bool { return s.LastDue != nil && s.LastDue.DueAt.Equal(due) })
		if got.LastDue.Outcome != "launched" {
			t.Fatalf("due time = %+v, want a run", got.LastDue)
		}
		return dev.run(t, got.LastRun.ID)
	}
	change := func(by support.Account, body map[string]any) scheduledRun {
		t.Helper()
		var changed scheduledRun
		dev.srv.Do(t, "PATCH", schedulesPath(dev.project)+"/"+s.ID, by.AccessToken, body).Want(t, http.StatusOK, &changed)
		return changed
	}
	// wantOwner also ends the run, so that the schedule can launch another one.
	wantOwner := func(run testRun, owner, other support.Account) {
		t.Helper()
		if got := dev.run(t, run.ID); got.LaunchedBy == nil || got.LaunchedBy.ID != owner.ID {
			t.Errorf("launched by %+v, want %s", got.LaunchedBy, owner.ID)
		}
		dev.wantCanControl(t, run.ID, owner, true)
		dev.wantCanControl(t, run.ID, other, false)
		cancel := testRunsPath(dev.project) + "/" + run.ID + "/cancel"
		dev.srv.Do(t, "POST", cancel, other.AccessToken, nil).WantError(t, http.StatusForbidden, "AUTH_FORBIDDEN")
		dev.srv.Do(t, "POST", cancel, owner.AccessToken, nil).Want(t, http.StatusOK, nil)
		dev.awaitRun(t, run.ID, finished)
	}

	first := launched()
	// Only stopping a schedule is no save: nothing runs until somebody starts it
	// again, whose runs they are from then on.
	if stopped := change(editor, map[string]any{"enabled": false}); stopped.Owner == nil || stopped.Owner.ID != creator.ID {
		t.Errorf("owner after disabling = %+v, want the creator", stopped.Owner)
	}
	if started := change(editor, map[string]any{"enabled": true}); started.Owner == nil || started.Owner.ID != editor.ID {
		t.Errorf("owner after enabling = %+v, want the editor", started.Owner)
	}
	wantOwner(first, creator, editor)

	second := launched()
	change(creator, map[string]any{"name": "Every hour"})
	wantOwner(second, editor, creator)
	wantOwner(launched(), creator, editor)
}
