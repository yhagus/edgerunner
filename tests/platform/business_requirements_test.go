package platform_test

import (
	"net/url"
	"testing"

	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

type acceptanceCriterion struct {
	ID        string `json:"id,omitempty"`
	Text      string `json:"text"`
	Mandatory bool   `json:"mandatory"`
}

// businessRequirement is a Business Requirement as the API returns it.
type businessRequirement struct {
	ID, ProjectID, BusinessAreaID, BusinessAreaName string
	Reference, Title, Description, Priority         string
	Criteria                                        []acceptanceCriterion
}

type businessArea struct{ ID, ProjectID, Name string }

func areasPath(p project) string { return "/api/v1/projects/" + p.ID + "/business-areas" }

func requirementsPath(p project) string {
	return "/api/v1/projects/" + p.ID + "/business-requirements"
}

func createArea(t *testing.T, srv *support.Server, by support.Account, p project, name string) businessArea {
	t.Helper()
	var area businessArea
	srv.Do(t, "POST", areasPath(p), by.AccessToken, map[string]string{"name": name}).Want(t, 201, &area)
	return area
}

func requirementInput(areaID string, fields map[string]any) map[string]any {
	input := map[string]any{"businessAreaId": areaID, "title": "Customers can cancel a paid order", "priority": "essential"}
	for name, value := range fields {
		input[name] = value
	}
	return input
}

func createRequirement(t *testing.T, srv *support.Server, by support.Account, p project, input map[string]any) businessRequirement {
	t.Helper()
	var r businessRequirement
	srv.Do(t, "POST", requirementsPath(p), by.AccessToken, input).Want(t, 201, &r)
	return r
}

func listRequirements(t *testing.T, srv *support.Server, by support.Account, p project, query url.Values) []businessRequirement {
	t.Helper()
	var list struct {
		Items []businessRequirement
		Total int
	}
	srv.Do(t, "GET", requirementsPath(p)+"?"+query.Encode(), by.AccessToken, nil).Want(t, 200, &list)
	if list.Total != len(list.Items) {
		t.Errorf("total = %d with %d items", list.Total, len(list.Items))
	}
	return list.Items
}

func TestBusinessRequirementKeepsItsReferenceAndCriteriaThroughEdits(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, qa, "library")
	area := createArea(t, srv, qa, p, "Order fulfilment")

	created := createRequirement(t, srv, qa, p, requirementInput(area.ID, map[string]any{"criteria": []acceptanceCriterion{
		{Text: "The customer is refunded in full", Mandatory: true}, {Text: "A receipt is emailed"},
	}}))
	if created.Reference != "REQ-001" || created.Priority != "essential" || created.BusinessAreaName != "Order fulfilment" ||
		len(created.Criteria) != 2 || !created.Criteria[0].Mandatory || created.Criteria[1].Mandatory || created.Criteria[0].ID == "" {
		t.Fatalf("created = %+v", created)
	}

	billing := createArea(t, srv, qa, p, "Billing")
	kept := created.Criteria[0]
	kept.Text = "The customer is refunded in full within a day"
	srv.Do(t, "PATCH", requirementsPath(p)+"/"+created.ID, qa.AccessToken, map[string]any{"reference": "HIJACK-1"}).
		WantError(t, 400, "VALIDATION_FAILED")
	var edited businessRequirement
	srv.Do(t, "PATCH", requirementsPath(p)+"/"+created.ID, qa.AccessToken, map[string]any{
		"title": "Customers can cancel a paid order and get a refund", "priority": "important", "businessAreaId": billing.ID,
		"criteria": []acceptanceCriterion{kept, {Text: "Stock is released", Mandatory: true}},
	}).Want(t, 200, &edited)
	if edited.Reference != "REQ-001" || edited.Priority != "important" || edited.BusinessAreaName != "Billing" || len(edited.Criteria) != 2 ||
		edited.Criteria[0] != kept || edited.Criteria[1].ID == "" || edited.Criteria[1].ID == created.Criteria[1].ID {
		t.Fatalf("edited = %+v", edited)
	}

	var reopened businessRequirement
	srv.Do(t, "GET", requirementsPath(p)+"/"+created.ID, qa.AccessToken, nil).Want(t, 200, &reopened)
	if reopened.Title != edited.Title || reopened.Criteria[0] != kept {
		t.Errorf("reopened = %+v, want %+v", reopened, edited)
	}
	found := listRequirements(t, srv, qa, p, url.Values{"search": {"req-001"}})
	if len(found) != 1 || found[0].ID != created.ID {
		t.Errorf("search by reference = %+v", found)
	}

	// A criterion can be neither invented nor taken from another requirement.
	other := createRequirement(t, srv, qa, p, requirementInput(area.ID, map[string]any{"criteria": []acceptanceCriterion{{Text: "x"}}}))
	for _, criteria := range [][]acceptanceCriterion{{other.Criteria[0]}, {kept, kept}} {
		srv.Do(t, "PATCH", requirementsPath(p)+"/"+created.ID, qa.AccessToken, map[string]any{"criteria": criteria}).
			WantError(t, 400, "VALIDATION_FAILED")
	}
	srv.Do(t, "POST", requirementsPath(p), qa.AccessToken, requirementInput(area.ID, map[string]any{"priority": "urgent"})).
		WantError(t, 400, "VALIDATION_FAILED")
}

