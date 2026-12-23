package platform_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "edgerunner/api/auth/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

const newcomer = `{"email":"newcomer@example.test","password":"newcomer-pass-phrase","name":"Newcomer"}`

func TestSelfRegistrationDisabledByDefault(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)

	var settings struct{ SelfRegistrationEnabled *bool }
	srv.Do(t, "GET", "/api/v1/auth/settings", "", nil).Want(t, 200, &settings)
	if settings.SelfRegistrationEnabled == nil || *settings.SelfRegistrationEnabled {
		t.Error("settings do not say that self-registration is disabled")
	}
	srv.Do(t, "POST", "/api/v1/auth/register", "", newcomer).WantError(t, 403, "AUTH_REGISTRATION_DISABLED")
	_, err := authv1.NewAuthServiceClient(srv.GRPC).Register(t.Context(),
		&authv1.RegisterRequest{Email: "newcomer@example.test", Password: "newcomer-pass-phrase", Name: "Newcomer"})
	if status.Code(err) != codes.PermissionDenied {
		t.Errorf("RPC register = %v, want PermissionDenied", err)
	}

	admin := srv.SignIn(t, biz.RoleAdmin)
	var found struct{ Total int }
	srv.Do(t, "GET", "/api/v1/users?search=newcomer", admin.AccessToken, nil).Want(t, 200, &found)
	if found.Total != 0 {
		t.Errorf("denied registration created %d accounts", found.Total)
	}
}

func TestSelfRegistrationCreatesViewers(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, map[string]string{"SELF_REGISTRATION_ENABLED": "true"}).Start(t)

	settings, err := authv1.NewAuthServiceClient(srv.GRPC).GetAuthSettings(t.Context(), &authv1.GetAuthSettingsRequest{})
	if err != nil || !settings.SelfRegistrationEnabled {
		t.Errorf("RPC settings = %v, %v, want self-registration enabled", settings, err)
	}
	srv.Do(t, "POST", "/api/v1/auth/register", "", newcomer).Want(t, 201, nil)
	account := srv.Login(t, "newcomer@example.test", "newcomer-pass-phrase")
	var profile struct{ Roles []struct{ Name string } }
	srv.Do(t, "GET", "/api/v1/auth/me", account.AccessToken, nil).Want(t, 200, &profile)
	if len(profile.Roles) != 1 || profile.Roles[0].Name != "viewer" {
		t.Errorf("registered roles = %+v, want viewer only", profile.Roles)
	}
	srv.Do(t, "GET", "/api/v1/users", account.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
}
