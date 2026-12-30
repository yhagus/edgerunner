package platform_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"slices"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type editionMedia struct{ ID, EvidenceID, Kind string }

type editionContent struct {
	Type, Language, Title string
	Commentary            struct{ Summary string }
	Content               reportContent
}

type reportPreview struct {
	Content         editionContent
	Media           []editionMedia
	Version         int
	Digest          string
	MediaCandidates []struct {
		ID, EvidenceID, Kind string
		Available            bool
	}
	TextIssues            []textIssue
	UnavailableMedia      []editionMedia
	UnreviewedMediaIDs    []string `json:"unreviewedMediaIds"`
	PendingTranslationIDs []string `json:"pendingTranslationIds"`
	Ready                 bool
}

type textIssue struct {
	Section string
	Blocked bool
}

type reportEdition struct {
	ID, ReportID, Type, Reference, Title, Reason, IssuedAt string
	Number                                                 int
	IssuedBy                                               struct{ Name string }
	Content                                                *editionContent
	Media                                                  []editionMedia
}

// draftUnderTest is a report draft of a checkout.
type draftUnderTest struct {
	c    checkout
	path string
}

func (d draftUnderTest) preview() reportPreview {
	d.c.t.Helper()
	var p reportPreview
	d.c.srv.Do(d.c.t, "GET", d.path+"/preview", d.c.by.AccessToken, nil).Want(d.c.t, 200, &p)
	return p
}

// patch edits the draft in its current version.
func (d draftUnderTest) patch(fields map[string]any) support.Response {
	d.c.t.Helper()
	body := map[string]any{"version": d.preview().Version}
	for name, value := range fields {
		body[name] = value
	}
	return d.c.srv.Do(d.c.t, "PATCH", d.path, d.c.by.AccessToken, body)
}

func (d draftUnderTest) issue(p reportPreview, reason string, acknowledged ...string) support.Response {
	d.c.t.Helper()
	return d.c.srv.Do(d.c.t, "POST", d.path+"/editions", d.c.by.AccessToken, map[string]any{"version": p.Version,
		"digest": p.Digest, "reason": reason, "confirmed": true, "acknowledgedWarnings": acknowledged})
}

// issued issues what the preview shows, acknowledging its warnings.
func (d draftUnderTest) issued(reason string) reportEdition {
	d.c.t.Helper()
	p := d.preview()
	var warnings []string
	for _, issue := range p.TextIssues {
		warnings = append(warnings, issue.Section)
	}
	var e reportEdition
	d.issue(p, reason, warnings...).Want(d.c.t, 201, &e)
	return e
}

func newDraft(t *testing.T, c checkout, fields map[string]any) draftUnderTest {
	t.Helper()
	return draftUnderTest{c, reportPath(c.p, prepared(t, c, fields).ID)}
}

func editionPath(p project, id string) string {
	return "/api/v1/projects/" + p.ID + "/acceptance-report-editions/" + id
}

func whitePNG(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 8, 8))
	draw.Draw(picture, picture.Bounds(), image.White, image.Point{}, draw.Src)
	var out bytes.Buffer
	if err := png.Encode(&out, picture); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// wantRedacted checks that the media at path is black inside mask and white
// outside it.
func wantRedacted(t *testing.T, c checkout, path string, mask image.Rectangle) {
	t.Helper()
	var media struct {
		ContentType string
		Data        []byte
	}
	c.srv.Do(t, "GET", path, c.by.AccessToken, nil).Want(t, 200, &media)
	picture, err := png.Decode(bytes.NewReader(media.Data))
	if err != nil || media.ContentType != "image/png" {
		t.Fatalf("media = %q: %v", media.ContentType, err)
	}
	for x := range 8 {
		for y := range 8 {
			want := color.White
			if (image.Point{x, y}).In(mask) {
				want = color.Black
			}
			r, g, b, _ := picture.At(x, y).RGBA()
			wr, wg, wb, _ := want.RGBA()
			if r != wr || g != wg || b != wb {
				t.Fatalf("pixel %d,%d = %v %v %v, want %v", x, y, r, g, b, want)
			}
		}
	}
}

