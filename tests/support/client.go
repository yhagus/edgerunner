package support

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"
)

// accountPassword is the password of every account the harness creates.
const accountPassword = "platform-suite-pass-phrase"

var httpClient = &http.Client{Timeout: 30 * time.Second}

// Account is a signed-in user.
type Account struct {
	ID, Email, Password       string
	AccessToken, RefreshToken string
}

// roleEmail is the address of the account every stack has for a system role.
func roleEmail(role string) string { return role + "@qa.test" }

// SignIn opens a new Login Session for the stack's account with the system
// role: biz.RoleAdmin, biz.RoleQAEngineer or biz.RoleViewer.
func (s *Server) SignIn(t *testing.T, role string) Account {
	t.Helper()
	return s.Login(t, roleEmail(role), accountPassword)
}

// Login opens a new Login Session and keeps its credentials out of the logs.
func (s *Server) Login(t *testing.T, email, password string) Account {
	t.Helper()
	var login struct {
		AccessToken, RefreshToken string
		User                      struct{ ID string }
	}
	s.Do(t, "POST", "/api/v1/auth/login", "", map[string]string{"email": email, "password": password}).Want(t, http.StatusOK, &login)
	s.stack.KeepSecret(password, login.AccessToken, login.RefreshToken)
	return Account{ID: login.User.ID, Email: email, Password: password,
		AccessToken: login.AccessToken, RefreshToken: login.RefreshToken}
}

// NewAccount creates another user with the named role through the API and
// signs it in, for scenarios that need two users with the same role.
func (s *Server) NewAccount(t *testing.T, role string) Account {
	t.Helper()
	admin := s.SignIn(t, "admin")
	var roles []struct{ ID, Name string }
	s.Do(t, "GET", "/api/v1/roles", admin.AccessToken, nil).Want(t, http.StatusOK, &roles)
	for _, r := range roles {
		if r.Name != role {
			continue
		}
		email := "user-" + uuid.NewString() + "@qa.test"
		s.Do(t, "POST", "/api/v1/users", admin.AccessToken, map[string]any{
			"email": email, "name": "Another " + role, "password": accountPassword, "emailVerified": true, "roleIds": []string{r.ID},
		}).Want(t, http.StatusCreated, nil)
		return s.Login(t, email, accountPassword)
	}
	t.Fatalf("no role %q", role)
	return Account{}
}

// Bearer authenticates the gRPC calls made with the returned context.
func Bearer(ctx context.Context, accessToken string) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+accessToken)
}

// Response is a completed HTTP exchange.
type Response struct {
	Status int
	Header http.Header
	Body   []byte

	request string
}

// Do sends one JSON request to path, anonymously when accessToken is empty.
// body may be nil, a string holding raw JSON or any value to encode.
func (s *Server) Do(t *testing.T, method, path, accessToken string, body any) Response {
	t.Helper()
	res, err := s.DoContext(t.Context(), method, path, accessToken, body)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// DoContext returns transport errors to the caller, including in worker goroutines.
func (s *Server) DoContext(ctx context.Context, method, path, accessToken string, body any) (Response, error) {
	var payload string
	switch b := body.(type) {
	case nil:
	case string:
		payload = b
	default:
		encoded, err := json.Marshal(b)
		if err != nil {
			return Response{}, err
		}
		payload = string(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.URL+path, strings.NewReader(payload))
	if err != nil {
		return Response{}, err
	}
	if payload != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return Response{}, err
	}
	return Response{Status: res.StatusCode, Header: res.Header, Body: data, request: method + " " + path}, nil
}

// Want requires the status and decodes the JSON body into out unless out is
// nil.
func (r Response) Want(t *testing.T, status int, out any) {
	t.Helper()
	if r.Status != status {
		t.Fatalf("%s = %d %s, want %d", r.request, r.Status, r.Body, status)
	}
	if out == nil {
		return
	}
	if err := json.Unmarshal(r.Body, out); err != nil {
		t.Fatalf("%s body %s: %v", r.request, r.Body, err)
	}
}

// WantError requires the status and the errorCode of a failed request.
func (r Response) WantError(t *testing.T, status int, code string) {
	t.Helper()
	var problem struct{ ErrorCode string }
	_ = json.Unmarshal(r.Body, &problem) // a body without errorCode leaves it empty
	if r.Status != status || problem.ErrorCode != code {
		t.Fatalf("%s = %d %s, want %d %s", r.request, r.Status, r.Body, status, code)
	}
}