func TestRequirementReferencesAreUnambiguousInAProject(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	qa := srv.SignIn(t, biz.RoleQAEngineer)
	p, q := createProject(t, srv, qa, "one"), createProject(t, srv, qa, "two")
	area, elsewhere := createArea(t, srv, qa, p, "Billing"), createArea(t, srv, qa, q, "Billing")
	srv.Do(t, "POST", areasPath(p), qa.AccessToken, map[string]string{"name": " billing "}).WantError(t, 409, "BUSINESS_AREA_NAME_TAKEN")

	client := createRequirement(t, srv, qa, p, requirementInput(area.ID, map[string]any{"reference": "  PAY-003 "}))
	if client.Reference != "PAY-003" {
		t.Errorf("reference = %q, want PAY-003", client.Reference)
	}
	for _, reference := range []string{"PAY-003", "pay-003"} {
		srv.Do(t, "POST", requirementsPath(p), qa.AccessToken, requirementInput(area.ID, map[string]any{"reference": reference})).
			WantError(t, 409, "REQUIREMENT_REFERENCE_TAKEN")
	}
	createRequirement(t, srv, qa, q, requirementInput(elsewhere.ID, map[string]any{"reference": "PAY-003"}))

	// A generated reference skips those the client has taken.
	createRequirement(t, srv, qa, p, requirementInput(area.ID, map[string]any{"reference": "req-001"}))
	generated := createRequirement(t, srv, qa, p, requirementInput(area.ID, nil))
	if generated.Reference != "REQ-002" {
		t.Errorf("generated reference = %q, want REQ-002", generated.Reference)
	}
}

func TestUserAcceptanceFollowsProjectAccess(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	viewer, outsider := srv.NewAccount(t, biz.RoleViewer), srv.NewAccount(t, biz.RoleQAEngineer)
	p, own := createProject(t, srv, owner, "private"), createProject(t, srv, outsider, "own")
	srv.Share(t, p.ID, viewer)
	area := createArea(t, srv, owner, p, "Billing")
	r := createRequirement(t, srv, owner, p, requirementInput(area.ID, nil))
	path := requirementsPath(p) + "/" + r.ID

	srv.Do(t, "GET", path, viewer.AccessToken, nil).Want(t, 200, nil)
	if got := listRequirements(t, srv, viewer, p, nil); len(got) != 1 {
		t.Errorf("viewer sees %d requirements, want 1", len(got))
	}
	srv.Do(t, "GET", areasPath(p), viewer.AccessToken, nil).Want(t, 200, nil)
	for _, req := range []struct {
		method, path string
		body         any
	}{
		{"POST", areasPath(p), map[string]string{"name": "New"}},
		{"PATCH", areasPath(p) + "/" + area.ID, map[string]string{"name": "New"}},
		{"POST", requirementsPath(p), requirementInput(area.ID, nil)},
		{"PATCH", path, map[string]string{"title": "New"}},
	} {
		srv.Do(t, req.method, req.path, viewer.AccessToken, req.body).WantError(t, 403, "AUTH_FORBIDDEN")
		srv.Do(t, req.method, req.path, outsider.AccessToken, req.body).WantError(t, 404, "NOT_FOUND")
	}
	srv.Do(t, "GET", path, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	// The IDs of another Project's records give no way in through one's own.
	forged := requirementsPath(own) + "/" + r.ID
	srv.Do(t, "GET", forged, outsider.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "PATCH", forged, outsider.AccessToken, map[string]string{"title": "Mine"}).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "PATCH", areasPath(own)+"/"+area.ID, outsider.AccessToken, map[string]string{"name": "Mine"}).WantError(t, 404, "NOT_FOUND")
	srv.Do(t, "POST", requirementsPath(own), outsider.AccessToken, requirementInput(area.ID, nil)).WantError(t, 400, "VALIDATION_FAILED")
	mine := createRequirement(t, srv, outsider, own, requirementInput(createArea(t, srv, outsider, own, "Mine").ID, nil))
	srv.Do(t, "PATCH", requirementsPath(own)+"/"+mine.ID, outsider.AccessToken, map[string]string{"businessAreaId": area.ID}).
		WantError(t, 400, "VALIDATION_FAILED")
	if got := listRequirements(t, srv, outsider, own, url.Values{"businessAreaId": {area.ID}}); len(got) != 0 {
		t.Errorf("filter by a foreign area = %+v", got)
	}

	client := projectv1.NewBusinessRequirementServiceClient(srv.GRPC)
	_, err := client.GetBusinessRequirement(support.Bearer(t.Context(), outsider.AccessToken),
		&projectv1.GetBusinessRequirementRequest{ProjectId: own.ID, Id: r.ID})
	if status.Code(err).String() != "NotFound" {
		t.Errorf("gRPC across Projects = %v, want NotFound", err)
	}

	// Deleting a Project takes its library with it.
	srv.Do(t, "DELETE", "/api/v1/projects/"+p.ID, owner.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", path, owner.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}
