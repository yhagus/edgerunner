package platform_test

import (
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

func TestShareLinkStorageKeepsIndependentReviewedSnapshots(t *testing.T) {
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "share-storage")
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	var draft struct{ Revision string }
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "First report", "internalName": "client"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	first := biz.StoredShareLink{ID: "first", SnapshotID: "first-snapshot", ProjectID: tr.project.ID, TestRunID: run.ID, PublisherID: tr.account.ID, InternalName: "client", Revision: draft.Revision, Report: biz.PublishedTestRunReport{Title: "First report", PublishedAt: now}}
	if err := store.CreateShareLink(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "First report", "internalName": "developer"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	second := first
	second.Revision = draft.Revision
	second.ID = "second"
	second.SnapshotID = "second-snapshot"
	second.InternalName = "developer"
	if err := store.CreateShareLink(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	got, err := store.ShareLink(t.Context(), first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.InternalName != "client" || got.Report.Title != "First report" {
		t.Fatalf("stored link = %+v", got)
	}
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Changed"}).Want(t, 200, nil)
	if err := store.CreateShareLink(t.Context(), first); err == nil {
		t.Fatal("stale review accepted")
	}
	got, err = store.ShareLink(t.Context(), second.ID)
	if err != nil || got.Report.Title != "First report" {
		t.Fatalf("snapshot changed: %+v, %v", got, err)
	}
}
