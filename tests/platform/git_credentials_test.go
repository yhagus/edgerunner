package platform_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// gitCredential is a Git Credential as the API returns it.
type gitCredential struct{ ID, Name, Kind, Host, Username string }

// newSSHKey returns a fresh private key as ssh-keygen writes it. An empty
// passphrase leaves it unencrypted.
func newSSHKey(t *testing.T, passphrase string) string {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(key, "")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(key, "", []byte(passphrase))
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(block))
}

// keepLines keeps every line of a multi-line secret out of the logs.
func keepLines(stack *support.Stack, secret string) {
	for line := range strings.Lines(secret) {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "-----") {
			stack.KeepSecret(line)
		}
	}
}

func TestGitCredentialsAreWriteOnly(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	engineer, viewer := srv.SignIn(t, biz.RoleQAEngineer), srv.SignIn(t, biz.RoleViewer)
	const token, rotated = "ghp_firstIssuedAccessToken", "ghp_rotatedAccessToken"
	key := newSSHKey(t, "")
	stack.KeepSecret(token, rotated)
	keepLines(stack, key)

	var https, deploy gitCredential
	responses := []support.Response{
		srv.Do(t, "POST", "/api/v1/git-credentials", engineer.AccessToken, map[string]string{
			"name": "GitHub", "kind": "https_token", "host": "GitHub.com:443", "secret": token, "username": "x-access-token"}),
		srv.Do(t, "POST", "/api/v1/git-credentials", engineer.AccessToken, map[string]string{
			"name": "Deploy key", "kind": "ssh_key", "secret": key}),
	}
	responses[0].Want(t, 201, &https)
	responses[1].Want(t, 201, &deploy)
	if want := (gitCredential{https.ID, "GitHub", "https_token", "github.com", "x-access-token"}); https != want {
		t.Errorf("created credential = %+v, want %+v", https, want)
	}
	path := "/api/v1/git-credentials/" + https.ID
	responses = append(responses,
		srv.Do(t, "PATCH", path, engineer.AccessToken, map[string]string{"name": "GitHub bot", "secret": rotated}),
		srv.Do(t, "GET", path, engineer.AccessToken, nil),
		srv.Do(t, "GET", "/api/v1/git-credentials", engineer.AccessToken, nil))
	var list []gitCredential
	responses[4].Want(t, 200, &list)
	https.Name = "GitHub bot"
	if len(list) != 2 || list[0] != deploy || list[1] != https {
		t.Errorf("credentials = %+v, want %+v and %+v", list, deploy, https)
	}
	for _, res := range responses {
		for _, secret := range []string{token, rotated, "PRIVATE KEY"} {
			if strings.Contains(string(res.Body), secret) {
				t.Errorf("response contains a secret: %s", res.Body)
			}
		}
	}
	srv.Do(t, "GET", "/api/v1/git-credentials", viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")

	// The stored value is ciphertext bound to its row.
	var sealed []byte
	if err := stack.OpenDB(t).QueryRowContext(t.Context(), "SELECT secret_ciphertext FROM git_credentials WHERE id = $1", https.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	cipher, err := biz.NewSecretCipher(support.SecretsKey())
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := cipher.Open(https.ID, sealed); err != nil || string(plain) != rotated {
		t.Errorf("stored secret opens to %q, %v; want the rotated token", plain, err)
	}

	srv.Do(t, "DELETE", path, engineer.AccessToken, nil).Want(t, 204, nil)
	srv.Do(t, "GET", path, engineer.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
}

func TestGitCredentialValidation(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	srv := stack.Start(t)
	admin := srv.SignIn(t, biz.RoleAdmin)
	encrypted := newSSHKey(t, "a passphrase")
	keepLines(stack, encrypted)
	stack.KeepSecret("two words", "not-a-private-key")
	for name, body := range map[string]map[string]string{
		"unknown kind":      {"name": "A", "kind": "password", "host": "github.com", "secret": "x"},
		"no secret":         {"name": "A", "kind": "https_token", "host": "github.com"},
		"no host":           {"name": "A", "kind": "https_token", "secret": "ghp_token"},
		"host with a path":  {"name": "A", "kind": "https_token", "host": "github.com/acme", "secret": "ghp_token"},
		"token with spaces": {"name": "A", "kind": "https_token", "host": "github.com", "secret": "two words"},
		"not a key":         {"name": "A", "kind": "ssh_key", "secret": "not-a-private-key"},
		"encrypted key":     {"name": "A", "kind": "ssh_key", "secret": encrypted},
		"user of a key":     {"name": "A", "kind": "ssh_key", "secret": newSSHKey(t, ""), "username": "git"},
		"host of a key":     {"name": "A", "kind": "ssh_key", "secret": newSSHKey(t, ""), "host": "github.com"},
	} {
		t.Run(name, func(t *testing.T) {
			srv.Do(t, "POST", "/api/v1/git-credentials", admin.AccessToken, body).WantError(t, 400, "VALIDATION_FAILED")
		})
	}
	valid := map[string]string{"name": "GitHub", "kind": "https_token", "host": "github.com", "secret": "ghp_token"}
	var created gitCredential
	srv.Do(t, "POST", "/api/v1/git-credentials", admin.AccessToken, valid).Want(t, 201, &created)
	srv.Do(t, "POST", "/api/v1/git-credentials", admin.AccessToken, valid).WantError(t, 409, "GIT_CREDENTIAL_NAME_TAKEN")
	srv.Do(t, "PATCH", "/api/v1/git-credentials/"+created.ID, admin.AccessToken, map[string]string{"secret": "two words"}).WantError(t, 400, "VALIDATION_FAILED")
}