func TestIssuedEditionsKeepWhatWasReviewed(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "editions", true)
	original := whitePNG(t)
	shown := c.check(0, "met", map[string]any{"files": []map[string]any{{"name": "refund.png", "data": original}}})
	c.check(1, "met", nil)
	d := newDraft(t, c, map[string]any{"type": "acceptance"})
	d.patch(map[string]any{"evidence": map[string]any{"ids": []string{shown.ID}}}).Want(t, 200, nil)

	before := d.preview()
	if len(before.MediaCandidates) != 1 || len(before.Media) != 0 || !before.Ready || before.MediaCandidates[0].Kind != "screenshot" {
		t.Fatalf("preview = %+v", before)
	}
	file := before.MediaCandidates[0].ID
	selection := func(masks ...map[string]int) map[string]any {
		return map[string]any{"media": map[string]any{"items": []map[string]any{{"evidenceId": shown.ID, "id": file, "masks": masks}}}}
	}
	mask := map[string]int{"x": 1, "y": 1, "width": 3, "height": 2}
	d.patch(selection(map[string]int{"x": 6, "y": 6, "width": 3, "height": 3})).Want(t, 400, nil)
	d.patch(selection(mask)).Want(t, 200, nil)
	unreviewed := d.preview()
	if unreviewed.Ready || !slices.Equal(unreviewed.UnreviewedMediaIDs, []string{file}) {
		t.Fatalf("unreviewed = %+v", unreviewed)
	}
	wantFieldError(t, d.issue(unreviewed, "First issue"), "media")
	d.patch(map[string]any{"reviewedMediaIds": []string{file}}).Want(t, 200, nil)
	wantRedacted(t, c, d.path+"/media/"+file, image.Rect(1, 1, 4, 3))

	// Another mask needs another review.
	d.patch(selection(map[string]int{"x": 0, "y": 0, "width": 4, "height": 4})).Want(t, 200, nil)
	if p := d.preview(); p.Ready {
		t.Fatalf("after a new mask = %+v", p)
	}
	d.patch(selection(mask)).Want(t, 200, nil)
	d.patch(map[string]any{"reviewedMediaIds": []string{file}}).Want(t, 200, nil)

	// An approval of content that was edited since is stale.
	stale := d.preview()
	d.patch(map[string]any{"commentary": map[string]any{"summary": "Refunds work"}}).Want(t, 200, nil)
	d.issue(stale, "First issue").WantError(t, 409, "ACCEPTANCE_REPORT_CHANGED")
	stale.Version = d.preview().Version
	d.issue(stale, "First issue").WantError(t, 409, "ACCEPTANCE_REPORT_CHANGED")

	var completed json.RawMessage
	srv.Do(t, "POST", c.path("/complete"), qa.AccessToken,
		map[string]any{"agreementRevision": c.review.AgreementRevision}).Want(t, 200, nil)
	srv.Do(t, "GET", c.path("/summary"), qa.AccessToken, nil).Want(t, 200, &completed)

	first := d.issued("First issue")
	if first.Number != 1 || first.Reference != "AR-0001" || first.IssuedBy.Name == "" || first.IssuedAt == "" ||
		first.Reason != "First issue" || first.Content.Commentary.Summary != "Refunds work" || len(first.Media) != 1 {
		t.Fatalf("first = %+v %+v", first, first.Content)
	}
	d.issue(d.preview(), "Again").WantError(t, 409, "ACCEPTANCE_REPORT_ISSUED")

	// A correction from another draft is the next revision of the same
	// reference.
	corrected := newDraft(t, c, map[string]any{"type": "acceptance"})
	corrected.patch(map[string]any{"commentary": map[string]any{"summary": "Refunds work for cards only"}}).Want(t, 200, nil)
	second := corrected.issued("Cash refunds are excluded")
	if second.Number != 2 || second.Reference != first.Reference || len(second.Media) != 0 {
		t.Fatalf("second = %+v", second)
	}
	progress := newDraft(t, c, map[string]any{"type": "progress"}).issued("Weekly update")
	if progress.Number != 1 || progress.Reference != "" {
		t.Errorf("progress = %+v", progress)
	}

	var kept reportEdition
	srv.Do(t, "GET", editionPath(c.p, first.ID), qa.AccessToken, nil).Want(t, 200, &kept)
	if kept.Content.Commentary.Summary != "Refunds work" || kept.Number != 1 || len(kept.Content.Content.Evidence) != 1 {
		t.Errorf("first after the correction = %+v %+v", kept, kept.Content)
	}
	wantRedacted(t, c, editionPath(c.p, first.ID)+"/media/"+file, image.Rect(1, 1, 4, 3))
	var after json.RawMessage
	srv.Do(t, "GET", c.path("/summary"), qa.AccessToken, nil).Want(t, 200, &after)
	if !bytes.Equal(completed, after) {
		t.Errorf("the completed review changed:\n%s\n%s", completed, after)
	}
	var list struct {
		Items []reportEdition
		Total int
	}
	srv.Do(t, "GET", "/api/v1/projects/"+c.p.ID+"/acceptance-report-editions?reviewId="+c.review.ID, qa.AccessToken, nil).
		Want(t, 200, &list)
	if list.Total != 3 || list.Items[2].ID != first.ID || list.Items[0].Content != nil {
		t.Errorf("list = %+v", list)
	}

	// Readers compare editions; they issue none, and outsiders see none.
	viewer := srv.SignIn(t, biz.RoleViewer)
	srv.Do(t, "GET", editionPath(c.p, first.ID), viewer.AccessToken, nil).Want(t, 404, nil)
	srv.Do(t, "POST", membersPath(c.p.ID), qa.AccessToken, map[string]any{"userId": viewer.ID}).Want(t, 201, nil)
	srv.Do(t, "GET", editionPath(c.p, first.ID), viewer.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "POST", d.path+"/editions", viewer.AccessToken, map[string]any{"version": 1, "digest": before.Digest,
		"reason": "x", "confirmed": true}).Want(t, 403, nil)
	srv.Do(t, "GET", editionPath(c.p, first.ID), "", nil).Want(t, 401, nil)
}

