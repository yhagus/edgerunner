package platform_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	projectv1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/internal/data"
	"edgerunner/tests/support"
)

// environmentSecret is an Environment Secret as the API returns it.
type environmentSecret struct {
	Key                  string
	CreatedAt, UpdatedAt time.Time
}

func (e environment) secretPath(key string) string {
	path := environmentsPath(e.project) + "/" + e.id + "/secrets"
	if key != "" {
		path += "/" + key
	}
	return path
}

func (e environment) createSecret(t *testing.T, key, value string) support.Response {
	t.Helper()
	return e.srv.Do(t, "POST", e.secretPath(""), e.account.AccessToken, map[string]string{"key": key, "value": value})
}

// newSecretResolver returns the use case that later starts test processes,
// on the stack's database and encryption key.
func newSecretResolver(t *testing.T, stack *support.Stack) biz.EnvironmentSecretUsecase {
	t.Helper()
	store, err := data.NewStore(stack.OpenDB(t))
	if err != nil {
		t.Fatal(err)
	}
	cipher, err := biz.NewSecretCipher(support.SecretsKey())
	if err != nil {
		t.Fatal(err)
	}
	return biz.EnvironmentSecretUsecase{Repo: store, Cipher: cipher}
}

func TestEnvironmentSecretsAreWriteOnly(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	viewer := tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))
	dev, stg := tr.environment(t, "dev"), tr.environment(t, "stg")
	const first, rotated, padded, staging = "first-Passw0rd-value", "rotated-Passw0rd-value", " line one\nline-two \"${HOME}\" ", "staging-Passw0rd-value"
	stack.KeepSecret(first, rotated, "line-two", staging)
	resolver := newSecretResolver(t, stack)
	values := func(e environment) map[string]string {
		t.Helper()
		secrets, err := resolver.ForPlaywright(t.Context(), e.project.ID, e.id)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for key, secret := range secrets {
			out[key] = secret.Reveal()
		}
		return out
	}
	if got := values(dev); len(got) != 0 {
		t.Errorf("secrets of a new environment = %v, want none", got)
	}

	responses := []support.Response{
		dev.createSecret(t, "QA_PASSWORD", first), dev.createSecret(t, "API_KEY", padded), stg.createSecret(t, "QA_PASSWORD", staging),
	}
	var created environmentSecret
	responses[0].Want(t, 201, &created)
	responses[1].Want(t, 201, nil)
	responses[2].Want(t, 201, nil)
	if got := values(dev); got["QA_PASSWORD"] != first || got["API_KEY"] != padded || len(got) != 2 {
		t.Errorf("secrets after creation = %q", got)
	}
	duplicate := dev.createSecret(t, "QA_PASSWORD", rotated)
	duplicate.WantError(t, 409, "ENVIRONMENT_SECRET_KEY_TAKEN")
	_, err := projectv1.NewEnvironmentSecretServiceClient(tr.srv.GRPC).CreateEnvironmentSecret(support.Bearer(t.Context(), tr.account.AccessToken),
		&projectv1.CreateEnvironmentSecretRequest{ProjectId: tr.project.ID, TargetEnvironmentId: dev.id, Key: "QA_PASSWORD", Value: rotated})
	if status.Code(err) != codes.AlreadyExists || strings.Contains(err.Error(), rotated) {
		t.Errorf("duplicate key over gRPC = %v, want AlreadyExists without the value", err)
	}

	rotation := tr.srv.Do(t, "PATCH", dev.secretPath("QA_PASSWORD"), tr.account.AccessToken, map[string]string{"value": rotated})
	var changed environmentSecret
	rotation.Want(t, 200, &changed)
	if changed.Key != "QA_PASSWORD" || !changed.UpdatedAt.After(created.UpdatedAt) || changed.CreatedAt.Sub(created.CreatedAt).Abs() > time.Millisecond {
		t.Errorf("rotated secret = %+v, created as %+v", changed, created)
	}
	if got := values(dev); got["QA_PASSWORD"] != rotated || got["API_KEY"] != padded {
		t.Errorf("secrets after a rotation = %q", got)
	}
	if got := values(stg); got["QA_PASSWORD"] != staging || len(got) != 1 {
		t.Errorf("secrets of the other environment = %q", got)
	}

	listing := tr.srv.Do(t, "GET", dev.secretPath(""), viewer.AccessToken, nil)
	var fields []map[string]any
	listing.Want(t, 200, &fields)
	if len(fields) != 2 || fields[0]["key"] != "API_KEY" || fields[1]["key"] != "QA_PASSWORD" {
		t.Fatalf("listed secrets = %s, want API_KEY and QA_PASSWORD", listing.Body)
	}
	for _, item := range fields {
		if len(item) != 3 || item["createdAt"] == nil || item["updatedAt"] == nil {
			t.Errorf("listed secret = %v, want key, createdAt and updatedAt only", item)
		}
	}
	for _, res := range append(responses, duplicate, rotation, listing) {
		for _, value := range []string{first, rotated, "line-two", staging} {
			if strings.Contains(string(res.Body), value) {
				t.Errorf("response contains a value: %s", res.Body)
			}
		}
	}
	names, err := resolver.Names(t.Context(), tr.project.ID, dev.id)
	if err != nil || !slices.Equal(names, []string{"API_KEY", "QA_PASSWORD"}) {
		t.Errorf("Names = %q, %v; want API_KEY and QA_PASSWORD", names, err)
	}

	for method, body := range map[string]any{"PATCH": map[string]string{"value": first}, "DELETE": nil} {
		tr.srv.Do(t, method, dev.secretPath("QA_PASSWORD"), viewer.AccessToken, body).WantError(t, 403, "AUTH_FORBIDDEN")
	}
	tr.srv.Do(t, "DELETE", dev.secretPath("QA_PASSWORD"), tr.account.AccessToken, nil).Want(t, 204, nil)
	tr.srv.Do(t, "DELETE", dev.secretPath("QA_PASSWORD"), tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	tr.srv.Do(t, "PATCH", dev.secretPath("QA_PASSWORD"), tr.account.AccessToken, map[string]string{"value": first}).WantError(t, 404, "NOT_FOUND")
	if got := values(dev); len(got) != 1 {
		t.Errorf("secrets after a deletion = %q, want API_KEY only", got)
	}
}

