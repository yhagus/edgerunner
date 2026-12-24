package platform_test

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/runner/fake"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// The tests in this file name records by IDs in upper case, which are the same
// UUIDs, and expect what the usual spelling does.

func (tr tracker) shouting() tracker {
	tr.project.ID = strings.ToUpper(tr.project.ID)
	tr.path = "/api/v1/projects/" + tr.project.ID + "/tracked-repositories"
	return tr
}

func TestUpperCaseIDCancelsALiveRun(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{
		reported(protocol.Progress{Kind: "begin", Total: 1}), {Stdout: "up to here"}, {Hang: fake.HangUntilCancelled}}})
	for transport, cancel := range map[string]func(projectID, id string){
		"HTTP": func(projectID, id string) {
			dev.srv.Do(t, "POST", testRunsPath(project{ID: projectID})+"/"+id+"/cancel", dev.account.AccessToken, nil).Want(t, 200, nil)
		},
		"gRPC": func(projectID, id string) {
			_, err := projectv1.NewTestRunServiceClient(dev.srv.GRPC).CancelTestRun(support.Bearer(t.Context(), dev.account.AccessToken),
				&projectv1.CancelTestRunRequest{ProjectId: projectID, Id: id})
			if err != nil {
				t.Fatal(err)
			}
		},
	} {
		run := dev.launch(t, nil)
		dev.awaitRun(t, run.ID, func(r testRun) bool { return r.Counts.Total == 1 })
		cancel(strings.ToUpper(dev.project.ID), strings.ToUpper(run.ID))
		run = dev.awaitRun(t, run.ID, finished)
		if run.Status != "cancelled" || run.CancelRequestedAt == nil || len(dev.artifacts(t, run.ID)) != 1 {
			t.Errorf("run cancelled over %s = %+v with %d artifacts, want its worker to stop it and keep the log", transport, run, len(dev.artifacts(t, run.ID)))
		}
	}
	wantNothingLeft(t, stack, dev.srv)
}

func TestUpperCaseIDFollowsARun(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{reported(protocol.Progress{Kind: "begin", Total: 1}), {WaitFor: "watched"}}})
	run := dev.launch(t, nil)
	dev.awaitRun(t, run.ID, func(r testRun) bool { return r.Counts.Total == 1 })

	// Straight at the raw route, without a signed link.
	res := openStream(t, dev.srv.URL+testRunsPath(dev.shouting().project)+"/"+strings.ToUpper(run.ID)+"/events", dev.account.AccessToken)
	if res.StatusCode != 200 {
		t.Fatalf("stream = %d", res.StatusCode)
	}
	watching := &viewer{Response: res, lines: bufio.NewScanner(res.Body)}
	received := make(chan string, 1)
	go func() {
		e, _ := watching.next()
		received <- e.Type
	}()
	select {
	case got := <-received:
		if got != "run_started" {
			t.Errorf("first event = %q, want run_started", got)
		}
	case <-time.After(10 * time.Second):
		t.Error("the stream has no event of the run")
	}
	stack.SignalRunner(t, "watched")
	dev.awaitRun(t, run.ID, finished)
}

func TestUpperCaseIDRotatesAGitCredential(t *testing.T) {
	t.Parallel()
	const token, revoked = "glpat-correctAccessToken", "glpat-revokedAccessToken"
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	remoteURL, caFile := remote.ServeHTTPS(t, "git", token)
	stack := support.NewStack(t, with(localRemotes, map[string]string{"GIT_CA_FILE": caFile}))
	stack.KeepSecret(token, revoked)
	tr := newTracker(t, stack.Start(t))
	credential := tr.token(t, remoteURL, revoked)
	repo := tr.register(t, "Web", remoteURL, credential)
	tr.await(t, repo.ID, failedWith("AUTHENTICATION_FAILED"))

	tr.srv.Do(t, "PATCH", "/api/v1/git-credentials/"+strings.ToUpper(credential), tr.account.AccessToken, map[string]string{"secret": token}).Want(t, 200, nil)
	tr.sync(t, repo.ID)
	tr.await(t, repo.ID, syncedAt(commit))
}