// draftWithRunScreenshot is a draft that shows a screenshot of a Test Run.
func draftWithRunScreenshot(t *testing.T) (*support.Stack, checkout, draftUnderTest, biz.Artifact) {
	t.Helper()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	dev := tr.environment(t, "dev")
	dev.createSecret(t, "PIN", "zq7!pin").Want(t, 201, nil)
	stack.ScriptRunner(t, fake.Script{Playwright: []fake.Step{writeStep("report.json", "{}")}})
	run := dev.awaitRun(t, dev.launch(t, nil).ID, finished)
	// The fake runner writes text only, so the screenshot is stored directly.
	shot, err := stack.Artifacts(t).Put(t.Context(), biz.NewArtifact{Kind: biz.ArtifactScreenshot, Name: "shot.png",
		Owner: biz.ArtifactOwner{Type: biz.TestRunArtifacts, ID: run.ID}}, bytes.NewReader(whitePNG(t)))
	if err != nil {
		t.Fatal(err)
	}
	area := createArea(t, srv, tr.account, tr.project, "Payments")
	q := createRequirement(t, srv, tr.account, tr.project, requirementInput(area.ID, map[string]any{"criteria": []acceptanceCriterion{
		{Text: "The customer is refunded in full", Mandatory: true},
	}}))
	draft := createReview(t, srv, tr.account, tr.project, map[string]any{"requirementIds": []string{q.ID}})
	c := checkout{t, srv, tr.account, tr.project, confirmReview(t, srv, tr.account, tr.project, draft)}
	cited := c.check(0, "met", map[string]any{"artifactIds": []string{shot.ID}})
	d := newDraft(t, c, map[string]any{"type": "acceptance"})
	d.patch(map[string]any{"evidence": map[string]any{"ids": []string{cited.ID}},
		"media":            map[string]any{"items": []map[string]any{{"evidenceId": cited.ID, "id": shot.ID}}},
		"reviewedMediaIds": []string{shot.ID}}).Want(t, 200, nil)

	return stack, c, d, shot
}

