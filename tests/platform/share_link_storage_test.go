package platform_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

func TestShareLinkStorageKeepsIndependentReviewedSnapshots(t *testing.T) {
	t.Parallel()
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
	expiry := now.Add(7 * 24 * time.Hour)
	source, err := store.TestRun(t.Context(), tr.project.ID, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	storedDraft, err := store.PublicationDraft(t.Context(), tr.project.ID, run.ID, tr.account.ID)
	if err != nil {
		t.Fatal(err)
	}
	report, ok := biz.NewPublishedTestRunReport(source, storedDraft, draft.Revision, now)
	if !ok {
		t.Fatal("could not create reviewed report")
	}
	first := biz.StoredShareLink{ID: "first", SnapshotID: "first-snapshot", ProjectID: tr.project.ID, TestRunID: run.ID, PublisherID: tr.account.ID, InternalName: "client", Revision: draft.Revision, ReviewedWarnings: "[]", Report: report, ExpiresAt: &expiry}
	if err := store.CreateShareLink(t.Context(), first, nil); err != nil {
		t.Fatal(err)
	}
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "First report", "internalName": "developer"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	second := first
	second.Revision = draft.Revision
	second.ID = "second"
	second.SnapshotID = "second-snapshot"
	second.InternalName = "developer"
	if err := store.CreateShareLink(t.Context(), second, nil); err != nil {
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
	if err := store.CreateShareLink(t.Context(), first, nil); err == nil {
		t.Fatal("stale review accepted")
	}
	got, err = store.ShareLink(t.Context(), second.ID)
	if err != nil || got.Report.Title != "First report" {
		t.Fatalf("snapshot changed: %+v, %v", got, err)
	}
}

func TestPublisherCanCreateReviewedShareLink(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "publish")
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	var draft struct{ Revision string }
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Reviewed", "internalName": "client"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	since := support.AuditClock()
	var result struct{ URL, Id string }
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &result)
	if result.URL == "" {
		t.Fatal("missing share URL")
	}
	var listed []struct {
		Id, Title, InternalName, Status string
		History                         []struct{ Action, Actor string }
	}
	management := "/api/v1/projects/" + tr.project.ID + "/shared-reports"
	env.srv.Do(t, "GET", management, env.account.AccessToken, nil).Want(t, 200, &listed)
	if len(listed) != 1 || listed[0].Id != result.Id || listed[0].Title != "Reviewed" || listed[0].InternalName != "client" || listed[0].Status != "active" {
		t.Fatalf("listed reports = %+v", listed)
	}
	if len(listed[0].History) < 2 {
		t.Fatalf("missing publication history: %+v", listed)
	}
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	id := result.URL[strings.LastIndex(result.URL, "/")+1:]
	if _, err := store.RecipientShareLink(t.Context(), id, time.Now().UTC(), false); err != nil {
		t.Fatal(err)
	}
	before, err := store.ShareLink(t.Context(), id)
	if err != nil || before.ViewCount != 0 {
		t.Fatalf("preview counted as view: %+v, %v", before, err)
	}
	var recipient struct{ Title, Status string }
	response := env.srv.Do(t, "GET", "/api/v1/shared-reports/"+id, "", nil)
	response.Want(t, 200, &recipient)
	if bytes.Contains(response.Body, []byte("client")) || bytes.Contains(response.Body, []byte(run.ID)) || bytes.Contains(response.Body, []byte(tr.project.ID)) {
		t.Fatal("recipient body includes private details")
	}
	if response.Header.Get("Referrer-Policy") != "no-referrer" || response.Header.Get("X-Robots-Tag") == "" || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("missing recipient privacy headers")
	}

	if recipient.Title != "Reviewed" || recipient.Status == "" {
		t.Fatalf("recipient report = %+v", recipient)
	}
	env.srv.Do(t, "GET", "/api/v1/shared-reports/invalid", "", nil).Want(t, 404, nil)
	after, err := store.ShareLink(t.Context(), id)
	if err != nil || after.ViewCount != 1 || after.FirstViewedAt == nil || after.LastViewedAt == nil {
		t.Fatalf("recipient view not recorded: %+v, %v", after, err)
	}

	var managed struct{ ExpiresAt string }
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID+"/shared-reports/"+result.Id, tr.account.AccessToken, map[string]any{"expiryDays": 30}).Want(t, 200, &managed)
	if managed.ExpiresAt == "" {
		t.Fatal("missing updated expiry")
	}
	if _, err := stack.OpenDB(t).ExecContext(t.Context(), "UPDATE share_links SET expires_at = $1 WHERE id = $2", time.Now().Add(-time.Hour), id); err != nil {
		t.Fatal(err)
	}
	expired := env.srv.Do(t, "GET", "/api/v1/shared-reports/"+id, "", nil)
	expired.Want(t, 404, nil)
	invalid := env.srv.Do(t, "GET", "/api/v1/shared-reports/invalid", "", nil)
	if !bytes.Equal(expired.Body, invalid.Body) {
		t.Fatal("expired and invalid responses differ")
	}
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID+"/shared-reports/"+result.Id, tr.account.AccessToken, map[string]any{"expiryDays": 7}).Want(t, 200, nil)
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+id, "", nil).Want(t, 200, nil)
	var second struct{ URL, Id string }
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &second)
	env.srv.Do(t, "POST", management+"/"+result.Id+"/revoke", env.account.AccessToken, map[string]any{}).Want(t, 204, nil)
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+id, "", nil).Want(t, 404, nil)
	secondToken := second.URL[strings.LastIndex(second.URL, "/")+1:]
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+secondToken, "", nil).Want(t, 200, nil)
	env.srv.Do(t, "PATCH", management+"/"+result.Id, env.account.AccessToken, map[string]any{"expiryDays": 7}).Want(t, 404, nil)
	wantEvents := map[string]bool{"share_link.create": false, "share_link.publish": false, "share_link.expiry_change": false, "share_link.revoke": false}
	for _, event := range stack.State.AuditEvents(t, since) {
		if _, ok := wantEvents[event.Action]; !ok || event.Target != result.Id {
			continue
		}
		if event.Actor != tr.account.ID || event.Target != result.Id || strings.Contains(event.Details, id) || strings.Contains(event.Target, id) {
			t.Fatalf("unsafe audit event: %+v", event)
		}
		wantEvents[event.Action] = true
	}
	for action, seen := range wantEvents {
		if !seen {
			t.Fatalf("missing audit event %s", action)
		}
	}
	settings := sharingSettings{Enabled: false, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	link, err := store.ShareLink(t.Context(), id)
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+id, "", nil).Want(t, 404, nil)
	if err != nil || !link.Revoked {
		t.Fatalf("disabling sharing did not revoke link: %+v, %v", link, err)
	}
	settings.Enabled = true
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Changed"}).Want(t, 200, nil)
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 409, nil)
	env.srv.Do(t, "GET", path, env.account.AccessToken, nil).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	var replacement struct{ URL string }
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &replacement)
	replacementToken := replacement.URL[strings.LastIndex(replacement.URL, "/")+1:]
	deletedAt := support.AuditClock()
	if err := store.DeleteTestRun(t.Context(), run.ID); err != nil {
		t.Fatal(err)
	}
	foundRemoval := false
	for _, event := range stack.State.AuditEvents(t, deletedAt) {
		if event.Action == "share_link.revoke" && strings.Contains(event.Details, "test_run_deleted") {
			foundRemoval = true
			if event.Actor != "" || strings.Contains(event.Details, replacementToken) {
				t.Fatalf("unsafe system audit: %+v", event)
			}
		}
	}
	if !foundRemoval {
		t.Fatal("missing Test Run withdrawal audit")
	}
	removed := env.srv.Do(t, "GET", "/api/v1/shared-reports/"+replacementToken, "", nil)
	removed.Want(t, 404, nil)
	if !bytes.Equal(removed.Body, invalid.Body) {
		t.Fatal("deleted and invalid responses differ")
	}
}

