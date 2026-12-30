package platform_test

import (
	"reflect"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// acceptanceReview is an Acceptance Review as the API returns it.
type acceptanceReview struct {
	ID, ProjectID, Name, ReleaseVersion, Phase, DeliverySequence, Status string
	DeliveryOrder, DraftVersion, AgreementRevision                       int
	Scope                                                                acceptanceScope
	OriginalAgreement                                                    *acceptanceAgreement
}

type acceptanceScope struct {
	Requirements []scopeRequirement
	Exclusions   []scopeExclusion
}

type scopeRequirement struct {
	RequirementID, BusinessAreaID, BusinessAreaName string
	Reference, Title, Description, Priority         string
	Criteria                                        []acceptanceCriterion
	Source, Basis                                   string
}

type scopeExclusion struct{ RequirementID, Reference, Description string }

type acceptanceAgreement struct {
	Revision    int
	Scope       acceptanceScope
	ConfirmedBy struct{ ID, Name string }
	ConfirmedAt string
}

func reviewsPath(p project) string { return "/api/v1/projects/" + p.ID + "/acceptance-reviews" }

func reviewPath(p project, r acceptanceReview) string { return reviewsPath(p) + "/" + r.ID }

func createReview(t *testing.T, srv *support.Server, by support.Account, p project, fields map[string]any) acceptanceReview {
	t.Helper()
	input := map[string]any{"name": "Checkout", "deliveryOrder": 1}
	for name, value := range fields {
		input[name] = value
	}
	var r acceptanceReview
	srv.Do(t, "POST", reviewsPath(p), by.AccessToken, input).Want(t, 201, &r)
	return r
}

func readReview(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview) acceptanceReview {
	t.Helper()
	var read acceptanceReview
	srv.Do(t, "GET", reviewPath(p, r), by.AccessToken, nil).Want(t, 200, &read)
	return read
}

func confirmReview(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview) acceptanceReview {
	t.Helper()
	var confirmed acceptanceReview
	srv.Do(t, "POST", reviewPath(p, r)+"/confirm", by.AccessToken, map[string]any{"draftVersion": r.DraftVersion}).Want(t, 200, &confirmed)
	return confirmed
}

// libraryRequirement adds a requirement with one mandatory and one optional
// criterion to a new Business Area of p.
func libraryRequirement(t *testing.T, srv *support.Server, by support.Account, p project, reference string) businessRequirement {
	t.Helper()
	area := createArea(t, srv, by, p, "Area of "+reference)
	return createRequirement(t, srv, by, p, requirementInput(area.ID, map[string]any{"reference": reference, "criteria": []acceptanceCriterion{
		{Text: "The customer is refunded in full", Mandatory: true}, {Text: "A receipt is emailed"},
	}}))
}

func TestConfirmedAgreementIgnoresLaterLibraryEdits(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "agreement")
	first, second := libraryRequirement(t, srv, qa, p, "PAY-001"), libraryRequirement(t, srv, qa, p, "PAY-002")

	draft := createReview(t, srv, qa, p, map[string]any{"releaseVersion": "2.4", "requirementIds": []string{second.ID, first.ID}})
	if draft.Status != "draft" || draft.ReleaseVersion != "2.4" || draft.Phase != "" || draft.DeliveryOrder != 1 ||
		draft.OriginalAgreement != nil || len(draft.Scope.Requirements) != 2 {
		t.Fatalf("draft = %+v", draft)
	}
	got := draft.Scope.Requirements[0]
	want := scopeRequirement{RequirementID: second.ID, BusinessAreaID: second.BusinessAreaID, BusinessAreaName: second.BusinessAreaName,
		Reference: "PAY-002", Title: second.Title, Priority: second.Priority, Criteria: second.Criteria}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("copied requirement = %+v, want %+v", got, want)
	}

	confirmed := confirmReview(t, srv, qa, p, draft)
	agreement := confirmed.OriginalAgreement
	if confirmed.Status != "confirmed" || agreement == nil || agreement.Revision != 1 || agreement.ConfirmedBy.Name == "" ||
		agreement.ConfirmedAt == "" || !reflect.DeepEqual(agreement.Scope, draft.Scope) {
		t.Fatalf("confirmed = %+v", confirmed)
	}

	srv.Do(t, "PATCH", requirementsPath(p)+"/"+second.ID, qa.AccessToken, map[string]any{
		"title": "Changed later", "criteria": []acceptanceCriterion{},
	}).Want(t, 200, nil)
	if reopened := readReview(t, srv, qa, p, draft); !reflect.DeepEqual(reopened, confirmed) {
		t.Errorf("reopened = %+v, want %+v", reopened, confirmed)
	}
}

