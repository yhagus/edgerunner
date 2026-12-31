package platform_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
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
	saved := make(chan struct{})
	stack.State.During(t, func() {
		defer close(saved)
		theirs.srv.Do(t, "PATCH", schedulesPath(dev.project)+"/"+s.ID, theirs.account.AccessToken, map[string]any{"enabled": true})
	}, "DELETE FROM project_members WHERE project_id = $1 AND user_id = $2", dev.project.ID, theirs.account.ID)
	<-saved
	if s = dev.scheduled(t, s.ID); s.Enabled || s.Suspension == nil {
		t.Errorf("schedule = %+v, want it suspended", s)
	}
}

// cancelledRun waits until the run has ended, which must be by a cancellation
// for this reason.
func (e environment) cancelledRun(t *testing.T, id, code string) testRun {
	t.Helper()
	run := e.awaitRun(t, id, finished)
	if run.Status != "cancelled" || run.failureCode() != code || run.Failure.Message == "" {
		t.Errorf("run = %+v with %+v, want it cancelled with %s", run, run.Failure, code)
	}
	return run
}

// hangingRun is a script of a Test Run that ends when it is cancelled.
func hangingRun(match string) fake.Script {
	return fake.Script{Match: match, Playwright: []fake.Step{reported(protocol.Progress{Kind: "begin", Total: 1}), {Hang: fake.HangUntilCancelled}}}
}

func begun(r testRun) bool { return r.Counts.Total == 1 }

func TestRevocationEndsAConversation(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "4"})
	stack.Start(t, "worker")
	c := newChatStage(t, stack, stack.Start(t, "api"))
	stack.ScriptRunner(t, hangingRun(""))
	stack.ScriptRunner(t, fake.Script{Match: "Test it", Turn: []fake.Step{platformTool("run_playwright_api", map[string]any{})}})
	stack.ScriptRunner(t, fake.Script{Match: "Carry on", Turn: []fake.Step{{WaitFor: "revoked"}, {Text: "Done"}}})
	owner := c.account
	theirs := c
	theirs.account = c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	thread := theirs.thread(t)
	turn := theirs.send(t, thread.ID, theirs.account, "Test it")
	run := theirs.awaitRunOf(t, thread.ID)
	ownThread := c.thread(t)
	ownTurn := c.send(t, ownThread.ID, owner, "Carry on")
	stream := theirs.watch(t, thread.ID, theirs.account, "")
	stream.take(t, 1)
	time.Sleep(time.Second) // It checks access once when it begins.

	revoked := time.Now()
	revoke(t, c.srv, owner, c.project.ID, theirs.account)
	awaitStreamEnd(t, stream)
	// Without a signal it would last until the next check, 5 seconds after the first.
	if took := time.Since(revoked); took > 3*time.Second {
		t.Errorf("the stream ended after %v, want it to end at once", took)
	}
	c.target().cancelledRun(t, run.ID, "CANCELLED")
	theirs.wantHidden(t, "a removed member", theirs.account, thread.ID, turn.ID, everything)
	stack.SignalRunner(t, "revoked")
	if ownTurn = c.await(t, ownTurn, chatTurn.ended); ownTurn.Status != "completed" {
		t.Errorf("turn of the owner = %+v, want it untouched", ownTurn)
	}

	invite(t, c.srv, owner, c.project.ID, theirs.account.ID).Want(t, 201, nil)
	if turn = theirs.await(t, turn, chatTurn.ended); turn.Status != "cancelled" {
		t.Errorf("turn of the removed member = %+v, want it cancelled", turn)
	}
	if again := theirs.ask(t, thread.ID, theirs.account, "Back again"); again.Status != "completed" || again.Number != 2 {
		t.Errorf("turn after coming back = %+v, want the conversation to go on", again)
	}
}

