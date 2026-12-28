//go:build contract

package contract

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
	"edgerunner/tests/support"
)

// stage is a Project on a platform with real runners. Its API and its worker
// are separate processes, as in production.
type stage struct {
	stack       *support.Stack
	api, worker *support.Server
	engineer    support.Account
	// project is the path of the Project in the API.
	project     string
	environment string
}

// newStage returns a stage whose Target Environment has the given base URLs.
// Its runners may reach allowed. settings overrides the environment of the
// servers.
func newStage(t *testing.T, webURL, apiURL string, allowed []protocol.Destination, settings map[string]string) stage {
	t.Helper()
	networks := make([]string, len(allowed))
	for i, rule := range allowed {
		networks[i] = rule.String()
	}
	env := map[string]string{"RUNNER_EXECUTOR": "docker", "RUNNER_IMAGE": runnerImage, "RUNNER_NETWORK": dockerNetwork,
		"RUNNER_ALLOWED_NETWORKS": strings.Join(networks, ","), "DOCKER_HOST": os.Getenv("DOCKER_HOST")}
	for name, value := range settings {
		env[name] = value
	}
	s := stage{stack: support.NewStack(t, env)}
	s.worker, s.api = s.stack.Start(t, "worker"), s.stack.Start(t, "api")
	s.engineer = s.api.SignIn(t, biz.RoleQAEngineer)
	var created struct{ ID string }
	s.api.Do(t, "POST", "/api/v1/projects", s.engineer.AccessToken, map[string]string{"slug": "shop", "name": "Shop"}).Want(t, http.StatusCreated, &created)
	s.project = "/api/v1/projects/" + created.ID
	s.call(t, "POST", "/target-environments", map[string]string{"name": "dev", "webBaseUrl": webURL, "apiBaseUrl": apiURL}, http.StatusCreated, &created)
	s.environment = created.ID
	return s
}

// member shares the Project with a new Login Session of the account with role.
func (s stage) member(t *testing.T, role string) support.Account {
	t.Helper()
	account := s.api.SignIn(t, role)
	s.api.Share(t, strings.TrimPrefix(s.project, "/api/v1/projects/"), account)
	return account
}

// call sends a request about the Project and requires its status.
func (s stage) call(t *testing.T, method, path string, body any, status int, out any) {
	t.Helper()
	s.api.Do(t, method, s.project+path, s.engineer.AccessToken, body).Want(t, status, out)
}

func (s stage) addSecret(t *testing.T, key, value string) {
	t.Helper()
	s.stack.KeepSecret(value)
	s.call(t, "POST", "/target-environments/"+s.environment+"/secrets", map[string]string{"key": key, "value": value}, http.StatusCreated, nil)
}

func (s stage) addTestSpec(t *testing.T, path, content string) {
	t.Helper()
	s.call(t, "POST", "/qa-assets/file", map[string]string{"path": path, "content": content}, http.StatusCreated, nil)
}

// testRun is a Test Run as the API returns it.
type testRun struct {
	ID, Status, Mode, Preview string
	Failure                   *struct{ Code, Message, Detail string }
	Counts                    struct{ Total, Passed, Failed, Skipped, Flaky int }
	FinishedAt                *time.Time
	OmittedArtifacts          []struct{ Name, Reason string }
}

// launch starts a Test Run. selection adds to the request.
func (s stage) launch(t *testing.T, mode biz.PlaywrightMode, selection map[string]any) testRun {
	t.Helper()
	body := map[string]any{"targetEnvironmentId": s.environment, "mode": mode}
	for name, value := range selection {
		body[name] = value
	}
	var launched testRun
	s.call(t, "POST", "/test-runs", body, http.StatusCreated, &launched)
	return launched
}

// await polls a Test Run until done accepts it.
func (s stage) await(t *testing.T, id string, done func(testRun) bool) testRun {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Minute); ; time.Sleep(100 * time.Millisecond) {
		var current testRun
		s.call(t, "GET", "/test-runs/"+id, nil, http.StatusOK, &current)
		if done(current) {
			return current
		}
		if current.FinishedAt != nil || time.Now().After(deadline) {
			t.Fatalf("test run = %+v, %+v\n%s", current, current.Failure, s.worker.Logs())
		}
	}
}

func finished(r testRun) bool { return r.FinishedAt != nil }

// statuses returns the status of the run's tests by title.
func (s stage) statuses(t *testing.T, id string) map[string]string {
	t.Helper()
	var page struct {
		Items []struct{ Title, Status, Error string }
	}
	s.call(t, "GET", "/test-runs/"+id+"/results?limit=100", nil, http.StatusOK, &page)
	statuses := map[string]string{}
	for _, result := range page.Items {
		statuses[result.Title] = result.Status
		if result.Error != "" {
			t.Logf("%s: %s", result.Title, result.Error)
		}
	}
	return statuses
}

// artifact is a stored Test Artifact with its content.
type artifact struct {
	ID, Kind, Name string
	content        []byte
}

// artifacts downloads the Test Artifacts of a run.
func (s stage) artifacts(t *testing.T, id string) []artifact {
	t.Helper()
	var list []artifact
	s.call(t, "GET", "/test-runs/"+id+"/artifacts", nil, http.StatusOK, &list)
	for i := range list {
		list[i].content = s.download(t, list[i].ID, list[i].Name)
	}
	return list
}

func (s stage) download(t *testing.T, id, name string) []byte {
	t.Helper()
	res := s.api.Do(t, "GET", "/api/v1/artifacts/"+id+"/files/"+url.PathEscape(name), s.engineer.AccessToken, nil)
	res.Want(t, http.StatusOK, nil)
	return res.Body
}
