package platform_test

import (
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

type sharingSettings struct {
	Enabled               bool `json:"enabled"`
	QAEngineersMayPublish bool `json:"qaEngineersMayPublish"`
	RequirePasswords      bool `json:"requirePasswords"`
	AllowPermanent        bool `json:"allowPermanent"`
	AllowEvidence         bool `json:"allowEvidence"`
	AllowDownloads        bool `json:"allowDownloads"`
	DefaultExpiryDays     int  `json:"defaultExpiryDays"`
	MaxExpiryDays         int  `json:"maxExpiryDays"`
}

func TestProjectSharingSettings(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, member := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	viewer, admin := srv.SignIn(t, biz.RoleViewer), srv.SignIn(t, biz.RoleAdmin)
	p := createProject(t, srv, owner, "sharing")
	srv.Share(t, p.ID, member, viewer)
	path := "/api/v1/projects/" + p.ID
	read := func() sharingSettings {
		var result struct{ SharingSettings sharingSettings }
		srv.Do(t, "GET", path, owner.AccessToken, nil).Want(t, 200, &result)
		return result.SharingSettings
	}
	defaults := sharingSettings{QAEngineersMayPublish: true, AllowEvidence: true, AllowDownloads: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	if got := read(); got != defaults {
		t.Fatalf("defaults = %+v, want %+v", got, defaults)
	}
	changed := sharingSettings{Enabled: true, RequirePasswords: true, DefaultExpiryDays: 1, MaxExpiryDays: 30}
	body := map[string]any{"sharingSettings": changed}
	for _, other := range []support.Account{member, viewer, admin} {
		srv.Do(t, "PATCH", path, other.AccessToken, body).WantError(t, 403, "AUTH_FORBIDDEN")
	}
	invalid := changed
	invalid.DefaultExpiryDays = 90
	srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"sharingSettings": invalid}).Want(t, 400, nil)
	if got := read(); got != defaults {
		t.Fatalf("settings after invalid update = %+v, want %+v", got, defaults)
	}
	srv.Do(t, "PATCH", path, owner.AccessToken, body).Want(t, 200, nil)
	if got := read(); got != changed {
		t.Errorf("settings after reload = %+v, want %+v", got, changed)
	}
}