func TestRevocationStopsTestRuns(t *testing.T) {
	t.Parallel()
	for role, closed := range map[string]struct {
		code   int
		reason string
	}{
		biz.RoleQAEngineer: {websocket.ClosePolicyViolation, "access_lost"},
		biz.RoleAdmin:      {websocket.CloseNormalClosure, "ended"}, // They may go on watching until the end.
	} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			p := newTakeoverStage(t)
			p.stack.ScriptRunner(t, hangingRun("@elsewhere"))
			p.stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{paint("#ff0000"), {Hang: fake.HangUntilCancelled}}})
			owner, project := p.account, p.environment
			member := p.member(t, p.api.NewAccount(t, role))
			elsewhere := tracker{srv: p.api, account: owner, project: createProject(t, p.api, owner, "elsewhere")}.environment(t, "dev")
			elsewhere.member(t, member)
			untouched := elsewhere.as(member).launch(t, map[string]any{"tags": []string{"@elsewhere"}})
			elsewhere.awaitRun(t, untouched.ID, begun)

			p.environment = p.as(member)
			run := p.launchLive(t)
			events := project.watchRun(t, p.stack, owner, run.ID)
			tab := p.api.OpenPreview(t, p.path(run), member)
			screen := support.WatchScreen(t, tab)
			held := p.claim(t, run, member, tab.ViewerID)
			awaitTakeover(t, events, "pausing", "")
			p.awaitControl(t, screen)

			revoke(t, p.api, owner, p.project.ID, member)
			_ = screen.Send(keyEvent('z', true)) // The preview may be closed already.
			p.api.Do(t, "PUT", p.path(run)+"/takeover", member.AccessToken, map[string]string{"takeoverId": held.TakeoverID}).
				WantError(t, map[string]int{biz.RoleAdmin: 403, biz.RoleQAEngineer: 404}[role], map[string]string{biz.RoleAdmin: "AUTH_FORBIDDEN", biz.RoleQAEngineer: "NOT_FOUND"}[role])
			support.WantClosed(t, screen.AwaitEnd(t), closed.code, closed.reason)
			project.cancelledRun(t, run.ID, "CANCELLED")
			if ended := p.takeover(t, run, owner); ended.Holder != nil || ended.reason() != "access_lost" {
				t.Errorf("control ended as %+v, want access_lost", ended)
			}
			if slices.ContainsFunc(p.input(t), func(i fake.Input) bool { return i.Key == 'z' && i.Down }) {
				t.Error("the browser got input after the revocation")
			}
			if got := elsewhere.run(t, untouched.ID); got.Status != "running" {
				t.Errorf("run in another Project = %+v, want it to go on", got)
			}
			if role == biz.RoleAdmin {
				project.wantReadable(t, run.ID, member)
				project.wantNoControl(t, run.ID, member, held.TakeoverID, 403, "AUTH_FORBIDDEN")
			}
		})
	}
}

// removalDuringCommit removes a member as RemoveProjectMember does, which holds
// the Project until the transaction ends.
const removalDuringCommit = `DELETE FROM project_members USING (SELECT id FROM projects WHERE id = $1 FOR SHARE) held
	WHERE project_id = held.id AND user_id = $2`