func TestEnvironmentSecretsAtRest(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev := tr.environment(t, "dev")
	const first, second = "first-stored-value", "second-stored-value"
	stack.KeepSecret(first, second)
	dev.createSecret(t, "FIRST", first).Want(t, 201, nil)
	dev.createSecret(t, "SECOND", second).Want(t, 201, nil)
	db := stack.OpenDB(t)
	var plain int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM environment_secrets WHERE position($1::bytea IN value_ciphertext) > 0 OR position($2::bytea IN value_ciphertext) > 0",
		[]byte(first), []byte(second)).Scan(&plain); err != nil || plain != 0 {
		t.Errorf("%d values stored in clear text, %v", plain, err)
	}

	// A ciphertext copied to another row does not open.
	if _, err := db.ExecContext(t.Context(), `UPDATE environment_secrets SET value_ciphertext =
		(SELECT value_ciphertext FROM environment_secrets WHERE key = 'SECOND') WHERE key = 'FIRST'`); err != nil {
		t.Fatal(err)
	}
	secrets, err := newSecretResolver(t, stack).ForPlaywright(t.Context(), tr.project.ID, dev.id)
	if err == nil || len(secrets) != 0 {
		t.Errorf("secrets with a moved ciphertext = %v, %v; want an error", secrets, err)
	}
	if err != nil && (!strings.Contains(err.Error(), "FIRST") || strings.Contains(err.Error(), second)) {
		t.Errorf("error = %v, want the key without a value", err)
	}

	tr.srv.Do(t, "DELETE", environmentsPath(tr.project)+"/"+dev.id, tr.account.AccessToken, nil).Want(t, 204, nil)
	var left int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM environment_secrets").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d secrets left after deleting the environment, %v", left, err)
	}
}

