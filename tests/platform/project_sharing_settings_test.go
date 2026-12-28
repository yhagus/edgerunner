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