// What a turn wrote stays out of the shared QA Assets when its user was removed
// before it was committed, whatever ended the turn.
func TestTurnOfARemovedMemberCommitsNothing(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		remove func(t *testing.T, c chatStage, worker *support.Server, owner support.Account)
		status string
	}{
		"while it runs": {status: "cancelled", remove: func(t *testing.T, c chatStage, _ *support.Server, owner support.Account) {
			revoke(t, c.srv, owner, c.project.ID, c.account)
		}},
		"while it is about to commit": {status: "completed", remove: func(t *testing.T, c chatStage, _ *support.Server, _ support.Account) {
			c.stack.State.During(t, func() {
				c.stack.SignalRunner(t, "removing")
				<-t.Context().Done() // Only the wait for the Project ends the removal.
			}, removalDuringCommit, c.project.ID, c.account.ID)
		}},
		"after its worker died": {status: "failed", remove: func(t *testing.T, c chatStage, worker *support.Server, owner support.Account) {
			worker.Kill(t)
			revoke(t, c.srv, owner, c.project.ID, c.account)
			c.stack.Start(t, "worker")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stack := support.NewStack(t, nil)
			c := newChatStage(t, stack, stack.Start(t, "api"))
			worker, owner := stack.Start(t, "worker"), c.account
			c.account = c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
			stack.ScriptRunner(t, fake.Script{Match: "Write it", Turn: []fake.Step{
				{Write: &fake.File{Path: "tests/api/theirs.spec.ts", Content: "// theirs\n"}}, {WaitFor: "removing"}}})
			repository := filepath.Join(stack.Env["QA_ASSET_ROOT"], c.project.ID)
			before := support.Git(t, repository, "rev-parse", "main")
			turn := c.send(t, c.thread(t).ID, c.account, "Write it")
			c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) == 1 && turn.Items[0].Tool.Status == "succeeded" })

			test.remove(t, c, worker, owner)
			if name == "after its worker died" {
				ageInterruptedTurn(t, stack, turn.ID)
			}
			stack.State.SetChatThreadCreator(t, turn.ThreadID, owner.ID) // To read it.
			c.account = owner
			turn = c.await(t, turn, chatTurn.ended)
			if after := support.Git(t, repository, "rev-parse", "main"); after != before {
				t.Errorf("the turn committed %s", support.Git(t, repository, "show", "--stat", after))
			}
			if turn.Status != test.status || turn.Assets.Status != "failed" || turn.Assets.CommitSha != "" || turn.Assets.WorkspaceID == "" {
				t.Errorf("turn = %+v, want it %s with its files left in the Workspace", turn, test.status)
			}
		})
	}
}

// What waits when the revocation lands starts nothing, neither then nor after
// the user came back.
func TestRevocationLaunchesNothingThatWaits(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	c := newChatStage(t, stack, stack.Start(t, "api")) // Without a worker.
	dev, owner := c.target(), c.account
	member := c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	theirs, preset := dev.as(member), dev.preset(t, "API", nil)
	turnThread := chatStage{tracker: theirs.tracker, stack: stack, environment: c.environment, profile: c.profile, token: c.token}
	thread := turnThread.thread(t)
	turn := turnThread.send(t, thread.ID, member, "Hello")
	manual := theirs.launch(t, nil)
	now := time.Now().UTC()
	uc, store := newDispatcher(t, stack, noQueue{}, func() time.Time { return now })
	dispatched, taken := theirs.schedule(t, preset, "Dispatched", nil), theirs.schedule(t, preset, "Taken", nil)
	makeDue(t, db, dispatched.ID, now.Add(-time.Second))
	if err := uc.Dispatch(t.Context()); err != nil {
		t.Fatal(err)
	}
	scheduled := dev.scheduled(t, dispatched.ID).LastRun
	stored, err := store.ScheduledRuns(t.Context(), dev.project.ID, taken.ID)
	if err != nil {
		t.Fatal(err)
	}
	pending := biz.PendingRun{RunID: "01930000-0000-7000-8000-000000000028", DueAt: now, Since: now}
	if ok, err := store.TakeDueTime(t.Context(), stored[0], pending, now.Add(time.Hour)); err != nil || !ok {
		t.Fatalf("TakeDueTime = %t, %v", ok, err)
	}

	revoke(t, c.srv, owner, c.project.ID, member)
	for _, id := range []string{manual.ID, scheduled.ID} {
		if run := dev.run(t, id); run.Status != "cancelled" || run.failureCode() != "LAUNCHER_NOT_PERMITTED" || run.StartedAt != nil {
			t.Errorf("queued run = %+v with %+v, want it cancelled", run, run.Failure)
		}
	}
	invite(t, c.srv, owner, c.project.ID, member.ID).Want(t, 201, nil)
	if err := uc.Dispatch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if turn = turnThread.turn(t, thread.ID, turn.ID); turn.Status != "cancelled" {
		t.Errorf("queued turn = %+v, want it cancelled", turn)
	}
	stack.Start(t, "worker")
	if next := dev.awaitRun(t, dev.launch(t, nil).ID, finished); next.Status != "passed" {
		t.Errorf("later run = %+v", next)
	}
	if s := dev.scheduled(t, taken.ID); s.LastRun != nil || s.Enabled {
		t.Errorf("schedule = %+v, want no run", s)
	}
	if requests := stack.RunnerRequests(t); len(requests) != 1 {
		t.Errorf("%d runners started, want only the one of the later run", len(requests))
	}
}

