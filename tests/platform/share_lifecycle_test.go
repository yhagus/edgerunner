package platform_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

func raceShareRequests(publish, remove func() (support.Response, error)) (support.Response, support.Response, error) {
	start := make(chan struct{})
	var p, r support.Response
	var publishErr, removeErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		<-start
		p, publishErr = publish()
	})
	wg.Go(func() {
		<-start
		r, removeErr = remove()
	})
	close(start)
	wg.Wait()
	return p, r, errors.Join(publishErr, removeErr)
}

func TestShareRaceReportsRequestFailure(t *testing.T) {
	t.Parallel()
	srv := &support.Server{URL: "://invalid"}
	_, removed, err := raceShareRequests(func() (support.Response, error) {
		return srv.DoContext(t.Context(), "POST", "/publish", "", nil)
	}, func() (support.Response, error) {
		return support.Response{Status: 204}, nil
	})
	if err == nil || removed.Status != 204 {
		t.Fatalf("race returned %d, %v", removed.Status, err)
	}
}

type sharedSource struct {
	path, recipient, table string
}

func shareSource(t *testing.T, tr tracker, runID string, finding bool, artifacts ...string) sharedSource {
	t.Helper()
	if finding {
		f := tr.report(t, map[string]any{"testRunId": runID, "artifactIds": artifacts})
		return sharedSource{findingsPath(tr.project) + "/" + f.ID, "/api/v1/shared-findings/", "finding_share_links"}
	}
	return sharedSource{testRunsPath(tr.project) + "/" + runID, "/api/v1/shared-reports/", "share_links"}
}

type publishedLink struct{ ID, URL string }

func (s sharedSource) publish(t *testing.T, srv *support.Server, by support.Account, evidence any, password string) publishedLink {
	t.Helper()
	path := s.path + "/publication-draft"
	body := map[string]any{"title": "Reviewed report"}
	if evidence != nil {
		body["evidence"] = evidence
	}
	var draft struct{ Revision string }
	srv.Do(t, "PUT", path, by.AccessToken, body).Want(t, 200, &draft)
	delete(body, "title")
	body["revision"] = draft.Revision
	srv.Do(t, "POST", path+"/review", by.AccessToken, body).Want(t, 200, nil)
	body["expiryDays"], body["password"] = 7, password
	var link publishedLink
	srv.Do(t, "POST", path+"/publish", by.AccessToken, body).Want(t, 200, &link)
	if link.ID == "" || link.URL == "" {
		t.Fatal("missing publication ID or URL")
	}
	return link
}

func (s sharedSource) url(link publishedLink) string {
	return s.recipient + link.URL[strings.LastIndex(link.URL, "/")+1:]
}

func TestShareReplacementDuringWithdrawal(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"run", "finding"} {
		for _, action := range []string{"renew", "republish"} {
			for _, withdrawal := range []string{"membership", "source", "project"} {
				t.Run(kind+"/"+action+"/"+withdrawal, func(t *testing.T) {
					t.Parallel()
					checkShareWithdrawal(t, kind == "finding", action == "renew", withdrawal)
				})
			}
		}
	}
}

