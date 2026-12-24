package platform_test

import (
	"net/http"
	"slices"
	"sync"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authv1 "edgerunner/api/auth/v1"
	rolev1 "edgerunner/api/role/v1"
	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// userView is the JSON form of a user.
type userView struct {
	ID, Email, Name string
	Active          bool
	Roles           []struct{ ID, Name string }
}

func TestAdministratorProvisionsAccountsOverHTTP(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)
	roles := roleIDs(t, srv, admin)
	since := support.AuditClock()

	const password = "first-day-pass-phrase"
	stack.KeepSecret(password)
	var created userView
	srv.Do(t, "POST", "/api/v1/users", admin.AccessToken, map[string]any{
		"email": "ines@example.test", "name": "Ines", "password": password, "roleIds": []string{roles["viewer"]},
	}).Want(t, 201, &created)
	if !created.Active || len(created.Roles) != 1 || created.Roles[0].Name != "viewer" {
		t.Fatalf("created user = %+v, want an active viewer", created)
	}
	path := "/api/v1/users/" + created.ID
	var updated userView
	srv.Do(t, "PATCH", path, admin.AccessToken, map[string]any{"name": "Inês", "roleIds": []string{roles["qa_engineer"]}}).Want(t, 200, &updated)
	if updated.Name != "Inês" || len(updated.Roles) != 1 || updated.Roles[0].Name != "qa_engineer" {
		t.Errorf("updated user = %+v, want Inês as qa_engineer", updated)
	}

	laptop, phone := srv.Login(t, "ines@example.test", password), srv.Login(t, "ines@example.test", password)
	for range 2 { // Repeating the deactivation changes nothing.
		var deactivated userView
		srv.Do(t, "POST", path+"/deactivate", admin.AccessToken, nil).Want(t, 200, &deactivated)
		if deactivated.Active || len(deactivated.Roles) != 1 {
			t.Errorf("deactivated user = %+v, want it inactive with its role", deactivated)
		}
	}
	for _, device := range []support.Account{laptop, phone} {
		srv.Do(t, "GET", "/api/v1/auth/me", device.AccessToken, nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
		srv.Do(t, "POST", "/api/v1/auth/refresh", "", map[string]string{"refreshToken": device.RefreshToken}).WantError(t, 401, "AUTH_INVALID_REFRESH_TOKEN")
	}
	credentials := map[string]string{"email": "ines@example.test", "password": password}
	srv.Do(t, "POST", "/api/v1/auth/login", "", credentials).WantError(t, 403, "AUTH_ACCOUNT_DEACTIVATED")
	// Only someone who knows the password learns about the deactivation.
	srv.Do(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": "ines@example.test", "password": "a-wrong-guess"}).WantError(t, 401, "AUTH_INVALID_CREDENTIALS")
	srv.Do(t, "GET", "/api/v1/auth/me", admin.AccessToken, nil).Want(t, 200, nil)

	var reactivated userView
	srv.Do(t, "POST", path+"/reactivate", admin.AccessToken, nil).Want(t, 200, &reactivated)
	if !reactivated.Active {
		t.Errorf("reactivated user = %+v, want it active", reactivated)
	}
	srv.Login(t, "ines@example.test", password)
	srv.Do(t, "GET", "/api/v1/auth/me", laptop.AccessToken, nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")

	srv.Do(t, "POST", "/api/v1/users/"+admin.ID+"/deactivate", admin.AccessToken, nil).WantError(t, 409, "USER_CANNOT_DEACTIVATE_SELF")
	srv.Do(t, "POST", "/api/v1/users/"+roles["viewer"]+"/deactivate", admin.AccessToken, nil).WantError(t, 404, "NOT_FOUND")

	var recorded []string
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.Target == created.ID && e.Actor == admin.ID {
			recorded = append(recorded, e.Action+" "+e.Outcome)
		}
	}
	want := []string{"user.create success", "user.update success", "user.deactivate success", "user.deactivate success", "user.reactivate success"}
	if !slices.Equal(recorded, want) {
		t.Errorf("audit trail = %q, want %q", recorded, want)
	}
}

func TestAdministratorProvisionsAccountsOverGRPC(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)
	roles := roleIDs(t, srv, admin)
	users, auth := authv1.NewUserServiceClient(srv.GRPC), authv1.NewAuthServiceClient(srv.GRPC)
	asAdmin := support.Bearer(t.Context(), admin.AccessToken)

	const password = "first-day-pass-phrase"
	stack.KeepSecret(password)
	created, err := users.CreateUser(asAdmin, &authv1.CreateUserRequest{Email: "omar@example.test", Name: "Omar", Password: password,
		RoleIds: &authv1.RoleIds{Values: []string{roles["viewer"]}}})
	if err != nil || !created.Active {
		t.Fatalf("create = %v, %v, want an active user", created, err)
	}
	updated, err := users.UpdateUser(asAdmin, &authv1.UpdateUserRequest{Id: created.Id, RoleIds: &authv1.RoleIds{Values: []string{roles["qa_engineer"]}}})
	if err != nil || len(updated.Roles) != 1 || updated.Roles[0].Name != "qa_engineer" {
		t.Errorf("update = %v, %v, want a qa_engineer", updated, err)
	}
	login, err := auth.Login(t.Context(), &authv1.LoginRequest{Email: "omar@example.test", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	stack.KeepSecret(login.AccessToken, login.RefreshToken)

	deactivated, err := users.DeactivateUser(asAdmin, &authv1.DeactivateUserRequest{Id: created.Id})
	if err != nil || deactivated.Active {
		t.Errorf("deactivate = %v, %v, want an inactive user", deactivated, err)
	}
	check := func(what string, err error, want codes.Code) {
		t.Helper()
		if status.Code(err) != want {
			t.Errorf("%s = %v, want %v", what, err, want)
		}
	}
	_, err = auth.GetProfile(support.Bearer(t.Context(), login.AccessToken), &authv1.GetProfileRequest{})
	check("profile of a deactivated user", err, codes.Unauthenticated)
	_, err = auth.Refresh(t.Context(), &authv1.RefreshRequest{RefreshToken: &login.RefreshToken})
	check("refresh by a deactivated user", err, codes.Unauthenticated)
	_, err = auth.Login(t.Context(), &authv1.LoginRequest{Email: "omar@example.test", Password: password})
	check("login of a deactivated user", err, codes.PermissionDenied)
	_, err = users.DeactivateUser(asAdmin, &authv1.DeactivateUserRequest{Id: admin.ID})
	check("deactivating oneself", err, codes.FailedPrecondition)

	if reactivated, err := users.ReactivateUser(asAdmin, &authv1.ReactivateUserRequest{Id: created.Id}); err != nil || !reactivated.Active {
		t.Errorf("reactivate = %v, %v, want an active user", reactivated, err)
	}
	again, err := auth.Login(t.Context(), &authv1.LoginRequest{Email: "omar@example.test", Password: password})
	check("login after reactivation", err, codes.OK)
	stack.KeepSecret(again.GetAccessToken(), again.GetRefreshToken())
}

// TestDeactivationWinsOverConcurrentLogins checks that no Login Session
// opened around a deactivation survives it.
func TestDeactivationWinsOverConcurrentLogins(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, member := srv.SignIn(t, biz.RoleAdmin), srv.NewAccount(t, biz.RoleQAEngineer)
	auth := authv1.NewAuthServiceClient(srv.GRPC)

	var wg sync.WaitGroup
	results := make(chan *authv1.LoginResponse, 6)
	for range cap(results) {
		wg.Go(func() {
			login, err := auth.Login(t.Context(), &authv1.LoginRequest{Email: member.Email, Password: member.Password})
			switch status.Code(err) {
			case codes.OK:
				results <- login
			case codes.PermissionDenied, codes.Unauthenticated:
			default:
				t.Errorf("concurrent login: %v", err)
			}
		})
	}
	srv.Do(t, "POST", "/api/v1/users/"+member.ID+"/deactivate", admin.AccessToken, nil).Want(t, http.StatusOK, nil)
	wg.Wait()
	close(results)
	for login := range results {
		stack.KeepSecret(login.AccessToken, login.RefreshToken)
		srv.Do(t, "GET", "/api/v1/auth/me", login.AccessToken, nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
	}
}

// TestDeactivatedAccountsGetNoMail checks that a former user cannot make the
// platform send them links.
func TestDeactivatedAccountsGetNoMail(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin, member := srv.SignIn(t, biz.RoleAdmin), srv.SignIn(t, biz.RoleViewer)
	stack.State.SetEmailVerified(t, member.Email, false)
	pending := func() (n int) {
		t.Helper()
		if err := stack.OpenDB(t).QueryRowContext(t.Context(), "SELECT count(*) FROM outbox_events").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	request := map[string]string{"email": member.Email}
	srv.Do(t, "POST", "/api/v1/auth/password/forgot", "", request).Want(t, 202, nil)
	srv.Do(t, "POST", "/api/v1/auth/email/resend", "", request).Want(t, 202, nil)
	if got := pending(); got != 2 {
		t.Fatalf("mails for an active account = %d, want 2", got)
	}
	srv.Do(t, "POST", "/api/v1/users/"+member.ID+"/deactivate", admin.AccessToken, nil).Want(t, 200, nil)
	srv.Do(t, "POST", "/api/v1/auth/password/forgot", "", request).Want(t, 202, nil)
	srv.Do(t, "POST", "/api/v1/auth/email/resend", "", request).Want(t, 202, nil)
	if got := pending(); got != 2 {
		t.Errorf("mails after the deactivation = %d, want still 2", got)
	}
}

// roleIDs maps each role name to its ID.
func roleIDs(t *testing.T, srv *support.Server, admin support.Account) map[string]string {
	t.Helper()
	list, err := rolev1.NewRoleServiceClient(srv.GRPC).ListRoles(support.Bearer(t.Context(), admin.AccessToken), &rolev1.ListRolesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, role := range list.Items {
		ids[role.Name] = role.Id
	}
	return ids
}