func updateReview(t *testing.T, srv *support.Server, by support.Account, p project, r acceptanceReview, fields map[string]any) support.Response {
	t.Helper()
	input := map[string]any{"draftVersion": r.DraftVersion}
	for name, value := range fields {
		input[name] = value
	}
	return srv.Do(t, "PATCH", reviewPath(p, r), by.AccessToken, input)
}

// edit is what a client sends to keep q in a draft.
func edit(q scopeRequirement) map[string]any {
	return map[string]any{"requirementId": q.RequirementID, "title": q.Title, "description": q.Description,
		"priority": q.Priority, "criteria": q.Criteria}
}

func references(s acceptanceScope) (included, excluded []string) {
	for _, q := range s.Requirements {
		included = append(included, q.Reference)
	}
	for _, e := range s.Exclusions {
		excluded = append(excluded, e.Reference)
	}
	return included, excluded
}

func TestSecondReviewEditsItsOwnCopyOfTheFirst(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "copies")
	pay, ship, gift := libraryRequirement(t, srv, qa, p, "PAY-001"), libraryRequirement(t, srv, qa, p, "SHIP-001"), libraryRequirement(t, srv, qa, p, "GIFT-001")

	first := createReview(t, srv, qa, p, map[string]any{"requirementIds": []string{pay.ID, ship.ID}})
	var excluded acceptanceReview
	updateReview(t, srv, qa, p, first, map[string]any{"exclusions": []map[string]string{
		{"requirementId": gift.ID, "description": "Gift cards come later"}, {"description": "No performance testing"},
	}}).Want(t, 200, &excluded)
	if got := excluded.Scope.Exclusions; len(got) != 2 || got[0] != (scopeExclusion{gift.ID, "GIFT-001", "Gift cards come later"}) ||
		got[1] != (scopeExclusion{Description: "No performance testing"}) {
		t.Fatalf("exclusions = %+v", got)
	}
	// A change that starts from an outdated draft is rejected, also confirmation.
	updateReview(t, srv, qa, p, first, map[string]any{"name": "Stale"}).WantError(t, 409, "ACCEPTANCE_REVIEW_CHANGED")
	srv.Do(t, "POST", reviewPath(p, first)+"/confirm", qa.AccessToken, map[string]any{"draftVersion": first.DraftVersion}).
		WantError(t, 409, "ACCEPTANCE_REVIEW_CHANGED")
	first = confirmReview(t, srv, qa, p, excluded)

	second := createReview(t, srv, qa, p, map[string]any{"name": "Checkout 2", "phase": "Phase 2", "deliveryOrder": 2, "sourceReviewId": first.ID})
	if second.Status != "draft" || second.OriginalAgreement != nil || !reflect.DeepEqual(second.Scope, first.Scope) {
		t.Fatalf("second = %+v, want a draft with the scope of %+v", second, first)
	}
	changed := second.Scope.Requirements[0]
	changed.Title, changed.Priority = "Cancel within an hour", "important"
	changed.Criteria = []acceptanceCriterion{changed.Criteria[0], {Text: "Stock is released", Mandatory: true}}
	changed.Criteria[0].Text = "The customer is refunded within a day"
	var edited acceptanceReview
	updateReview(t, srv, qa, p, second, map[string]any{"requirements": []any{edit(changed)}, "deliverySequence": "US"}).Want(t, 200, &edited)
	got := edited.Scope.Requirements
	if len(got) != 1 || got[0].Reference != "PAY-001" || got[0].Title != changed.Title || got[0].Priority != "important" ||
		got[0].Criteria[0] != changed.Criteria[0] || got[0].Criteria[1].ID == "" || edited.DeliverySequence != "US" || edited.DeliveryOrder != 2 ||
		!reflect.DeepEqual(edited.Scope.Exclusions, second.Scope.Exclusions) {
		t.Fatalf("edited = %+v", edited)
	}
	// Editing cannot add, repeat or borrow a requirement or criterion, nor
	// change a reference.
	borrowed := edit(got[0])
	borrowed["criteria"] = ship.Criteria
	added := edit(got[0])
	added["requirementId"] = ship.ID
	rewritten := edit(got[0])
	rewritten["reference"] = "HIJACK"
	for _, requirements := range [][]any{{added}, {edit(got[0]), edit(got[0])}, {borrowed}} {
		updateReview(t, srv, qa, p, edited, map[string]any{"requirements": requirements}).WantError(t, 400, "VALIDATION_FAILED")
	}
	updateReview(t, srv, qa, p, edited, map[string]any{"requirements": []any{rewritten}}).WantError(t, 400, "BAD_REQUEST")
	// Nor is a requirement both in scope and excluded.
	updateReview(t, srv, qa, p, edited, map[string]any{"exclusions": []map[string]string{{"requirementId": pay.ID, "description": "No"}}}).
		WantError(t, 400, "VALIDATION_FAILED")

	// Adding from the first review keeps the edited wording and brings the rest.
	var refilled acceptanceReview
	srv.Do(t, "POST", reviewPath(p, edited)+"/requirements", qa.AccessToken,
		map[string]any{"draftVersion": edited.DraftVersion, "sourceReviewId": first.ID}).Want(t, 200, &refilled)
	included, left := references(refilled.Scope)
	if !reflect.DeepEqual(included, []string{"PAY-001", "SHIP-001"}) || !reflect.DeepEqual(left, []string{"GIFT-001", ""}) ||
		refilled.Scope.Requirements[0].Title != changed.Title {
		t.Errorf("refilled = %+v", refilled.Scope)
	}

	if reopened := readReview(t, srv, qa, p, first); !reflect.DeepEqual(reopened, first) {
		t.Errorf("first = %+v, want it unchanged: %+v", reopened, first)
	}
	// Confirmed content is no draft, whatever version the client names.
	updateReview(t, srv, qa, p, first, map[string]any{"name": "Rewritten"}).WantError(t, 409, "ACCEPTANCE_REVIEW_CONFIRMED")
	for _, action := range []string{"/requirements", "/confirm"} {
		body := map[string]any{"draftVersion": first.DraftVersion}
		if action == "/requirements" {
			body["requirementIds"] = []string{gift.ID}
		}
		srv.Do(t, "POST", reviewPath(p, first)+action, qa.AccessToken, body).WantError(t, 409, "ACCEPTANCE_REVIEW_CONFIRMED")
	}

	var list struct {
		Items []struct {
			ID, Status, Phase, DeliverySequence string
			DeliveryOrder, RequirementCount     int
			ConfirmedAt                         *string
		}
		Total int
	}
	srv.Do(t, "GET", reviewsPath(p), qa.AccessToken, nil).Want(t, 200, &list)
	if list.Total != 2 || len(list.Items) != 2 || list.Items[0].ID != first.ID || list.Items[0].Status != "confirmed" ||
		list.Items[0].RequirementCount != 2 || list.Items[0].ConfirmedAt == nil || list.Items[1].ID != second.ID ||
		list.Items[1].Status != "draft" || list.Items[1].DeliverySequence != "US" || list.Items[1].ConfirmedAt != nil {
		t.Errorf("list = %+v", list)
	}
}