func TestEnvironmentSecretBoundaries(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev := tr.environment(t, "dev")
	const value = "boundary-secret-value"
	stack.KeepSecret(value)
	dev.createSecret(t, "TOKEN", value).Want(t, 201, nil)
	other := tr
	other.project = createProject(t, tr.srv, tr.account, "billing")
	resolver := newSecretResolver(t, stack)
	for name, e := range map[string]environment{
		"other Project":       {tracker: other, id: dev.id},
		"unknown environment": {tracker: tr, id: unknownID},
	} {
		t.Run(name, func(t *testing.T) {
			do := func(method, path string, body any) support.Response {
				return tr.srv.Do(t, method, path, tr.account.AccessToken, body)
			}
			do("GET", e.secretPath(""), nil).WantError(t, 404, "NOT_FOUND")
			e.createSecret(t, "OTHER", value).WantError(t, 404, "NOT_FOUND")
			do("PATCH", e.secretPath("TOKEN"), map[string]string{"value": value}).WantError(t, 404, "NOT_FOUND")
			do("DELETE", e.secretPath("TOKEN"), nil).WantError(t, 404, "NOT_FOUND")
			if secrets, err := resolver.ForPlaywright(t.Context(), e.project.ID, e.id); !errors.Is(err, biz.NotFound) || secrets != nil {
				t.Errorf("ForPlaywright = %v, %v; want NotFound", secrets, err)
			}
			if names, err := resolver.Names(t.Context(), e.project.ID, e.id); !errors.Is(err, biz.NotFound) || names != nil {
				t.Errorf("Names = %v, %v; want NotFound", names, err)
			}
		})
	}
}

func TestEnvironmentSecretValidation(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	dev := tr.environment(t, "dev")
	const value = "refused-secret-value"
	stack.KeepSecret(value)
	for _, key := range []string{
		"", "lower_case", "1TOKEN", "_TOKEN", "A-B", "A B", "A=B", "A\nB", "TÖKEN", strings.Repeat("A", 101),
		"PATH", "HOME", "CI", "DEBUG", "DISPLAY", "HTTPS_PROXY", "TEST_WORKER_INDEX", "SSLKEYLOGFILE",
		"NODE_OPTIONS", "NODE_EXTRA_CA_CERTS", "LD_PRELOAD", "PLAYWRIGHT_BROWSERS_PATH", "PWDEBUG", "PW_TEST_REPORTER", "SELENIUM_REMOTE_URL",
		"EDGERUNNER_RUN_ID", "WEB_BASE_URL", "API_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CONFIG_DIR",
	} {
		t.Run("key "+key, func(t *testing.T) {
			wantViolation(t, dev.createSecret(t, key, value), "key", value)
		})
	}
	for _, key := range []string{"TOKEN", "TEST_USER", "USERNAME", "DB_PASSWORD", "A", "PATHS", "NODE", strings.Repeat("A", 100)} {
		dev.createSecret(t, key, value).Want(t, 201, nil)
	}
	for name, invalid := range map[string]string{"empty": "", "NUL": value + "\x00", "too long": strings.Repeat("ü", 8193)} {
		t.Run("value "+name, func(t *testing.T) {
			wantViolation(t, dev.createSecret(t, "NEW", invalid), "value", value)
			res := tr.srv.Do(t, "PATCH", dev.secretPath("TOKEN"), tr.account.AccessToken, map[string]string{"value": invalid})
			wantViolation(t, res, "value", value)
		})
	}
	dev.createSecret(t, "LONGEST", strings.Repeat("x", 16384)).Want(t, 201, nil)
	wantViolation(t, tr.srv.Do(t, "DELETE", dev.secretPath("%00"), tr.account.AccessToken, nil), "key")
}