func TestSecretsAndUnavailableEvidenceKeepAnEditionFromBeingIssued(t *testing.T) {
	t.Parallel()
	stack, _, d, shot := draftWithRunScreenshot(t)
	d.patch(map[string]any{"commentary": map[string]any{"summary": "Sign in with zq7!pin"}}).Want(t, 200, nil)
	blocked := d.preview()
	if blocked.Ready || !slices.Equal(blocked.TextIssues, []textIssue{{"commentary.summary", true}}) {
		t.Fatalf("secret = %+v", blocked)
	}
	wantFieldError(t, d.issue(blocked, "First issue", "commentary.summary"), "text")
	d.patch(map[string]any{"commentary": map[string]any{"summary": "Ask dana@example.com"}}).Want(t, 200, nil)
	warned := d.preview()
	if !warned.Ready || !slices.Equal(warned.TextIssues, []textIssue{{"commentary.summary", false}}) {
		t.Fatalf("warning = %+v", warned)
	}
	wantFieldError(t, d.issue(warned, "First issue"), "acknowledgedWarnings")

	if err := stack.Artifacts(t).Delete(t.Context(), shot.ID); err != nil {
		t.Fatal(err)
	}
	gone := d.preview()
	if gone.Ready || len(gone.UnavailableMedia) != 1 || gone.UnavailableMedia[0].ID != shot.ID {
		t.Fatalf("expired = %+v", gone)
	}
	wantFieldError(t, d.issue(gone, "First issue", "commentary.summary"), "media")
	d.patch(map[string]any{"media": map[string]any{}}).Want(t, 200, nil)
	if e := d.issued("Without the expired screenshot"); len(e.Media) != 0 {
		t.Errorf("edition = %+v", e)
	}
}

func TestIssuingMediaOfTestRunsNeedsTheirPermission(t *testing.T) {
	t.Parallel()
	_, c, d, _ := draftWithRunScreenshot(t)
	admin := c.srv.SignIn(t, biz.RoleAdmin)
	preview := d.preview()
	grant := func(permissions []string) {
		t.Helper()
		c.srv.Do(t, "PATCH", "/api/v1/roles/"+roleIDs(t, c.srv, admin)["qa_engineer"], admin.AccessToken,
			map[string]any{"name": "qa_engineer", "description": "QA", "permissions": permissions}).Want(t, 200, nil)
	}
	grant([]string{"projects:read", "user_acceptance:read", "user_acceptance:create", "user_acceptance:update"})
	d.issue(preview, "First issue").WantError(t, 403, "AUTH_FORBIDDEN")
}

func TestEditedTranslationsNeedANewApproval(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, qa, "translated", true)
	c.check(0, "met", nil)
	d := newDraft(t, c, map[string]any{"type": "progress", "language": "id"})
	title := d.preview().Content.Title
	edit := func(text string) {
		t.Helper()
		d.patch(map[string]any{"translations": map[string]any{"language": "id",
			"edits": []map[string]any{{"id": biz.TranslationID(title), "text": text}}}}).Want(t, 200, nil)
	}
	edit("Minggu 9")
	approved := d.preview()
	edit("Minggu 10")
	approved.Version = d.preview().Version
	d.issue(approved, "Weekly").WantError(t, 409, "ACCEPTANCE_REPORT_CHANGED")
	if e := d.issued("Weekly"); e.Content.Title != "Minggu 10" || e.Content.Language != "id" {
		t.Errorf("edition = %+v", e.Content)
	}
}