func checkShareWithdrawal(t *testing.T, finding, renew bool, withdrawal string) {
	t.Helper()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	projectPath := "/api/v1/projects/" + tr.project.ID
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	srv.Do(t, "PATCH", projectPath, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	member := tr.member(t, srv.NewAccount(t, biz.RoleQAEngineer))
	env := tr.environment(t, "withdrawal")
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	source := shareSource(t, tr, run.ID, finding)
	link := source.publish(t, srv, member, nil, "")
	srv.Do(t, "GET", source.url(link), "", nil).Want(t, 200, nil)
	other := tracker{srv: srv, account: tr.account, project: createProject(t, srv, tr.account, "unaffected")}
	srv.Do(t, "PATCH", "/api/v1/projects/"+other.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	_, otherToken := publishFindingForLifecycle(t, other, other.account, other.report(t, nil).ID)
	db := stack.OpenDB(t)
	store, err := data.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	if renew {
		if _, err := db.ExecContext(t.Context(), "UPDATE "+source.table+" SET expires_at=now()-interval '1 day' WHERE snapshot_id=$1", link.ID); err != nil {
			t.Fatal(err)
		}
		srv.Do(t, "GET", source.url(link), "", nil).Want(t, 404, nil)
	}
	path := source.path + "/publication-draft"
	var draft struct{ Revision string }
	srv.Do(t, "PUT", path, member.AccessToken, map[string]any{"replaceId": link.ID, "title": "Revised report"}).Want(t, 200, &draft)
	body := map[string]any{"revision": draft.Revision, "replaceId": link.ID}
	var review struct{ Reviewed bool }
	srv.Do(t, "POST", path+"/review", member.AccessToken, body).Want(t, 200, &review)
	if !review.Reviewed {
		t.Fatal("replacement was not reviewed")
	}
	body["renew"], body["expiryDays"] = renew, 7
	p, r, err := raceShareRequests(func() (support.Response, error) {
		return srv.DoContext(t.Context(), "POST", path+"/publish", member.AccessToken, body)
	}, func() (support.Response, error) {
		target := projectPath
		switch withdrawal {
		case "membership":
			target += "/members/" + member.ID
		case "source":
			if !finding {
				return support.Response{Status: 204}, store.DeleteTestRun(t.Context(), run.ID)
			}
			target = source.path
		}
		return srv.DoContext(t.Context(), "DELETE", target, tr.account.AccessToken, nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	r.Want(t, 204, nil)
	switch p.Status {
	case 200:
		var replaced publishedLink
		p.Want(t, 200, &replaced)
		if replaced != link {
			t.Fatal("replacement changed the audience URL or ID")
		}
	case 403:
		p.WantError(t, 403, "AUTH_FORBIDDEN")
	case 404:
		p.WantError(t, 404, "NOT_FOUND")
	case 409:
		p.WantError(t, 409, "PUBLICATION_DRAFT_CHANGED")
	default:
		t.Fatalf("unexpected publication result %d %s", p.Status, p.Body)
	}
	invalid := srv.Do(t, "GET", source.recipient+"invalid", "", nil)
	invalid.Want(t, 404, nil)
	check := func() {
		t.Helper()
		gone := srv.Do(t, "GET", source.url(link), "", nil)
		gone.Want(t, 404, nil)
		if !bytes.Equal(gone.Body, invalid.Body) {
			t.Error("withdrawn and invalid responses differ")
		}
		srv.Do(t, "GET", "/api/v1/shared-findings/"+otherToken, "", nil).Want(t, 200, nil)
	}
	check()
	if withdrawal == "membership" {
		tr.member(t, member)
		check()
		// An expired link could return 404 simply because the renewal lost
		// the race. It must also be impossible to extend it after reinvitation.
		change := projectPath + "/shared-reports/" + link.ID
		if finding {
			change = source.path + "/shared-reports/" + link.ID
		}
		srv.Do(t, "PATCH", change, member.AccessToken, map[string]any{"expiryDays": 7}).Want(t, 404, nil)
		check()
	}
}

// Use real, live links so a missing rollout check cannot hide behind an unknown token.
func TestProductionRejectsExistingShares(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	env := tr.environment(t, "rollout")
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	links := map[sharedSource]publishedLink{}
	for _, finding := range []bool{false, true} {
		source := shareSource(t, tr, run.ID, finding)
		link := source.publish(t, srv, tr.account, nil, "")
		srv.Do(t, "GET", source.url(link), "", nil).Want(t, 200, nil)
		links[source] = link
	}
	srv.Stop(t)
	maps.Copy(stack.Env, production)
	api := stack.Start(t, "api")
	owner := api.SignIn(t, biz.RoleQAEngineer)
	for source, link := range links {
		api.Do(t, "GET", source.url(link), "", nil).WantError(t, 404, "NOT_FOUND")
		path := source.path + "/publication-draft"
		var draft struct{ Revision string }
		api.Do(t, "GET", path, owner.AccessToken, nil).Want(t, 200, &draft)
		api.Do(t, "POST", path+"/publish", owner.AccessToken, map[string]any{"revision": draft.Revision, "expiryDays": 7}).WantError(t, 403, "AUTH_FORBIDDEN")
	}
}

func fetchShared(t *testing.T, srv *support.Server, path, password string, status int) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if password != "" {
		req.Header.Set("X-Share-Password", base64.StdEncoding.EncodeToString([]byte(password)))
	}
	if strings.Contains(path, "?video=") {
		req.Header.Set("Range", "bytes=2-5")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != status {
		t.Fatalf("recipient returned %d, %v, want %d", resp.StatusCode, err, status)
	}
	if status == 206 && string(body) != "2345" {
		t.Fatal("wrong video range")
	}
	if status == 200 && strings.Contains(path, "?pdf=") && !bytes.HasPrefix(body, []byte("%PDF-")) {
		t.Fatal("missing PDF")
	}
	if status == 200 && strings.Contains(path, "?image=") {
		var image struct{ Content []byte }
		if err := json.Unmarshal(body, &image); err != nil || !bytes.HasPrefix(image.Content, []byte("\x89PNG")) {
			t.Fatal("missing screenshot")
		}
	}
	return body
}

func TestProtectedGalleryLifecycle(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"run", "finding"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			checkProtectedGallery(t, kind == "finding")
		})
	}
}

func checkProtectedGallery(t *testing.T, finding bool) {
	t.Helper()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	projectPath := "/api/v1/projects/" + tr.project.ID
	settings := sharingSettings{Enabled: true, AllowDownloads: true, AllowEvidence: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	saveSettings := func() {
		t.Helper()
		srv.Do(t, "PATCH", projectPath, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	}
	saveSettings()
	env := tr.environment(t, "protected")
	run := env.launch(t, nil)
	env.awaitRun(t, run.ID, finished)
	store := stack.Artifacts(t)
	owner := biz.ArtifactOwner{Type: biz.TestRunArtifacts, ID: run.ID}
	shot := put(t, store, biz.NewArtifact{Kind: biz.ArtifactScreenshot, Name: "shot.png", Owner: owner}, string(whitePNG(t)))
	video := put(t, store, biz.NewArtifact{Kind: biz.ArtifactVideo, Name: "clip.webm", Owner: owner}, "0123456789")
	evidence := map[string]any{"confirmed": true, "pdf": true, "downloads": true, "videoDownloads": true,
		"images": []map[string]string{{"id": shot.ID}}, "videos": []string{video.ID}, "reviewedVideos": []string{video.ID}}
	source := shareSource(t, tr, run.ID, finding, shot.ID, video.ID)
	const first, second = "first gallery password", "second gallery password"
	link := source.publish(t, srv, tr.account, evidence, first)
	other := source.publish(t, srv, tr.account, evidence, "")
	url := source.url(link)
	type gallery struct {
		Screenshots, Videos []string
		PDF                 string
	}
	read := func(path, password string) gallery {
		t.Helper()
		var g gallery
		if err := json.Unmarshal(fetchShared(t, srv, path, password, 200), &g); err != nil || len(g.Screenshots) != 1 || len(g.Videos) != 1 || g.PDF == "" {
			t.Fatalf("incomplete gallery: %v", err)
		}
		return g
	}
	g := read(url, first)
	surviving := read(source.url(other), "")
	image, clip, pdf := "?image="+g.Screenshots[0], "?video="+g.Videos[0], "?pdf="+g.PDF
	paths := []string{image, clip, pdf, image + "&download=true", clip + "&download=true"}
	for _, suffix := range paths {
		fetchShared(t, srv, url+suffix, "", 401)
		fetchShared(t, srv, source.url(other)+suffix, "", 404)
	}
	management := projectPath + "/shared-reports/" + link.ID
	change := management
	if finding {
		change = source.path + "/shared-reports/" + link.ID
	}
	srv.Do(t, "PATCH", change, tr.account.AccessToken, map[string]any{"password": second}).Want(t, 200, nil)
	for _, suffix := range []string{image, clip, pdf} {
		fetchShared(t, srv, url+suffix, first, 401)
	}
	settings.AllowDownloads = false
	saveSettings()
	for _, suffix := range paths[2:] {
		fetchShared(t, srv, url+suffix, second, 404)
	}
	fetchShared(t, srv, url+image, second, 200)
	fetchShared(t, srv, url+clip, second, 206)
	settings.AllowEvidence = false
	saveSettings()
	for _, suffix := range []string{image, clip} {
		fetchShared(t, srv, url+suffix, second, 404)
	}
	settings.AllowDownloads, settings.AllowEvidence = true, true
	saveSettings()

	// Run normal retention while both independent publications are live.
	db := stack.OpenDB(t)
	if _, err := db.ExecContext(t.Context(), "UPDATE artifacts SET expires_at=now()-interval '1 day' WHERE id IN ($1,$2)", shot.ID, video.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.RetentionJob().Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkGone := func(a, b string) {
		t.Helper()
		var n int
		if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM artifacts WHERE id IN ($1,$2)", a, b).Scan(&n); err != nil || n != 0 {
			t.Fatalf("retained %d artifacts: %v", n, err)
		}
	}
	checkGone(shot.ID, video.ID)
	for _, suffix := range paths {
		status := 200
		if strings.HasPrefix(suffix, "?video=") {
			status = 206
		}
		fetchShared(t, srv, url+suffix, second, status)
	}

	srv.Do(t, "POST", management+"/revoke", tr.account.AccessToken, map[string]any{}).Want(t, 204, nil)
	blobs := &watchedBlobs{BlobStore: store.Blobs, failDelete: io.ErrUnexpectedEOF}
	store.Blobs = blobs
	if _, err := store.DeleteExpired(t.Context()); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("cleanup failure = %v", err)
	}
	for _, suffix := range paths {
		gone := fetchShared(t, srv, url+suffix, second, 404)
		invalid := fetchShared(t, srv, source.recipient+"invalid"+suffix, second, 404)
		if !bytes.Equal(gone, invalid) {
			t.Error("withdrawn evidence differs from invalid response")
		}
	}
	blobs.failDelete = nil
	if n, err := store.DeleteExpired(t.Context()); err != nil || n < 2 {
		t.Fatalf("cleanup retried %d: %v", n, err)
	}
	checkGone(g.Screenshots[0], g.Videos[0])
	fetchShared(t, srv, source.url(other)+"?image="+surviving.Screenshots[0], "", 200)
	fetchShared(t, srv, source.url(other)+"?video="+surviving.Videos[0], "", 206)
	fetchShared(t, srv, source.url(other)+"?pdf="+surviving.PDF, "", 200)
}