func TestUpperCaseIDSetsAWebhook(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, localReceivers)
	db := stack.OpenDB(t)
	dev := newTracker(t, stack.Start(t)).environment(t, "dev")
	first, second := newReceiver(t), newReceiver(t)
	s := failingSchedule(t, stack, dev, "nightly", map[string]any{"kind": "generic", "url": first.URL})
	dev.srv.Do(t, "PUT", schedulesPath(dev.shouting().project)+"/"+strings.ToUpper(s.ID)+"/webhook", dev.account.AccessToken, map[string]any{"kind": "generic", "url": second.URL,
		"headers": []map[string]string{{"name": "X-Key", "value": "value"}}}).Want(t, 200, nil)
	makeDue(t, db, s.ID, time.Now())
	dev.awaitSchedule(t, s.ID, deliveredOr("delivered"))
	if messages := second.received(); len(messages) != 1 || messages[0].header.Get("X-Key") != "value" || len(first.received()) != 0 {
		t.Errorf("the new receiver got %+v", messages)
	}
}

func TestUpperCaseIDDeletesTheFilesOfAProject(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	gone, kept := tr.register(t, "Gone", remote.URL, ""), tr.register(t, "Kept", remote.URL, "")
	tr.await(t, gone.ID, syncedAt(commit))
	tr.await(t, kept.ID, syncedAt(commit))

	tr.shouting().do(t, "DELETE", "/"+strings.ToUpper(gone.ID), nil).Want(t, 204, nil)
	wantFiles(t, stack.Env["GIT_MIRROR_ROOT"], kept.ID)
	tr.srv.Do(t, "DELETE", "/api/v1/projects/"+strings.ToUpper(tr.project.ID), tr.account.AccessToken, nil).Want(t, 204, nil)
	wantFiles(t, stack.Env["GIT_MIRROR_ROOT"])
	wantFiles(t, stack.Env["QA_ASSET_ROOT"])
}

// wantFiles requires that root holds nothing but the named folders.
func wantFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			got = append(got, e.Name())
		}
	}
	if !slices.Equal(got, names) {
		t.Errorf("%s holds %q, want %q", filepath.Base(root), got, names)
	}
}

// TestUpperCaseIDsInABody covers IDs in nested messages, optional fields and
// lists.
func TestUpperCaseIDsInABody(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a\nb")
	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Web", remote.URL, "")
	tr.await(t, repo.ID, syncedAt(commit))
	dev, stg := tr.environment(t, "dev"), tr.environment(t, "stg")
	up := strings.ToUpper

	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{{Stdout: "evidence"}}})
	override := []map[string]string{{"repositoryId": up(repo.ID), "ref": commit}}
	run := dev.awaitRun(t, dev.launch(t, map[string]any{"targetEnvironmentId": up(dev.id), "branchOverrides": override}).ID, finished)
	if len(run.Refs) != 1 || run.Refs[0].RepositoryID != repo.ID || run.Refs[0].Source != "override" || run.Environment.ID != dev.id {
		t.Errorf("run = %+v", run)
	}
	preset := dev.preset(t, "Nightly", nil)
	var changed runPreset
	dev.srv.Do(t, "PATCH", presetsPath(tr.project)+"/"+preset.ID, dev.account.AccessToken, map[string]any{"targetEnvironmentId": up(stg.id)}).Want(t, 200, &changed)
	if changed.TargetEnvironmentID != stg.id {
		t.Errorf("preset = %+v, want the environment %s", changed, stg.id)
	}

	evidence := dev.artifacts(t, run.ID)
	f := tr.report(t, map[string]any{"testRunId": up(run.ID), "targetEnvironmentId": up(dev.id), "artifactIds": []string{up(evidence[0].ID)},
		"codeReferences": []any{map[string]any{"repositoryId": up(repo.ID), "path": "a.txt", "startLine": 1}}})
	if f.TestRun.ID != run.ID || f.Environment.ID != dev.id || f.Artifacts[0].ID != evidence[0].ID || f.CodeReferences[0].RepositoryID != repo.ID {
		t.Errorf("finding = %+v", f)
	}
}