func TestFindingSharingEligibility(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	tr := newTracker(t, srv)
	engineer := tr.member(t, srv.NewAccount(t, biz.RoleQAEngineer))
	viewer := tr.member(t, srv.SignIn(t, biz.RoleViewer))
	admin := srv.SignIn(t, biz.RoleAdmin)
	finding := tr.report(t, nil)
	path := findingsPath(tr.project) + "/" + finding.ID + "/sharing-eligibility"
	read := func(by support.Account) struct {
		Eligible bool
		Reason   string
	} {
		var result struct {
			Eligible bool
			Reason   string
		}
		srv.Do(t, "GET", path, by.AccessToken, nil).Want(t, 200, &result)
		return result
	}
	if got := read(engineer); got.Eligible || got.Reason != "sharing_disabled" {
		t.Fatalf("disabled = %+v", got)
	}
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, AllowEvidence: true, AllowDownloads: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	if got := read(engineer); !got.Eligible {
		t.Errorf("engineer = %+v", got)
	}
	if got := read(viewer); got.Eligible {
		t.Errorf("viewer = %+v", got)
	}
	if got := read(admin); got.Eligible || got.Reason != "not_project_member" {
		t.Errorf("nonmember admin = %+v", got)
	}
	srv.Do(t, "GET", path, "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	other := srv.NewAccount(t, biz.RoleQAEngineer)
	srv.Do(t, "GET", path, other.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	tr.changeFinding(t, finding.ID, map[string]any{"status": "draft"}).Want(t, 200, nil)
	if got := read(engineer); got.Eligible || got.Reason != "finding_draft" {
		t.Errorf("draft = %+v", got)
	}
	srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID+"/members/"+engineer.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", path, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}

func TestSharingUpgradeKeepsProjectsPrivate(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t, "api")
	owner := srv.SignIn(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "before-sharing")
	migrateAgain(t, stack.OpenDB(t), 179)
	var result struct{ SharingSettings sharingSettings }
	srv.Do(t, "GET", "/api/v1/projects/"+p.ID, owner.AccessToken, nil).Want(t, 200, &result)
	if result.SharingSettings.Enabled || result.SharingSettings.DefaultExpiryDays != 7 || result.SharingSettings.MaxExpiryDays != 90 {
		t.Errorf("upgraded settings = %+v", result.SharingSettings)
	}
}

func TestRunSharingEligibility(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	engineer := tr.member(t, srv.NewAccount(t, biz.RoleQAEngineer))
	env := tr.environment(t, "dev")
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, AllowEvidence: true, AllowDownloads: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	projectPath := "/api/v1/projects/" + tr.project.ID
	srv.Do(t, "PATCH", projectPath, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	run := env.launch(t, nil)
	path := testRunsPath(tr.project) + "/" + run.ID + "/sharing-eligibility"
	env.awaitRun(t, run.ID, finished)
	var result struct {
		Eligible bool
		Reason   string
	}
	srv.Do(t, "GET", path, engineer.AccessToken, nil).Want(t, 200, &result)
	if !result.Eligible {
		t.Errorf("colleague's finished run = %+v", result)
	}
	settings.QAEngineersMayPublish = false
	srv.Do(t, "PATCH", projectPath, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	srv.Do(t, "GET", path, engineer.AccessToken, nil).Want(t, 200, &result)
	if result.Eligible || result.Reason != "publisher_not_permitted" {
		t.Errorf("disabled engineer = %+v", result)
	}
}

func TestUnfinishedRunCannotBeShared(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t, "api")
	tr := newTracker(t, srv)
	env := tr.environment(t, "dev")
	settings := sharingSettings{Enabled: true, QAEngineersMayPublish: true, DefaultExpiryDays: 7, MaxExpiryDays: 90}
	srv.Do(t, "PATCH", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, map[string]any{"sharingSettings": settings}).Want(t, 200, nil)
	run := env.launch(t, nil)
	var result struct {
		Eligible bool
		Reason   string
	}
	srv.Do(t, "GET", testRunsPath(tr.project)+"/"+run.ID+"/sharing-eligibility", tr.account.AccessToken, nil).Want(t, 200, &result)
	if result.Eligible || result.Reason != "run_unfinished" {
		t.Errorf("queued run = %+v", result)
	}
}

func TestProjectReportBrandingOwnerOnly(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	owner, member := srv.SignIn(t, biz.RoleQAEngineer), srv.NewAccount(t, biz.RoleQAEngineer)
	p := createProject(t, srv, owner, "report-branding")
	srv.Share(t, p.ID, member)
	path := "/api/v1/projects/" + p.ID
	branding := map[string]any{"organizationName": "Example", "accentColor": "#123456", "footer": "Footer", "confidentialityNotice": "Confidential", "logoDataUrl": "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGP4z8DwHwAFAAH/iZk9HQAAAABJRU5ErkJggg=="}
	srv.Do(t, "PATCH", path, member.AccessToken, map[string]any{"reportBranding": branding}).WantError(t, 403, "AUTH_FORBIDDEN")
	srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"reportBranding": map[string]any{"logoDataUrl": "https://private.example/logo.png"}}).Want(t, 400, nil)
	srv.Do(t, "PATCH", path, owner.AccessToken, map[string]any{"reportBranding": branding}).Want(t, 200, nil)
	var result struct {
		ReportBranding struct {
			OrganizationName      string `json:"organizationName"`
			AccentColor           string `json:"accentColor"`
			Footer                string `json:"footer"`
			ConfidentialityNotice string `json:"confidentialityNotice"`
			LogoDataURL           string `json:"logoDataUrl"`
		} `json:"reportBranding"`
	}
	srv.Do(t, "GET", path, owner.AccessToken, nil).Want(t, 200, &result)
	if result.ReportBranding.OrganizationName != "Example" || result.ReportBranding.AccentColor != "#123456" || result.ReportBranding.Footer != "Footer" || result.ReportBranding.ConfidentialityNotice != "Confidential" || result.ReportBranding.LogoDataURL == "" {
		t.Fatalf("branding = %+v", result.ReportBranding)
	}
}
