package platform_test

import (
	"database/sql"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// lastTwoRoleMigration is the schema of installations seeded with the roles
// user and admin.
const lastTwoRoleMigration = 7

const (
	// lastSharedMigration is the schema of installations in which every user had
	// access to every Project.
	lastSharedMigration = 173
	// lastMigrationBeforeOwners has owners and members, but existing Projects
	// have none yet.
	lastMigrationBeforeOwners = 178
)

func newMigrations(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	migrations, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	return migrations
}

// migrateAgain goes back to the schema version, runs the changes and goes
// forward to the latest one.
func migrateAgain(t *testing.T, db *sql.DB, version int64, changes ...func()) {
	t.Helper()
	migrations := newMigrations(t, db)
	if _, err := migrations.DownTo(t.Context(), version); err != nil {
		t.Fatal(err)
	}
	for _, change := range changes {
		change()
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestUpgradeFromUserRole takes an installation whose accounts hold the
// former user role through the migrations and the seed.
func TestUpgradeFromUserRole(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	migrations := newMigrations(t, stack.OpenDB(t))
	if _, err := migrations.DownTo(t.Context(), lastTwoRoleMigration); err != nil {
		t.Fatal(err)
	}
	before, ok := stack.State.Role(t, "user")
	if !ok || !before.IsSystem || len(before.Permissions) != 0 {
		t.Fatalf("role after downgrade = %+v, want the system role user without grants", before)
	}
	// Administrators could extend the user role and name a role viewer.
	stack.State.ReplaceGrants(t, "user", "users:read")
	stack.State.InsertRole(t, "01930000-0000-7000-8000-000000000003", "viewer")
	stack.State.ReplaceGrants(t, "viewer", "sessions:read")

	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	stack.Seed(t)
	after, _ := stack.State.Role(t, "viewer")
	want := slices.Sorted(slices.Values(append([]string{"users:read"}, viewerGrants...)))
	if after.ID != before.ID || !after.IsSystem || !slices.Equal(after.Permissions, want) {
		t.Errorf("upgraded role = %+v, want system role %s with %q", after, before.ID, want)
	}
	if custom, _ := stack.State.Role(t, "viewer-custom"); custom.ID != "01930000-0000-7000-8000-000000000003" || !slices.Equal(custom.Permissions, []string{"sessions:read"}) {
		t.Errorf("custom role = %+v, want it renamed with its grants", custom)
	}

	// The way back, where an administrator has named a role user meanwhile.
	stack.State.InsertRole(t, "01930000-0000-7000-8000-000000000004", "user")
	stack.State.ReplaceGrants(t, "user", "sessions:read")
	if _, err := migrations.DownTo(t.Context(), lastTwoRoleMigration); err != nil {
		t.Fatal(err)
	}
	if down, _ := stack.State.Role(t, "user"); down.ID != before.ID || !down.IsSystem || !slices.Equal(down.Permissions, []string{"users:read"}) {
		t.Errorf("downgraded role = %+v, want system role %s with its former grants", down, before.ID)
	}
	if custom, _ := stack.State.Role(t, "user-custom"); custom.ID != "01930000-0000-7000-8000-000000000004" || !slices.Equal(custom.Permissions, []string{"sessions:read"}) {
		t.Errorf("custom role = %+v, want it renamed with its grants", custom)
	}
	if former, _ := stack.State.Role(t, "viewer"); former.ID != "01930000-0000-7000-8000-000000000003" {
		t.Errorf("custom role = %+v, want its former name back", former)
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	stack.Seed(t)
	srv := stack.Start(t)
	viewer := srv.SignIn(t, biz.RoleViewer)
	srv.Do(t, "GET", "/api/v1/users", viewer.AccessToken, nil).Want(t, 200, nil)
}

// TestUpgradeAssignsProjectOwners takes Projects from before ownership through
// the migrations. Each has the audit record that the server wrote when creator
// created it, changed to what an installation may have instead.
func TestUpgradeAssignsProjectOwners(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	srv := stack.Start(t, "api")
	admin, creator, other := srv.SignIn(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	deactivated, deleted := srv.NewAccount(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	viewer := srv.SignIn(t, biz.RoleViewer)
	deactivate(t, srv, admin, deactivated)
	srv.Do(t, "DELETE", "/api/v1/users/"+deleted.ID, admin.AccessToken, nil).Want(t, 204, nil)

	const setActor = "UPDATE audit_events SET actor_id = $2 WHERE action = 'project.create' AND target_id = $1"
	const addEvent = `INSERT INTO audit_events (id, occurred_at, action, outcome, actor_id, target_type, target_id)
		VALUES (gen_random_uuid(), now(), 'project.create', $3, $2, 'project', $1)`
	type legacy struct {
		slug   string
		owner  string // Empty when an administrator has to assign one.
		change string // What is different about the evidence, with the Project as $1.
		args   []any
	}
	cases := []legacy{
		{slug: "reliable", owner: creator.ID},
		{slug: "recorded-twice", owner: creator.ID, change: addEvent, args: []any{creator.ID, "success"}},
		{slug: "failed-attempt-of-another", owner: creator.ID, change: addEvent, args: []any{other.ID, "failure"}},
		{slug: "only-a-failure", change: "UPDATE audit_events SET outcome = 'failure' WHERE action = 'project.create' AND target_id = $1"},
		{slug: "missing", change: "DELETE FROM audit_events WHERE target_id = $1"},
		{slug: "conflicting", change: addEvent, args: []any{other.ID, "success"}},
		{slug: "partly-anonymous", change: addEvent, args: []any{nil, "success"}},
		{slug: "anonymous", change: setActor, args: []any{nil}},
		{slug: "malformed-target", change: "UPDATE audit_events SET target_id = 'not a UUID: ' || target_id WHERE target_id = $1"},
		{slug: "empty-target", change: "UPDATE audit_events SET target_id = '' WHERE target_id = $1"},
		{slug: "no-target", change: "UPDATE audit_events SET target_id = NULL WHERE target_id = $1"},
		{slug: "of-deleted", change: setActor, args: []any{deleted.ID}},
		{slug: "of-deactivated", change: setActor, args: []any{deactivated.ID}},
		{slug: "of-viewer", change: setActor, args: []any{viewer.ID}},
	}
	// The migration has to ask for what the platform asks of new owners: no
	// more, as the two roles together show, and no less.
	required := biz.ProjectOwnerRequirements()
	grants := map[string][]string{"exact-first": required[:1], "exact-others": required[1:]}
	for _, permission := range required {
		grants["without-"+strings.ReplaceAll(permission, ":", "-")] = slices.DeleteFunc(biz.Permissions(), func(p string) bool { return p == permission })
	}
	for name, permissions := range grants {
		stack.State.InsertRole(t, uuid.NewString(), name)
		stack.State.ReplaceGrants(t, name, permissions...)
		if strings.HasPrefix(name, "without-") {
			account := accountWith(t, srv, admin, name, name+"@example.test", name)
			cases = append(cases, legacy{slug: name, change: setActor, args: []any{account.ID}})
		}
	}
	exact := accountWith(t, srv, admin, "Exact", "exact@example.test", "exact-first", "exact-others")
	cases = append(cases, legacy{slug: "exact", owner: exact.ID, change: setActor, args: []any{exact.ID}})

	projects := map[string]string{}
	for _, c := range cases {
		projects[c.slug] = createProject(t, srv, creator, c.slug).ID
	}
	srv.Stop(t)
	migrateAgain(t, db, lastSharedMigration, func() {
		for _, c := range cases {
			if c.change == "" {
				continue
			}
			if _, err := db.ExecContext(t.Context(), c.change, append([]any{projects[c.slug]}, c.args...)...); err != nil {
				t.Fatalf("%s: %v", c.slug, err)
			}
		}
	})
	srv = stack.Start(t, "api")

	// wantOwners requires the owner of each Project, none where it is empty, and
	// those members beside them.
	wantOwners := func(owners map[string]string, others map[string][]string) {
		t.Helper()
		page := findProjects(t, srv, admin, "?scope=all&limit=100")
		if page.Total != len(owners) {
			t.Errorf("%d projects, want %d", page.Total, len(owners))
		}
		for _, p := range page.Items {
			got := ""
			if p.Owner != nil {
				got = p.Owner.ID
			}
			if got != owners[p.Slug] || p.OwnershipUnresolved != (got == "") {
				t.Errorf("%s: owner = %q, unresolved = %t, want owner %q", p.Slug, got, p.OwnershipUnresolved, owners[p.Slug])
			}
			var want, members []string
			if got != "" {
				want = append(want, got)
			}
			var listed []projectMember
			srv.Do(t, "GET", membersPath(p.ID), admin.AccessToken, nil).Want(t, 200, &listed)
			for _, m := range listed {
				members = append(members, m.User.ID)
			}
			if want = append(want, others[p.Slug]...); !slices.Equal(members, want) {
				t.Errorf("%s: members = %q, want %q", p.Slug, members, want)
			}
		}
	}
	owners := map[string]string{}
	for _, c := range cases {
		owners[c.slug] = c.owner
	}
	wantOwners(owners, nil)
	if got := findProjects(t, srv, creator, "").slugs(); !slices.Equal(got, []string{"failed-attempt-of-another", "recorded-twice", "reliable"}) {
		t.Errorf("projects of the creator = %q, want only those they own", got)
	}
	if got := findProjects(t, srv, other, ""); got.Total != 0 {
		t.Errorf("projects of a colleague = %q, want none before an invitation", got.slugs())
	}
	srv.Do(t, "GET", "/api/v1/projects/"+projects["reliable"], other.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", "/api/v1/projects/"+projects["missing"], creator.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// An administrator recovers one, and later decisions survive the way back
	// and forth, although the evidence names somebody else.
	recoverProject(t, srv, admin, projects["missing"], creator.ID).Want(t, 204, nil)
	recoverProject(t, srv, admin, projects["of-viewer"], viewer.ID).WantError(t, 409, "PROJECT_RECIPIENT_INELIGIBLE")
	invite(t, srv, creator, projects["reliable"], other.ID).Want(t, 201, nil)
	transfer(t, srv, creator, projects["reliable"], other.ID).Want(t, 204, nil)
	leaving := srv.NewAccount(t, biz.RoleQAEngineer)
	invite(t, srv, creator, projects["recorded-twice"], leaving.ID).Want(t, 201, nil)
	transfer(t, srv, creator, projects["recorded-twice"], leaving.ID).Want(t, 204, nil)
	srv.Do(t, "DELETE", "/api/v1/users/"+leaving.ID, admin.AccessToken, nil).Want(t, 204, nil)
	migrateAgain(t, db, lastMigrationBeforeOwners, func() {
		// The creator stays once in a Project that they are only a member of, if
		// no record tells how they lost it.
		if _, err := db.ExecContext(t.Context(), "UPDATE projects SET owner_id = NULL WHERE id = $1", projects["failed-attempt-of-another"]); err != nil {
			t.Fatal(err)
		}
		srv.Share(t, projects["failed-attempt-of-another"], creator)
	})
	owners["missing"], owners["reliable"], owners["recorded-twice"] = creator.ID, other.ID, ""
	wantOwners(owners, map[string][]string{"reliable": {creator.ID}, "recorded-twice": {creator.ID}})
}

// TestUpgradeKeepsHistoryAndStopsPendingWork takes a Project that several users
// worked in through the migrations. Its creator gets it, and the others keep
// what they made but start nothing more until they are invited.
func TestUpgradeKeepsHistoryAndStopsPendingWork(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	db := stack.OpenDB(t)
	c := newChatStage(t, stack, stack.Start(t))
	admin, owner := c.srv.SignIn(t, biz.RoleAdmin), c.account
	colleague, leaving := c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer)), c.member(t, c.srv.NewAccount(t, biz.RoleQAEngineer))

	// A conversation of the colleague in which the owner took part, and one that
	// loses its creator.
	c.account = colleague
	thread := c.thread(t)
	c.ask(t, thread.ID, colleague, "Remember the number 7")
	c.await(t, c.sendAs(t, thread.ID, owner, "Which number?", nil), chatTurn.ended)
	waiting := c.thread(t)
	c.account = leaving
	orphan := c.thread(t)
	orphanTurn := c.ask(t, orphan.ID, leaving, "Hello")
	c.account = owner
	dev := c.target()
	theirRun, orphanRun := dev.as(colleague).launch(t, nil), dev.as(leaving).launch(t, nil)
	for _, run := range []testRun{theirRun, orphanRun} {
		if run = dev.awaitRun(t, run.ID, finished); run.Status != "passed" {
			t.Fatalf("run = %+v, want it passed", run)
		}
	}
	c.srv.Do(t, "DELETE", "/api/v1/users/"+leaving.ID, admin.AccessToken, nil).Want(t, 204, nil)
	c.srv.Stop(t)

	// use continues with another server of the stack.
	use := func(srv *support.Server) { c.srv, dev.srv = srv, srv }

	// What waits at the cutover.
	use(stack.Start(t, "api"))
	type record struct {
		Run       testRun
		Results   []testResult
		Artifacts []testArtifact
	}
	recorded := func(id string) record {
		t.Helper()
		results, _ := dev.results(t, id, "")
		return record{dev.run(t, id), results, dev.artifacts(t, id)}
	}
	history := map[string]record{theirRun.ID: recorded(theirRun.ID), orphanRun.ID: recorded(orphanRun.ID)}
	preset := dev.preset(t, "API", nil)
	kept, due := dev.schedule(t, preset, "Of the owner", nil), dev.as(colleague).schedule(t, preset, "Due", nil)
	idle := dev.as(colleague).schedule(t, preset, "Idle", nil)
	paused := dev.as(colleague).schedule(t, preset, "Paused", map[string]any{"enabled": false})
	queued, ownRun := dev.as(colleague).launch(t, nil), dev.launch(t, nil)
	queuedTurn := c.send(t, waiting.ID, colleague, "Start something")
	past := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	makeDue(t, db, kept.ID, past)
	makeDue(t, db, due.ID, past)
	// A worker took the time before, and did not get to launch its run.
	if _, err := db.ExecContext(t.Context(), `UPDATE scheduled_runs SET pending_run_id = gen_random_uuid(), pending_due_at = next_run_at, pending_since = now()
		WHERE id = $1`, due.ID); err != nil {
		t.Fatal(err)
	}
	c.srv.Stop(t)
	before := len(stack.RunnerRequests(t))
	migrateAgain(t, db, lastSharedMigration)
	use(stack.Start(t))

	wantOwner(t, c.srv, c.project.ID, owner)
	c.srv.Do(t, "GET", "/api/v1/projects/"+c.project.ID, colleague.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	c.wantHidden(t, "the creator before an invitation", colleague, thread.ID, queuedTurn.ID, everything)

	if run := dev.cancelledRun(t, queued.ID, "LAUNCHER_NOT_PERMITTED"); run.StartedAt != nil || run.LaunchedBy == nil || run.LaunchedBy.ID != colleague.ID {
		t.Errorf("queued run = %+v, want that it never started and is still theirs", run)
	}
	if run := dev.awaitRun(t, ownRun.ID, finished); run.Status != "passed" {
		t.Errorf("queued run of the owner = %+v, want it to go on", run)
	}
	scheduled := dev.awaitSchedule(t, kept.ID, func(s scheduledRun) bool { return s.LastRun != nil && s.LastRun.FinishedAt != nil })
	if !scheduled.Enabled || scheduled.Suspension != nil || !scheduled.LastDue.DueAt.Equal(past) {
		t.Errorf("schedule of the owner = %+v, want it to go on", scheduled)
	}
	suspended := dev.scheduled(t, due.ID)
	if s := suspended; s.Enabled || s.NextRunAt != nil || s.LastRun != nil || s.LastDue != nil || s.Suspension == nil ||
		s.Suspension.Code != "OWNER_WITHOUT_ACCESS" || s.Suspension.Message == "" || s.Owner == nil || s.Owner.ID != colleague.ID {
		t.Errorf("schedule of the colleague = %+v %+v, want it suspended before it launched anything", s, s.Suspension)
	}
	if s := dev.scheduled(t, paused.ID); s.Enabled || s.Suspension != nil {
		t.Errorf("paused schedule = %+v, want no suspension", s)
	}

	for id, want := range history {
		if got := recorded(id); !reflect.DeepEqual(got, want) {
			t.Errorf("finished run = %+v, want it as before %+v", got, want)
		}
		dev.wantCanControl(t, id, owner, false)
	}
	if by := history[orphanRun.ID].Run.LaunchedBy; by != nil {
		t.Errorf("run of the deleted user was launched by %+v, want nobody", by)
	}

	// An invitation gives back the whole conversation, and starts nothing.
	invite(t, c.srv, owner, c.project.ID, colleague.ID).Want(t, 201, nil)
	c.account = colleague
	var conversation struct{ Items []chatTurn }
	c.srv.Do(t, "GET", c.threads()+"/"+thread.ID+"/turns", colleague.AccessToken, nil).Want(t, 200, &conversation)
	if turns := conversation.Items; len(turns) != 2 || turns[0].User.ID != owner.ID || turns[0].Prompt != "Which number?" || len(turns[0].Items) == 0 ||
		turns[1].User.ID != colleague.ID || turns[1].Prompt != "Remember the number 7" || len(turns[1].Items) == 0 {
		t.Errorf("conversation = %+v, want the turns of both users", turns)
	}
	c.wantHidden(t, "the owner who took part", owner, thread.ID, conversation.Items[0].ID, everything)
	if queuedTurn = c.await(t, queuedTurn, chatTurn.ended); queuedTurn.Status != "failed" && queuedTurn.Status != "cancelled" {
		t.Errorf("queued turn = %+v, want it refused", queuedTurn)
	}
	if started := len(stack.RunnerRequests(t)) - before; started != 2 {
		t.Errorf("%d runners started since the upgrade, want those of the owner's two runs", started)
	}
	if turn := c.ask(t, thread.ID, colleague, "And now?"); turn.Status != "completed" || turn.Number != 3 {
		t.Errorf("turn after the invitation = %+v, want the conversation to go on", turn)
	}
	if s := dev.scheduled(t, due.ID); s.Enabled || s.Suspension == nil {
		t.Errorf("schedule after the invitation = %+v, want it to stay suspended", s)
	}
	var enabled scheduledRun
	c.srv.Do(t, "PATCH", schedulesPath(c.project)+"/"+due.ID, colleague.AccessToken, map[string]any{"enabled": true}).Want(t, 200, &enabled)
	if !enabled.Enabled || enabled.Suspension != nil || enabled.NextRunAt == nil {
		t.Errorf("schedule after it was enabled = %+v, want it to go on", enabled)
	}

	// Drain the server before changing the schema, as on the way up. The
	// API must not reuse prepared queries from the newer schema.
	c.srv.Stop(t)
	if _, err := newMigrations(t, db).DownTo(t.Context(), lastMigrationBeforeOwners); err != nil {
		t.Fatal(err)
	}
	use(stack.Start(t, "api"))
	// The release before says it in its own words.
	if s := dev.scheduled(t, idle.ID); s.Enabled || s.Suspension == nil || s.Suspension.Code != "OWNER_REMOVED" {
		t.Errorf("schedule after the way back = %+v %+v, want it to stay suspended", s, s.Suspension)
	}

	// A conversation without a creator is closed to everybody.
	invite(t, c.srv, owner, c.project.ID, admin.ID).Want(t, 201, nil)
	for who, account := range map[string]support.Account{"the owner": owner, "a member": colleague, "an administrator": admin} {
		c.wantHidden(t, who, account, orphan.ID, orphanTurn.ID, everything)
	}
}

// TestForeignKeysHaveAnIndex finds the tables that PostgreSQL would read as a
// whole for each deletion of what they refer to. Of a key with two columns, the
// last one alone finds the few rows: the first is the Project.
func TestForeignKeysHaveAnIndex(t *testing.T) {
	t.Parallel()
	rows, err := support.NewStack(t, nil).OpenDB(t).QueryContext(t.Context(), `
		SELECT key.conrelid::regclass || '.' || key.conname FROM pg_constraint AS key
		WHERE key.contype = 'f' AND NOT EXISTS (
			SELECT FROM pg_index AS index WHERE index.indrelid = key.conrelid
			AND ((index.indkey::int2[])[0:cardinality(key.conkey) - 1] @> key.conkey OR index.indkey[0] = key.conkey[cardinality(key.conkey)])
			AND (index.indpred IS NULL OR pg_get_expr(index.indpred, index.indrelid) LIKE '%IS NOT NULL%'))
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		t.Errorf("foreign key %s has no index", key)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