func TestRemovingPublisherPermanentlyRevokesShareLinks(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "remove-publisher")
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 30}}).Want(t, 200, nil)
	member := tr.member(t, env.srv.NewAccount(t, biz.RoleQAEngineer))
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	var draft struct{ Revision string }
	var result struct{ URL, Id string }
	env.srv.Do(t, "PUT", path, member.AccessToken, map[string]any{"title": "Reviewed"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", member.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	env.srv.Do(t, "POST", path+"/publish", member.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 90}).Want(t, 403, nil)
	env.srv.Do(t, "POST", path+"/publish", member.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 0}).Want(t, 403, nil)
	env.srv.Do(t, "POST", path+"/publish", member.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &result)
	management := "/api/v1/projects/" + tr.project.ID + "/shared-reports"
	colleague := tr.member(t, env.srv.NewAccount(t, biz.RoleQAEngineer))
	viewer := tr.member(t, env.srv.SignIn(t, biz.RoleViewer))
	var own []struct{ Id string }
	env.srv.Do(t, "GET", management, member.AccessToken, nil).Want(t, 200, &own)
	if len(own) != 1 || own[0].Id != result.Id {
		t.Fatalf("publisher list = %+v", own)
	}
	var others []struct{ Id string }
	env.srv.Do(t, "GET", management, colleague.AccessToken, nil).Want(t, 200, &others)
	if len(others) != 0 {
		t.Fatalf("colleague list = %+v", others)
	}
	env.srv.Do(t, "POST", management+"/"+result.Id+"/revoke", colleague.AccessToken, map[string]any{}).Want(t, 403, nil)
	env.srv.Do(t, "GET", management, viewer.AccessToken, nil).Want(t, 403, nil)
	env.srv.Do(t, "GET", management, "", nil).Want(t, 401, nil)
	var ownerList []struct{ Id string }
	env.srv.Do(t, "GET", management, tr.account.AccessToken, nil).Want(t, 200, &ownerList)
	if len(ownerList) != 1 || ownerList[0].Id != result.Id {
		t.Fatalf("owner list = %+v", ownerList)
	}
	token := result.URL[strings.LastIndex(result.URL, "/")+1:]
	response := env.srv.Do(t, "GET", "/api/v1/shared-reports/"+token, "", nil)
	response.Want(t, 200, nil)
	role, ok := stack.State.Role(t, biz.RoleQAEngineer)
	if !ok {
		t.Fatal("missing role")
	}
	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, "projects:read")
	env.srv.Do(t, "POST", management+"/"+result.Id+"/revoke", member.AccessToken, map[string]any{}).Want(t, 403, nil)
	var noAccess []struct{ Id string }
	env.srv.Do(t, "GET", management, member.AccessToken, nil).Want(t, 200, &noAccess)
	if len(noAccess) != 0 {
		t.Fatalf("links visible after grant removal: %+v", noAccess)
	}
	unavailable := env.srv.Do(t, "GET", "/api/v1/shared-reports/"+token, "", nil)
	unavailable.Want(t, 404, nil)
	invalid := env.srv.Do(t, "GET", "/api/v1/shared-reports/invalid", "", nil)
	invalid.Want(t, 404, nil)
	if !bytes.Equal(unavailable.Body, invalid.Body) {
		t.Fatal("unavailable responses differ")
	}
	stack.State.ReplaceGrants(t, biz.RoleQAEngineer, role.Permissions...)
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+token, "", nil).Want(t, 200, nil)
	var another struct{ URL, Id string }
	env.srv.Do(t, "POST", path+"/publish", member.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &another)
	env.srv.Do(t, "POST", management+"/"+another.Id+"/revoke", tr.account.AccessToken, map[string]any{}).Want(t, 204, nil)
	anotherToken := another.URL[strings.LastIndex(another.URL, "/")+1:]
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+anotherToken, "", nil).Want(t, 404, nil)
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+token, "", nil).Want(t, 200, nil)
	since := support.AuditClock()
	env.srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID+"/members/"+member.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	foundWithdrawal := false
	for _, event := range stack.State.AuditEvents(t, since) {
		if event.Action == "share_link.revoke" && event.Target == result.Id && strings.Contains(event.Details, "publisher_removed") {
			foundWithdrawal = true
			if event.Actor != "" || strings.Contains(event.Details, token) {
				t.Fatalf("unsafe system audit: %+v", event)
			}
		}
	}
	if !foundWithdrawal {
		t.Fatal("missing automatic withdrawal audit")
	}
	tr.member(t, member)
	env.srv.Do(t, "GET", "/api/v1/shared-reports/"+token, "", nil).Want(t, 404, nil)
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	id := result.URL[strings.LastIndex(result.URL, "/")+1:]
	link, err := store.ShareLink(t.Context(), id)
	if err != nil || !link.Revoked {
		t.Fatalf("removed publisher link revived: %+v, %v", link, err)
	}
}

