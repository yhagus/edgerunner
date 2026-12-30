package platform_test

import (
	"crypto/rand"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/fake"
	"edgerunner/tests/support"
)

type translatedReport struct {
	report
	Language, LocalizedTitle string
	LocalizedCommentary      struct{ Summary string }
	Translations             []reportTranslation
	Publication              struct {
		Ready                 bool
		PendingTranslationIDs []string `json:"pendingTranslationIds"`
		Untranslated          int
	}
}

type reportTranslation struct {
	ID, Source, Text, Origin string
	ReviewRequired           bool
	ReviewedBy               *struct{ Name string }
}

// translation is the entry of a source text.
func (r translatedReport) translation(t *testing.T, source string) reportTranslation {
	t.Helper()
	i := slices.IndexFunc(r.Translations, func(x reportTranslation) bool { return x.Source == source })
	if i < 0 {
		t.Fatalf("no translation of %q in %+v", source, r.Translations)
	}
	return r.Translations[i]
}

func TestReportLanguageLocalizesTextsWithoutChangingTheRecord(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "languages")
	l := agreedLedger(t, srv, owner, p, 1, signOffRequirements(t, srv, owner, p))
	c := l.checkout
	l.deliver(0, 2)
	l.confirmAll(0, 2, "met")

	var draft translatedReport
	prepare(t, c, map[string]any{"type": "progress", "language": "id"}).Want(t, 201, &draft)
	if draft.Language != "id" || !strings.Contains(draft.Title, "Laporan Kemajuan") || !draft.Publication.Ready ||
		draft.Publication.Untranslated == 0 {
		t.Fatalf("draft = %+v", draft)
	}
	if res := prepare(t, c, map[string]any{"type": "progress", "language": "fr"}); res.Status != 400 {
		t.Errorf("fr: %d %s", res.Status, res.Body)
	}

	path := reportPath(p, draft.ID)
	get := func(query string) translatedReport {
		t.Helper()
		var r translatedReport
		srv.Do(t, "GET", path+query, owner.AccessToken, nil).Want(t, 200, &r)
		return r
	}
	patch := func(body map[string]any) translatedReport {
		t.Helper()
		var r translatedReport
		srv.Do(t, "PATCH", path, owner.AccessToken, body).Want(t, 200, &r)
		return r
	}
	detailed := "?template=detailed_verification"
	before := get(detailed)
	source := before.Content.Requirements[0]
	title := before.translation(t, before.Title)
	edited := patch(map[string]any{"version": 1, "commentary": map[string]any{"summary": "All is met"},
		"translations": map[string]any{"language": "id", "edits": []map[string]any{{"id": title.ID, "text": "Minggu 9"}}}})
	if edited.LocalizedTitle != "Minggu 9" || edited.Title != draft.Title || edited.LocalizedCommentary.Summary != "All is met" ||
		edited.translation(t, draft.Title).Origin != "human" || !edited.Publication.Ready {
		t.Fatalf("edited = %+v", edited)
	}

	after := get(detailed + "&language=en")
	if after.Language != "en" || after.LocalizedTitle != "Checkout — Progress Report" || after.translation(t, draft.Title).Text != "" ||
		after.Content.Overall.figures() != before.Content.Overall.figures() ||
		after.Content.Requirements[0].Reference != source.Reference || after.Content.Requirements[0].Outcome != source.Outcome {
		t.Errorf("after = %+v %+v", after, after.Content)
	}

	for name, translations := range map[string]map[string]any{
		"an unknown text":         {"language": "id", "edits": []map[string]any{{"id": "nothing", "text": "x"}}},
		"a review of nothing":     {"language": "en", "reviewedIds": []string{title.ID}},
		"an unsupported language": {"language": "fr"},
		"a translation too long":  {"language": "id", "edits": []map[string]any{{"id": title.ID, "text": strings.Repeat("a", 8001)}}},
	} {
		res := srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"version": 2, "translations": translations})
		if res.Status != 400 {
			t.Errorf("%s: %d %s", name, res.Status, res.Body)
		}
	}
	switched := patch(map[string]any{"version": 2, "language": "en"})
	if switched.Language != "en" || switched.LocalizedTitle != "Checkout — Progress Report" {
		t.Errorf("switched = %+v", switched)
	}
}