// The user may lose what queued work needs while nothing stops that work: the
// process of the revocation died, or an administrator changed the account.
func TestQueuedWorkChecksItsUserBeforeItStarts(t *testing.T) {
	t.Parallel()
	for name, lose := range map[string]func(t *testing.T, srv *support.Server, db *sql.DB, projectID string, account support.Account){
		"membership": func(t *testing.T, srv *support.Server, _ *sql.DB, projectID string, account support.Account) {
			srv.Unshare(t, projectID, account)
		},
		"permission": func(t *testing.T, _ *support.Server, db *sql.DB, _ string, account support.Account) {
			if _, err := db.ExecContext(t.Context(), "DELETE FROM user_roles WHERE user_id = $1", account.ID); err != nil {
				t.Fatal(err)
			}
		},
		"account": func(t *testing.T, srv *support.Server, _ *sql.DB, _ string, account support.Account) {
			srv.Do(t, "POST", "/api/v1/users/"+account.ID+"/deactivate", srv.SignIn(t, biz.RoleAdmin).AccessToken, nil).Want(t, 200, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stack := support.NewStack(t, nil)
			c := newChatStage(t, stack, stack.Start(t, "api"))
			dev, owner := c.target(), c.account
			c.account = c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
			run := dev.as(c.account).launch(t, nil)
			turn := c.send(t, c.thread(t).ID, c.account, "Hello")
			lose(t, c.srv, stack.OpenDB(t), c.project.ID, c.account)
			stack.Start(t, "worker")
			if run = dev.cancelledRun(t, run.ID, "LAUNCHER_NOT_PERMITTED"); run.StartedAt != nil {
				t.Errorf("run = %+v, want that it never started", run)
			}
			stack.State.SetChatThreadCreator(t, turn.ThreadID, owner.ID) // To read it.
			c.account = owner
			if turn = c.await(t, turn, chatTurn.ended); turn.Status != "failed" && turn.Status != "cancelled" {
				t.Errorf("turn = %+v, want it refused", turn)
			}
			if requests := stack.RunnerRequests(t); len(requests) != 0 {
				t.Errorf("%d runners started, want none", len(requests))
			}
		})
	}
}

// The process that revoked died before it stopped anything. A worker finds what
// still runs.
func TestLostWorkIsStoppedLater(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, map[string]string{"RUNNER_MAX_CONCURRENT": "4"})
	c := newChatStage(t, stack, stack.Start(t))
	stack.ScriptRunner(t, hangingRun(""))
	stack.ScriptRunner(t, fake.Script{Match: "Wait", Turn: []fake.Step{{Text: "Waiting"}, {Hang: fake.HangUntilCancelled}}})
	dev, own := c.target(), c.target().launch(t, nil)
	c.account = c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))
	run := dev.as(c.account).launch(t, nil)
	turn := c.send(t, c.thread(t).ID, c.account, "Wait")
	c.await(t, turn, func(turn chatTurn) bool { return len(turn.Items) == 1 })
	dev.awaitRun(t, run.ID, begun)
	dev.awaitRun(t, own.ID, begun)

	c.srv.Unshare(t, c.project.ID, c.account)
	dev.cancelledRun(t, run.ID, "CANCELLED")
	c.srv.Share(t, c.project.ID, c.account)
	if turn = c.await(t, turn, chatTurn.ended); turn.Status != "cancelled" {
		t.Errorf("turn = %+v, want it cancelled", turn)
	}
	if got := dev.run(t, own.ID); got.Status != "running" {
		t.Errorf("run of the owner = %+v, want it to go on", got)
	}
}