func TestAcceptanceReviewsFollowProjectAccess(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	viewer, outsider := srv.NewAccount(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	p, own := createProject(t, srv, owner, "private-reviews"), createProject(t, srv, outsider, "own-reviews")
	srv.Share(t, p.ID, viewer)
	theirs := libraryRequirement(t, srv, owner, p, "PAY-001")
	review := createReview(t, srv, owner, p, map[string]any{"requirementIds": []string{theirs.ID}})
	mine := createReview(t, srv, outsider, own, nil)

	readReview(t, srv, viewer, p, review)
	srv.Do(t, "POST", reviewsPath(p), viewer.AccessToken, map[string]any{"name": "x", "deliveryOrder": 1}).WantError(t, 403, "AUTH_FORBIDDEN")
	updateReview(t, srv, viewer, p, review, map[string]any{"name": "x"}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "GET", reviewPath(p, review), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "GET", reviewsPath(p), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// The IDs of another Project's records give no way in through one's own.
	srv.Do(t, "GET", reviewPath(own, review), outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	updateReview(t, srv, outsider, own, review, map[string]any{"name": "Mine"}).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", reviewPath(own, review)+"/confirm", outsider.AccessToken, map[string]any{"draftVersion": 1}).WantError(t, 404, "NOT_FOUND")
	for _, selection := range []map[string]any{
		{"requirementIds": []string{theirs.ID}},
		{"sourceReviewId": review.ID},
	} {
		selection["name"], selection["deliveryOrder"] = "Borrowed", 1
		srv.Do(t, "POST", reviewsPath(own), outsider.AccessToken, selection).WantError(t, 400, "VALIDATION_FAILED")
		selection["draftVersion"] = mine.DraftVersion
		delete(selection, "name")
		delete(selection, "deliveryOrder")
		srv.Do(t, "POST", reviewPath(own, mine)+"/requirements", outsider.AccessToken, selection).WantError(t, 400, "VALIDATION_FAILED")
	}
	updateReview(t, srv, outsider, own, mine, map[string]any{"exclusions": []map[string]string{{"requirementId": theirs.ID, "description": "x"}}}).
		WantError(t, 400, "VALIDATION_FAILED")

	// An empty scope is nothing to agree on.
	srv.Do(t, "POST", reviewPath(own, mine)+"/confirm", outsider.AccessToken, map[string]any{"draftVersion": mine.DraftVersion}).
		WantError(t, 400, "VALIDATION_FAILED")

	// Deleting a Project takes its reviews with it.
	confirmReview(t, srv, owner, p, review)
	srv.Do(t, "DELETE", "/api/v1/projects/"+p.ID, owner.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", reviewPath(p, review), owner.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}