func TestMachineTranslationsNeedAReviewOfTheirCurrentText(t *testing.T) {
	t.Parallel()
	a := newAssistance(t)
	c := checkout{t, a.srv, a.account, a.project, a.review}
	draft := prepared(t, c, map[string]any{"type": "progress", "template": "detailed_verification", "language": "id"})
	thread := a.thread(t)
	a.selectFocus(t, thread.ID, nil)
	path := reportPath(a.project, draft.ID)
	get := func() translatedReport {
		t.Helper()
		var r translatedReport
		a.srv.Do(t, "GET", path, a.account.AccessToken, nil).Want(t, 200, &r)
		return r
	}
	patch := func(body map[string]any) support.Response {
		t.Helper()
		return a.srv.Do(t, "PATCH", path, a.account.AccessToken, body)
	}
	call := func(name string, input map[string]any) string {
		t.Helper()
		prompt := "Translate " + rand.Text()
		a.stack.ScriptRunner(t, fake.Script{Match: prompt, Turn: []fake.Step{platformTool(name, input)}})
		turn := a.ask(t, thread.ID, a.account, prompt)
		if turn.Status != "completed" || len(turn.Items) != 1 || turn.Items[0].Tool.Status != "succeeded" {
			t.Fatalf("turn = %+v", turn)
		}
		return turn.Items[0].Tool.Output
	}

	var texts struct {
		Texts []struct{ ID, Source string }
	}
	if output := call("get_report_texts", map[string]any{"reportId": draft.ID, "language": "id"}); json.Unmarshal([]byte(output), &texts) != nil ||
		len(texts.Texts) == 0 {
		t.Fatalf("texts = %s", output)
	}
	first := texts.Texts[0]
	suggest := func(text string) {
		t.Helper()
		call("suggest_report_translations", map[string]any{"reportId": draft.ID, "language": "id",
			"translations": []map[string]any{{"id": first.ID, "text": text}}})
	}
	suggest("Terjemahan mesin")
	got := get()
	entry := got.translation(t, first.Source)
	if entry.Origin != "machine" || !entry.ReviewRequired || got.Publication.Ready ||
		!slices.Equal(got.Publication.PendingTranslationIDs, []string{first.ID}) || got.Version != 2 ||
		got.Content.Overall.figures() != draft.Content.Overall.figures() {
		t.Fatalf("suggested = %+v", got)
	}
	review := map[string]any{"language": "id", "reviewedIds": []string{first.ID}}
	// A review of the draft as it was before the translation cannot pass.
	patch(map[string]any{"version": 1, "translations": review}).WantError(t, 409, "ACCEPTANCE_REPORT_CHANGED")

	// Draft edits and corrections leave the review to be done.
	patch(map[string]any{"version": 2, "commentary": map[string]any{"risks": "None"}}).Want(t, 200, nil)
	patch(map[string]any{"version": 3, "translations": map[string]any{"language": "id",
		"edits": []map[string]any{{"id": first.ID, "text": "Terjemahan yang diperbaiki"}}}}).Want(t, 200, nil)
	if got := get(); got.Publication.Ready || got.translation(t, first.Source).Origin != "machine" {
		t.Fatalf("corrected = %+v", got)
	}
	patch(map[string]any{"version": 4, "translations": review}).Want(t, 200, nil)
	got = get()
	if entry := got.translation(t, first.Source); !got.Publication.Ready || entry.ReviewRequired || entry.ReviewedBy == nil {
		t.Fatalf("reviewed = %+v", got)
	}
	// The agent cannot change what was reviewed.
	suggest("Terjemahan lain")
	if got := get(); got.translation(t, first.Source).Text != "Terjemahan yang diperbaiki" || !got.Publication.Ready || got.Version != 5 {
		t.Errorf("after the agent = %+v", got)
	}
	// Changing reviewed text asks for a new review.
	patch(map[string]any{"version": 5, "translations": map[string]any{"language": "id",
		"edits": []map[string]any{{"id": first.ID, "text": "Teks baru"}}}}).Want(t, 200, nil)
	if got := get(); got.Publication.Ready || !got.translation(t, first.Source).ReviewRequired {
		t.Errorf("changed = %+v", got)
	}
}

func TestDefaultTitleFollowsTheViewedLanguage(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	c := newCheckout(t, srv, owner, "default-title", true)
	var draft translatedReport
	prepare(t, c, map[string]any{"type": "progress", "language": "id"}).Want(t, 201, &draft)

	var english translatedReport
	srv.Do(t, "GET", reportPath(c.p, draft.ID)+"?language=en", owner.AccessToken, nil).Want(t, 200, &english)
	if english.LocalizedTitle != "Checkout — Progress Report" || english.Publication.Untranslated != 0 {
		t.Errorf("english = %q, %d untranslated", english.LocalizedTitle, english.Publication.Untranslated)
	}
	if draft.LocalizedTitle != "Checkout — Laporan Kemajuan" {
		t.Errorf("indonesian = %q", draft.LocalizedTitle)
	}
}