func TestTargetEnvironmentAudit(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Frontend", "https://127.0.0.1:1/frontend.git", "")
	const secret, rotated, password = "audit-first-value", "audit-rotated-value", "audit-url-password"
	stack.KeepSecret(secret, rotated, password)
	since := support.AuditClock()

	dev := tr.environment(t, "dev")
	path := environmentsPath(tr.project) + "/" + dev.id
	do := func(method, path string, body any) support.Response {
		return tr.srv.Do(t, method, path, tr.account.AccessToken, body)
	}
	do("PATCH", path, map[string]any{"webBaseUrl": "https://qa:" + password + "@dev.acme.test"}).WantError(t, 400, "VALIDATION_FAILED")
	do("PATCH", path, map[string]any{"webBaseUrl": "https://new.acme.test", "isDefault": true}).Want(t, 200, nil)
	dev.mapBranch(t, repo.ID, "develop")
	do("DELETE", dev.mappingPath(repo.ID), nil).Want(t, 204, nil)
	dev.createSecret(t, "TOKEN", secret).Want(t, 201, nil)
	dev.createSecret(t, "NODE_OPTIONS", secret).WantError(t, 400, "VALIDATION_FAILED")
	do("PATCH", dev.secretPath("TOKEN"), map[string]string{"value": rotated}).Want(t, 200, nil)
	do("DELETE", dev.secretPath("TOKEN"), nil).Want(t, 204, nil)
	do("DELETE", path, nil).Want(t, 204, nil)

	type entry struct{ action, reason, target, details string }
	inProject := `"project_id": "` + tr.project.ID + `"`
	want := []entry{
		{"target_environment.create", "", dev.id, `{` + inProject + `, "name": "dev", "is_default": false, "web_base_url": "https://dev.acme.test", "api_base_url": "https://api.dev.acme.test/v1"}`},
		{"target_environment.update", "TARGET_ENVIRONMENT_INVALID_URL", dev.id, `{` + inProject + `, "changed": ["web_base_url"]}`},
		{"target_environment.update", "", dev.id, `{` + inProject + `, "changed": ["web_base_url", "is_default"], "web_base_url": "https://new.acme.test"}`},
		{"branch_mapping.set", "", dev.id, `{` + inProject + `, "repository_id": "` + repo.ID + `", "branch": "develop"}`},
		{"branch_mapping.delete", "", dev.id, `{` + inProject + `, "repository_id": "` + repo.ID + `"}`},
		{"environment_secret.create", "", dev.id, `{` + inProject + `, "name": "TOKEN"}`},
		{"environment_secret.create", "ENVIRONMENT_SECRET_KEY_RESERVED", dev.id, `{` + inProject + `, "name": "NODE_OPTIONS"}`},
		{"environment_secret.rotate", "", dev.id, `{` + inProject + `, "name": "TOKEN"}`},
		{"environment_secret.delete", "", dev.id, `{` + inProject + `, "name": "TOKEN"}`},
		{"target_environment.delete", "", dev.id, `{` + inProject + `}`},
	}
	var got []entry
	for _, e := range stack.State.AuditEvents(t, since) {
		if e.TargetType != "target_environment" {
			continue
		}
		if e.Actor != tr.account.ID || (e.Outcome == "success") != (e.Reason == "") {
			t.Errorf("%s by %s = %s %s", e.Action, e.Actor, e.Outcome, e.Reason)
		}
		got = append(got, entry{e.Action, e.Reason, e.Target, e.Details})
	}
	if len(got) != len(want) {
		t.Fatalf("audit events = %+v, want %+v", got, want)
	}
	for i, w := range want {
		g := got[i]
		if !sameJSON(t, g.details, w.details) {
			t.Errorf("%s details = %s, want %s", w.action, g.details, w.details)
		}
		if g.details, w.details = "", ""; g != w {
			t.Errorf("audit event %d = %+v, want %+v", i, g, w)
		}
	}
}