func TestPublicationRejectsMissingResultSelectionWithoutReplacingSnapshot(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "stale-selection")
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	var draft struct{ Revision string }
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Published"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	var link struct{ URL string }
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &link)
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Changed", "showResults": true, "results": []map[string]any{{"id": "missing", "title": "Stale detail"}}}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 409, nil)
	token := link.URL[strings.LastIndex(link.URL, "/")+1:]
	response := env.srv.Do(t, "GET", "/api/v1/shared-reports/"+token, "", nil)
	response.Want(t, 200, nil)
	if bytes.Contains(response.Body, []byte("Stale detail")) || !bytes.Contains(response.Body, []byte("Published")) {
		t.Fatal("failed publication changed recipient snapshot")
	}
}

func TestRequiredPasswordProtectsPublishedReport(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "password-protection")
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, RequirePasswords: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	var draft struct{ Revision string }
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Private title"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 403, nil)
	var result struct{ URL, ID string }
	since := support.AuditClock()
	published := env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7, "password": "correct horse battery"})
	published.Want(t, 200, &result)
	if bytes.Contains(published.Body, []byte("correct horse battery")) {
		t.Fatal("publication response exposed password")
	}
	for _, event := range stack.State.AuditEvents(t, since) {
		if strings.Contains(event.Details, "correct horse battery") {
			t.Fatal("audit event exposed password")
		}
	}
	token := result.URL[strings.LastIndex(result.URL, "/")+1:]
	response := env.srv.Do(t, "GET", "/api/v1/shared-reports/"+token, "", nil)
	if bytes.Contains(response.Body, []byte("Private title")) {
		t.Fatal("password prompt exposed report title")
	}
	request, err := http.NewRequestWithContext(t.Context(), "GET", env.srv.URL+"/api/v1/shared-reports/"+token, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Share-Password", base64.StdEncoding.EncodeToString([]byte("correct horse battery")))
	opened, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Body.Close()
	body, err := io.ReadAll(opened.Body)
	if err != nil {
		t.Fatal(err)
	}
	if opened.StatusCode != http.StatusOK || !bytes.Contains(body, []byte("Private title")) {
		t.Fatalf("correct password did not open report: status %d, body %s", opened.StatusCode, body)
	}
	var other struct{ URL string }
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7, "password": "another password"}).Want(t, 200, &other)
	otherToken := other.URL[strings.LastIndex(other.URL, "/")+1:]
	request, err = http.NewRequestWithContext(t.Context(), "GET", env.srv.URL+"/api/v1/shared-reports/"+otherToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Share-Password", base64.StdEncoding.EncodeToString([]byte("correct horse battery")))
	crossLink, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	crossLink.Body.Close()
	if crossLink.StatusCode != http.StatusUnauthorized {
		t.Fatalf("cross-link password status %d", crossLink.StatusCode)
	}
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID+"/shared-reports/"+result.ID, tr.account.AccessToken, map[string]any{"expiryDays": 7, "password": "new password"}).Want(t, 200, nil)
	request, err = http.NewRequestWithContext(t.Context(), "GET", env.srv.URL+"/api/v1/shared-reports/"+token, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Share-Password", base64.StdEncoding.EncodeToString([]byte("correct horse battery")))
	old, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	old.Body.Close()
	if old.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old password status %d", old.StatusCode)
	}
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID+"/shared-reports/"+result.ID, tr.account.AccessToken, map[string]any{"password": ""}).Want(t, 403, nil)
	request, err = http.NewRequestWithContext(t.Context(), "GET", env.srv.URL+"/api/v1/shared-reports/"+token, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Share-Password", base64.StdEncoding.EncodeToString([]byte("new password")))
	changed, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	changed.Body.Close()
	if changed.StatusCode != http.StatusOK {
		t.Fatalf("new password status %d", changed.StatusCode)
	}
	for i := 0; i < 5; i++ {
		request, err = http.NewRequestWithContext(t.Context(), "GET", env.srv.URL+"/api/v1/shared-reports/"+token, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("X-Share-Password", base64.StdEncoding.EncodeToString([]byte("wrong password")))
		attempt, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		attempt.Body.Close()
		if attempt.StatusCode != http.StatusUnauthorized {
			t.Fatalf("wrong password status %d", attempt.StatusCode)
		}
	}
	request, err = http.NewRequestWithContext(t.Context(), "GET", env.srv.URL+"/api/v1/shared-reports/"+token, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Share-Password", base64.StdEncoding.EncodeToString([]byte("new password")))
	limited, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	limited.Body.Close()
	if limited.StatusCode != http.StatusUnauthorized {
		t.Fatalf("rate limit status %d", limited.StatusCode)
	}
}

func TestFindingShareWithdrawsWhenOriginalRunIsDeleted(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "finding-source-removal")
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	finding := tr.report(t, map[string]any{"testRunId": run.ID})
	path := findingsPath(tr.project) + "/" + finding.ID + "/publication-draft"
	var draft struct{ Revision string }
	env.srv.Do(t, "PUT", path, tr.account.AccessToken, map[string]any{"title": "Reviewed finding"}).Want(t, 200, &draft)
	env.srv.Do(t, "POST", path+"/review", tr.account.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	var link struct{ URL, ID string }
	env.srv.Do(t, "POST", path+"/publish", tr.account.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &link)
	token := link.URL[strings.LastIndex(link.URL, "/")+1:]
	recipient := "/api/v1/shared-findings/" + token
	env.srv.Do(t, "GET", recipient, "", nil).Want(t, 200, nil)
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	since := support.AuditClock()
	if err := store.DeleteTestRun(t.Context(), run.ID); err != nil {
		t.Fatal(err)
	}
	removed := env.srv.Do(t, "GET", recipient, "", nil)
	removed.Want(t, 404, nil)
	invalid := env.srv.Do(t, "GET", "/api/v1/shared-findings/invalid", "", nil)
	invalid.Want(t, 404, nil)
	if !bytes.Equal(removed.Body, invalid.Body) {
		t.Fatal("withdrawn and invalid finding responses differ")
	}
	found := false
	for _, event := range stack.State.AuditEvents(t, since) {
		if event.Action == "share_link.revoke" && event.Target == link.ID && strings.Contains(event.Details, "test_run_deleted") {
			found = true
		}
	}
	if !found {
		t.Fatal("missing finding withdrawal audit")
	}
}

func publishFindingForLifecycle(t *testing.T, tr tracker, publisher support.Account, findingID string) (string, string) {
	t.Helper()
	path := findingsPath(tr.project) + "/" + findingID + "/publication-draft"
	var draft struct{ Revision string }
	tr.srv.Do(t, "PUT", path, publisher.AccessToken, map[string]any{"title": "Reviewed finding"}).Want(t, 200, &draft)
	tr.srv.Do(t, "POST", path+"/review", publisher.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	var link struct{ URL, ID string }
	tr.srv.Do(t, "POST", path+"/publish", publisher.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).Want(t, 200, &link)
	return link.ID, link.URL[strings.LastIndex(link.URL, "/")+1:]
}

func TestFindingAndProjectDeletionWithdrawOnlyAssociatedReports(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	member := tr.member(t, srv.NewAccount(t, biz.RoleQAEngineer))
	removedFinding := tr.report(t, nil)
	survivor := tr.report(t, map[string]any{"title": "Other finding"})
	removedID, removedToken := publishFindingForLifecycle(t, tr, member, removedFinding.ID)
	_, survivorToken := publishFindingForLifecycle(t, tr, tr.account, survivor.ID)
	var otherProject project
	srv.Do(t, "POST", "/api/v1/projects", tr.account.AccessToken, map[string]string{"slug": "other-lifecycle", "name": "Other lifecycle"}).Want(t, 201, &otherProject)
	other := tracker{srv: srv, account: tr.account, project: otherProject}
	srv.Do(t, "PATCH", "/api/v1/projects/"+other.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	other.member(t, member)
	otherFinding := other.report(t, nil)
	_, otherToken := publishFindingForLifecycle(t, other, member, otherFinding.ID)
	since := support.AuditClock()
	srv.Do(t, "DELETE", findingsPath(tr.project)+"/"+removedFinding.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	invalid := srv.Do(t, "GET", "/api/v1/shared-findings/invalid", "", nil)
	gone := srv.Do(t, "GET", "/api/v1/shared-findings/"+removedToken, "", nil)
	gone.Want(t, 404, nil)
	if !bytes.Equal(gone.Body, invalid.Body) {
		t.Fatal("deleted finding response differs")
	}
	srv.Do(t, "GET", "/api/v1/shared-findings/"+survivorToken, "", nil).Want(t, 200, nil)
	srv.Do(t, "GET", "/api/v1/shared-findings/"+otherToken, "", nil).Want(t, 200, nil)
	found := false
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.Action == "share_link.revoke" && e.Target == removedID && strings.Contains(e.Details, "finding_deleted") {
			found = true
		}
	}
	if !found {
		t.Fatal("missing finding deletion audit")
	}
	srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID+"/members/"+member.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", "/api/v1/shared-findings/"+otherToken, "", nil).Want(t, 200, nil)
	since = support.AuditClock()
	srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	gone = srv.Do(t, "GET", "/api/v1/shared-findings/"+survivorToken, "", nil)
	gone.Want(t, 404, nil)
	if !bytes.Equal(gone.Body, invalid.Body) {
		t.Fatal("deleted project response differs")
	}
	srv.Do(t, "GET", "/api/v1/shared-findings/"+otherToken, "", nil).Want(t, 200, nil)
	found = false
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.Action == "share_link.revoke" && strings.Contains(e.Details, "project_deleted") {
			found = true
		}
	}
	if !found {
		t.Fatal("missing project deletion audit")
	}
}

func TestConcurrentPublicationAndMembershipRemovalCannotLeaveLiveLink(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	member := tr.member(t, srv.NewAccount(t, biz.RoleQAEngineer))
	finding := tr.report(t, nil)
	path := findingsPath(tr.project) + "/" + finding.ID + "/publication-draft"
	var draft struct{ Revision string }
	srv.Do(t, "PUT", path, member.AccessToken, map[string]any{"title": "Concurrent report"}).Want(t, 200, &draft)
	srv.Do(t, "POST", path+"/review", member.AccessToken, map[string]any{"revision": draft.Revision}).Want(t, 200, nil)
	start := make(chan struct{})
	published := make(chan support.Response, 1)
	removed := make(chan support.Response, 1)
	go func() {
		<-start
		published <- srv.Do(t, "POST", path+"/publish", member.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7})
	}()
	go func() {
		<-start
		removed <- srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID+"/members/"+member.ID, tr.account.AccessToken, nil)
	}()
	close(start)
	p, r := <-published, <-removed
	r.Want(t, 204, nil)
	if p.Status == 200 {
		var link struct{ URL string }
		if err := json.Unmarshal(p.Body, &link); err != nil {
			t.Fatal(err)
		}
		token := link.URL[strings.LastIndex(link.URL, "/")+1:]
		srv.Do(t, "GET", "/api/v1/shared-findings/"+token, "", nil).Want(t, 404, nil)
	} else if p.Status != 403 && p.Status != 404 {
		t.Fatalf("publication returned %d: %s", p.Status, p.Body)
	}
	tr.member(t, member)
	if p.Status == 200 {
		var link struct{ URL string }
		if err := json.Unmarshal(p.Body, &link); err != nil {
			t.Fatal(err)
		}
		token := link.URL[strings.LastIndex(link.URL, "/")+1:]
		srv.Do(t, "GET", "/api/v1/shared-findings/"+token, "", nil).Want(t, 404, nil)
	}
}

func TestRepublishFindingRequiresIndependentReview(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	f := tr.report(t, nil)
	id, token := publishFindingForLifecycle(t, tr, tr.account, f.ID)
	_, other := publishFindingForLifecycle(t, tr, tr.account, f.ID)
	path := findingsPath(tr.project) + "/" + f.ID + "/publication-draft"
	var draft struct {
		Revision string
		Reviewed bool
	}
	srv.Do(t, "GET", path+"?replaceId="+id, tr.account.AccessToken, nil).Want(t, 200, &draft)
	if draft.Reviewed || draft.Revision == "" {
		t.Fatal("replacement needs a fresh review")
	}
	srv.Do(t, "PUT", path, tr.account.AccessToken, map[string]any{"replaceId": id, "title": "Changed"}).Want(t, 200, &draft)
	body := map[string]any{"revision": draft.Revision, "replaceId": id}
	srv.Do(t, "POST", path+"/publish", tr.account.AccessToken, body).Want(t, 409, nil)
	srv.Do(t, "POST", path+"/review", tr.account.AccessToken, body).Want(t, 200, nil)
	var result struct{ URL string }
	srv.Do(t, "POST", path+"/publish", tr.account.AccessToken, body).Want(t, 200, &result)
	if !strings.HasSuffix(result.URL, "/"+token) {
		t.Fatal("URL changed")
	}
	srv.Do(t, "POST", path+"/publish", tr.account.AccessToken, body).Want(t, 409, nil)
	for key, title := range map[string]string{token: "Changed", other: "Reviewed finding"} {
		var report struct{ Title string }
		srv.Do(t, "GET", "/api/v1/shared-findings/"+key, "", nil).Want(t, 200, &report)
		if report.Title != title {
			t.Fatalf("wrong audience: %s", report.Title)
		}
	}
}

func TestShareScreenshot(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	env := tr.environment(t, "gallery")
	env.srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": sharingSettings{Enabled: true, QAEngineersMayPublish: true, AllowEvidence: true, AllowDownloads: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}}).Want(t, 200, nil)
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Set(0, 0, color.White)
	img.Set(1, 0, color.White)
	var original bytes.Buffer
	if err := png.Encode(&original, img); err != nil {
		t.Fatal(err)
	}
	store := stack.Artifacts(t)
	a := put(t, store, biz.NewArtifact{Kind: biz.ArtifactScreenshot, Name: "original.png", Owner: biz.ArtifactOwner{Type: biz.TestRunArtifacts, ID: run.ID}}, original.String())
	video := put(t, store, biz.NewArtifact{Kind: biz.ArtifactVideo, Name: "private.webm", Owner: a.Owner}, "0123456789")
	path := testRunsPath(env.project) + "/" + run.ID + "/publication-draft"
	var draft struct{ Revision string }
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Gallery"}).Want(t, 200, &draft)
	body := map[string]any{"revision": draft.Revision, "evidence": map[string]any{"confirmed": true, "pdf": true, "videos": []string{video.ID}, "reviewedVideos": []string{video.ID}, "downloads": true, "images": []any{map[string]any{"id": a.ID, "masks": []any{map[string]int{"width": 1, "height": 1}}}}}}
	env.srv.Do(t, "PUT", path, env.account.AccessToken, map[string]any{"title": "Gallery", "evidence": body["evidence"]}).Want(t, 200, &draft)
	var resumed struct {
		Reviewed bool
		Evidence struct {
			Confirmed bool
			Images    []struct{ Masks []struct{ Width int } }
		}
	}
	env.srv.Do(t, "GET", path, env.account.AccessToken, nil).Want(t, 200, &resumed)
	if resumed.Reviewed || resumed.Evidence.Confirmed || len(resumed.Evidence.Images) != 1 || len(resumed.Evidence.Images[0].Masks) != 1 || resumed.Evidence.Images[0].Masks[0].Width != 1 {
		t.Fatal("resumed draft must keep masks and require confirmation")
	}
	body["revision"] = draft.Revision
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, body).Want(t, 200, nil)
	body["expiryDays"] = 90
	var result struct{ URL string }
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, body).Want(t, 200, &result)
	url := "/api/v1/shared-reports/" + result.URL[strings.LastIndex(result.URL, "/")+1:]
	var report struct {
		Screenshots, Videos []string
		PDF                 string
	}
	env.srv.Do(t, "GET", url, "", nil).Want(t, 200, &report)
	if len(report.Screenshots) != 1 || report.Screenshots[0] == a.ID {
		t.Fatal("missing separate copy")
	}
	if len(report.Videos) != 1 || report.PDF == "" {
		t.Fatal("missing video or PDF")
	}
	pdf := env.srv.Do(t, "GET", url+"?pdf="+report.PDF, "", nil)
	pdf.Want(t, 200, nil)
	if !bytes.HasPrefix(pdf.Body, []byte("%PDF-")) {
		t.Fatal("invalid PDF")
	}
	env.srv.Do(t, "GET", url+"?video="+report.Videos[0]+"&download=true", "", nil).Want(t, 404, nil)
	clip := env.srv.Do(t, "GET", url+"?video="+report.Videos[0], "", nil)
	clip.Want(t, 200, nil)
	if string(clip.Body) != "0123456789" {
		t.Fatal("wrong recording")
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.srv.URL+url+"?video="+report.Videos[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Range", "bytes=2-5")
	partial, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := io.ReadAll(partial.Body)
	partial.Body.Close()
	if err != nil || partial.StatusCode != http.StatusPartialContent || string(chunk) != "2345" {
		t.Fatalf("wrong range %d %q %v", partial.StatusCode, chunk, err)
	}
	if err := store.Delete(t.Context(), a.ID); err != nil {
		t.Fatal(err)
	}
	env.srv.Do(t, "GET", url+"?image="+a.ID, "", nil).Want(t, 404, nil)
	for _, suffix := range []string{"", "&download=true"} {
		var file struct{ Content []byte }
		env.srv.Do(t, "GET", url+"?image="+report.Screenshots[0]+suffix, "", nil).Want(t, 200, &file)
		got, err := png.Decode(bytes.NewReader(file.Content))
		if err != nil || color.GrayModel.Convert(got.At(0, 0)) != (color.Gray{0}) || color.GrayModel.Convert(got.At(1, 0)) != (color.Gray{255}) {
			t.Fatalf("wrong redaction: %v", err)
		}
	}

	management := "/api/v1/projects/" + tr.project.ID + "/shared-reports"
	var items []struct {
		ID                       string
		ViewCount, DownloadCount json.Number
	}
	env.srv.Do(t, "GET", management, env.account.AccessToken, nil).Want(t, 200, &items)
	if len(items) != 1 || items[0].ViewCount.String() != "1" || items[0].DownloadCount.String() != "2" {
		t.Fatalf("unexpected activity %+v", items)
	}
	id := items[0].ID
	var update struct {
		Revision string
		Evidence struct {
			Images               []struct{ ID string }
			Downloads, Confirmed bool
		}
	}
	env.srv.Do(t, "GET", path+"?replaceId="+id, env.account.AccessToken, nil).Want(t, 200, &update)
	if len(update.Evidence.Images) != 1 || update.Evidence.Images[0].ID != a.ID || !update.Evidence.Downloads || update.Evidence.Confirmed {
		t.Fatalf("missing review selection: %+v", update)
	}
	if _, err := stack.OpenDB(t).ExecContext(t.Context(), "UPDATE share_links SET expires_at=now()-interval '1 day' WHERE snapshot_id=$1", id); err != nil {
		t.Fatal(err)
	}
	env.srv.Do(t, "PATCH", management+"/"+id, env.account.AccessToken, map[string]any{"expiryDays": 7}).Want(t, 409, nil)
	replacement := map[string]any{"replaceId": id, "revision": update.Revision}
	env.srv.Do(t, "POST", path+"/review", env.account.AccessToken, replacement).Want(t, 200, nil)
	replacement["renew"] = true
	replacement["expiryDays"] = 7
	env.srv.Do(t, "POST", path+"/publish", env.account.AccessToken, replacement).Want(t, 200, nil)
	env.srv.Do(t, "GET", url, "", nil).Want(t, 200, nil)
	env.srv.Do(t, "GET", url+"?image="+report.Screenshots[0], "", nil).Want(t, 404, nil)
	env.srv.Do(t, "GET", url+"?video="+report.Videos[0], "", nil).Want(t, 404, nil)
	env.srv.Do(t, "GET", url+"?pdf="+report.PDF, "", nil).Want(t, 404, nil)
	unavailable := &watchedBlobs{BlobStore: store.Blobs, failDelete: io.ErrUnexpectedEOF}
	store.Blobs = unavailable
	if _, err := store.DeleteExpired(t.Context()); err == nil {
		t.Fatal("expected storage outage during release")
	}
	env.srv.Do(t, "GET", url+"?image="+report.Screenshots[0], "", nil).Want(t, 404, nil)
	unavailable.failDelete = nil
	if n, err := store.DeleteExpired(t.Context()); err != nil || n < 2 {
		t.Fatalf("retry released %d items: %v", n, err)
	}
	env.srv.Do(t, "POST", management+"/"+items[0].ID+"/revoke", env.account.AccessToken, map[string]any{}).Want(t, 204, nil)
	env.srv.Do(t, "GET", url+"?image="+report.Screenshots[0], "", nil).Want(t, 404, nil)
	if _, err := store.Find(t.Context(), report.Screenshots[0]); err != biz.NotFound {
		t.Fatalf("copy retained after withdrawal: %v", err)
	}
}
