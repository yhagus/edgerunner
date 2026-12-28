package platform_test

import (
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// syncTimeout is ample for syncing a tiny repository on a busy machine.
const syncTimeout = 30 * time.Second

// trackedRepository is a Tracked Repository as the API returns it.
type trackedRepository struct {
	ID, Name, RemoteURL, GitCredentialID string
	SyncStatus                           string
	SyncError                            *struct{ Code, Message string }
	DefaultBranch, LastSyncedCommit      string
	LastSyncedAt                         *time.Time
	SSHHostKeyFingerprint                string
}

// tracker manages the Tracked Repositories of one Project.
type tracker struct {
	srv     *support.Server
	account support.Account
	project project
	path    string
}

func newTracker(t *testing.T, srv *support.Server) tracker {
	t.Helper()
	tr := tracker{srv: srv, account: srv.SignIn(t, biz.RoleQAEngineer)}
	srv.Do(t, "POST", "/api/v1/projects", tr.account.AccessToken, map[string]string{"slug": "rights", "name": "Rights"}).Want(t, 201, &tr.project)
	tr.path = "/api/v1/projects/" + tr.project.ID + "/tracked-repositories"
	return tr
}

// member shares the Project with account and returns it.
func (tr tracker) member(t *testing.T, account support.Account) support.Account {
	t.Helper()
	tr.srv.Share(t, tr.project.ID, account)
	return account
}

func (tr tracker) do(t *testing.T, method, path string, body any) support.Response {
	t.Helper()
	return tr.srv.Do(t, method, tr.path+path, tr.account.AccessToken, body)
}

// register creates a Tracked Repository, which also starts its first sync.
func (tr tracker) register(t *testing.T, name, remoteURL, credentialID string) trackedRepository {
	t.Helper()
	var r trackedRepository
	tr.do(t, "POST", "", map[string]string{"name": name, "remoteUrl": remoteURL, "gitCredentialId": credentialID}).Want(t, 201, &r)
	return r
}

// token stores an access token for the host of remoteURL.
func (tr tracker) token(t *testing.T, remoteURL, secret string) string {
	t.Helper()
	u, err := url.Parse(remoteURL)
	if err != nil {
		t.Fatal(err)
	}
	return tr.credential(t, map[string]string{"kind": "https_token", "host": u.Host, "secret": secret})
}

func (tr tracker) key(t *testing.T, privateKey string) string {
	t.Helper()
	return tr.credential(t, map[string]string{"kind": "ssh_key", "secret": privateKey})
}

func (tr tracker) credential(t *testing.T, body map[string]string) string {
	t.Helper()
	body["name"] = body["kind"] + " " + uuid.NewString()
	var c gitCredential
	tr.srv.Do(t, "POST", "/api/v1/git-credentials", tr.account.AccessToken, body).Want(t, 201, &c)
	return c.ID
}

func (tr tracker) sync(t *testing.T, id string) {
	t.Helper()
	tr.do(t, "POST", "/"+id+"/sync", nil).Want(t, http.StatusAccepted, nil)
}

// await polls the repository until done accepts it.
func (tr tracker) await(t *testing.T, id string, done func(trackedRepository) bool) trackedRepository {
	t.Helper()
	read := func() (r trackedRepository) {
		tr.do(t, "GET", "/"+id, nil).Want(t, 200, &r)
		return r
	}
	return support.Await(t, syncTimeout, read, done,
		func(r trackedRepository) string {
			return fmt.Sprintf("repository stays %+v with error %+v", r, r.SyncError)
		})
}

func syncedAt(commit string) func(trackedRepository) bool {
	return func(r trackedRepository) bool { return r.SyncStatus == "synced" && r.LastSyncedCommit == commit }
}

func failedWith(code string) func(trackedRepository) bool {
	return func(r trackedRepository) bool {
		return r.SyncStatus == "failed" && r.SyncError != nil && r.SyncError.Code == code && r.SyncError.Message != ""
	}
}

// mirror returns the bare repository that holds the local copy.
func mirror(stack *support.Stack, id string) string {
	return filepath.Join(stack.Env["GIT_MIRROR_ROOT"], id, "current")
}

// localRemotes accepts the remotes of these tests and leaves periodic syncs to the
// tests that shorten the interval.
var localRemotes = map[string]string{"GIT_ALLOW_LOCAL_REMOTES": "true"}

func TestTrackedRepositorySync(t *testing.T) {
	t.Parallel()
	web, api := support.NewRemote(t), support.NewRemote(t)
	first := web.Commit(t, "main", "index.html", "v1")
	web.Tag(t, "v1.0")
	web.Commit(t, "feature/login", "login.html", "draft")
	backend := api.Commit(t, "main", "main.go", "package main")

	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	repo, other := tr.register(t, "Web", web.URL, ""), tr.register(t, "API", api.URL, "")
	got := tr.await(t, repo.ID, syncedAt(first))
	tr.await(t, other.ID, syncedAt(backend))
	if got.DefaultBranch != "main" || got.LastSyncedAt == nil || time.Since(*got.LastSyncedAt).Abs() > time.Minute || got.SyncError != nil {
		t.Errorf("synced repository = %+v", got)
	}
	var list []trackedRepository
	tr.do(t, "GET", "", nil).Want(t, 200, &list)
	if len(list) != 2 || list[0].Name != "API" || list[1].Name != "Web" {
		t.Errorf("repositories = %+v, want API and Web", list)
	}

	// The remote moves on: a new commit, a rewritten branch and removed ones.
	support.Git(t, web.Dir, "branch", "--force", "feature/login", first)
	support.Git(t, web.Dir, "tag", "--delete", "v1.0")
	second := web.Commit(t, "main", "index.html", "v2")
	web.Commit(t, "release", "notes.txt", "notes")
	tr.sync(t, repo.ID)
	tr.await(t, repo.ID, syncedAt(second))
	const format = "--format=%(objectname) %(refname)"
	path := mirror(stack, repo.ID)
	if refs, want := support.Git(t, path, "for-each-ref", format), support.Git(t, web.Dir, "for-each-ref", format); refs != want {
		t.Errorf("mirror refs:\n%s\nwant\n%s", refs, want)
	}
	support.Git(t, path, "fsck", "--strict")
	if content := support.Git(t, path, "show", "HEAD:index.html"); content != "v2" {
		t.Errorf("index.html = %q, want v2", content)
	}
	if config, err := os.ReadFile(filepath.Join(path, "config")); err != nil || strings.Contains(string(config), "remote") {
		t.Errorf("mirror configuration names its remote: %s, %v", config, err)
	}
}

func TestFailedSyncKeepsThePreviousState(t *testing.T) {
	t.Parallel()
	remote, healthy := support.NewRemote(t), support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Web", remote.URL, "")
	tr.await(t, repo.ID, syncedAt(commit))

	if err := os.Rename(remote.Dir, remote.Dir+".moved"); err != nil {
		t.Fatal(err)
	}
	tr.sync(t, repo.ID)
	got := tr.await(t, repo.ID, failedWith("REPOSITORY_NOT_FOUND"))
	if got.LastSyncedCommit != commit || support.Git(t, mirror(stack, repo.ID), "rev-parse", "HEAD") != commit {
		t.Errorf("state after a failure = %+v, want %s readable", got, commit)
	}
	down := tr.register(t, "Down", "https://127.0.0.1:1/web.git", "")
	tr.await(t, down.ID, failedWith("REMOTE_UNREACHABLE"))
	empty := tr.register(t, "Empty", healthy.URL, "")
	tr.await(t, empty.ID, failedWith("REPOSITORY_EMPTY"))
	commit = healthy.Commit(t, "main", "b.txt", "b")
	tr.sync(t, empty.ID)
	tr.await(t, empty.ID, syncedAt(commit))
}

func TestPeriodicSync(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "1")
	stack := support.NewStack(t, with(localRemotes, map[string]string{"GIT_SYNC_INTERVAL": "1s"}))
	// API and worker run apart, the way a deployment scales them.
	stack.Start(t, "worker")
	tr := newTracker(t, stack.Start(t, "api"))
	broken := tr.register(t, "Broken", remote.URL+".missing", "")
	repo := tr.register(t, "Web", remote.URL, "")
	tr.await(t, repo.ID, syncedAt(commit))

	// It is the work of the system, which needs nobody who may sync.
	owner, admin := tr.account, tr.srv.SignIn(t, biz.RoleAdmin)
	tr.account = tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))
	tr.srv.Do(t, "DELETE", "/api/v1/users/"+owner.ID, admin.AccessToken, nil).Want(t, 204, nil)
	commit = remote.Commit(t, "main", "a.txt", "2")
	tr.await(t, repo.ID, syncedAt(commit))
	tr.await(t, broken.ID, failedWith("REPOSITORY_NOT_FOUND"))
}

func TestSyncOverHTTPS(t *testing.T) {
	t.Parallel()
	const token = "glpat-correctAccessToken"
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	remoteURL, caFile := remote.ServeHTTPS(t, "git", token)
	stack := support.NewStack(t, with(localRemotes, map[string]string{"GIT_CA_FILE": caFile}))
	stack.KeepSecret(token, "glpat-revokedAccessToken")
	tr := newTracker(t, stack.Start(t))
	good, bad := tr.token(t, remoteURL, token), tr.token(t, remoteURL, "glpat-revokedAccessToken")

	repo := tr.register(t, "Web", remoteURL, bad)
	failed := tr.await(t, repo.ID, failedWith("AUTHENTICATION_FAILED"))
	if strings.Contains(failed.SyncError.Message, "glpat") {
		t.Errorf("error repeats the token: %s", failed.SyncError.Message)
	}
	tr.do(t, "PATCH", "/"+repo.ID, map[string]string{"gitCredentialId": good}).Want(t, 200, nil)
	tr.await(t, repo.ID, syncedAt(commit))
	support.Git(t, mirror(stack, repo.ID), "fsck", "--strict")

	// Without the private authority, the certificate is not trusted.
	strict := support.NewStack(t, localRemotes)
	other := newTracker(t, strict.Start(t))
	other.await(t, other.register(t, "Web", remoteURL, "").ID, failedWith("CERTIFICATE_UNTRUSTED"))
}

func TestSyncOverSSH(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	key, foreign := newSSHKey(t, ""), newSSHKey(t, "")
	host := support.StartSSHHost(t, key)
	stack := support.NewStack(t, localRemotes)
	keepLines(stack, key)
	keepLines(stack, foreign)
	tr := newTracker(t, stack.Start(t))
	deploy := tr.key(t, key)

	remoteURL := "ssh://git@" + host.Addr + remote.Dir
	repo := tr.register(t, "Web", remoteURL, deploy)
	got := tr.await(t, repo.ID, syncedAt(commit))
	if want := ssh.FingerprintSHA256(host.HostKey()); got.SSHHostKeyFingerprint != want {
		t.Errorf("host key fingerprint = %q, want %q", got.SSHHostKeyFingerprint, want)
	}
	missing := tr.register(t, "Missing", remoteURL+".missing", deploy)
	tr.await(t, missing.ID, failedWith("REPOSITORY_NOT_FOUND"))

	commit = remote.Commit(t, "main", "a.txt", "b")
	tr.sync(t, repo.ID)
	tr.await(t, repo.ID, syncedAt(commit))
	host.ChangeHostKey(t)
	tr.sync(t, repo.ID)
	tr.await(t, repo.ID, failedWith("SSH_HOST_KEY_CHANGED"))

	refused := tr.register(t, "Refused", remoteURL, tr.key(t, foreign+"\n"))
	tr.await(t, refused.ID, failedWith("AUTHENTICATION_FAILED"))
}

func TestSyncTrustsOnlyKnownHosts(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	key := newSSHKey(t, "")
	known, unknown := support.StartSSHHost(t, key), support.StartSSHHost(t, key)
	file := filepath.Join(t.TempDir(), "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize(known.Addr)}, known.HostKey())
	if err := os.WriteFile(file, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stack := support.NewStack(t, with(localRemotes, map[string]string{"GIT_SSH_KNOWN_HOSTS": file}))
	tr := newTracker(t, stack.Start(t))
	deploy := tr.key(t, key)
	tr.await(t, tr.register(t, "Known", "ssh://git@"+known.Addr+remote.Dir, deploy).ID, syncedAt(commit))
	tr.await(t, tr.register(t, "Unknown", "ssh://git@"+unknown.Addr+remote.Dir, deploy).ID, failedWith("SSH_HOST_UNKNOWN"))
}

// TestStalledRemote registers a host that accepts connections and stays
// silent. Its sync must neither delay the others nor a shutdown.
func TestStalledRemote(t *testing.T) {
	t.Parallel()
	silent := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(silent.Close)
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: silent.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	stack := support.NewStack(t, with(localRemotes, map[string]string{"GIT_CA_FILE": caFile, "GIT_SYNC_TIMEOUT": "3s"}))
	srv := stack.Start(t)
	tr := newTracker(t, srv)
	stalled := tr.register(t, "Stalled", silent.URL+"/web.git", "")
	tr.await(t, stalled.ID, func(r trackedRepository) bool { return r.SyncStatus == "syncing" })
	tr.sync(t, stalled.ID) // Runs once the current sync is over.
	tr.await(t, tr.register(t, "Web", remote.URL, "").ID, syncedAt(commit))
	if r := tr.await(t, stalled.ID, func(r trackedRepository) bool { return r.SyncError != nil }); r.SyncError.Code != "TIMED_OUT" {
		t.Errorf("sync error = %+v, want TIMED_OUT", r.SyncError)
	}
	tr.await(t, stalled.ID, func(r trackedRepository) bool { return r.SyncStatus == "syncing" })

	// The outcome for a replaced remote is dropped, and the new one follows.
	moved := tr.register(t, "Moved", silent.URL+"/old.git", "")
	tr.await(t, moved.ID, func(r trackedRepository) bool { return r.SyncStatus == "syncing" })
	tr.do(t, "PATCH", "/"+moved.ID, map[string]string{"remoteUrl": remote.URL}).Want(t, 200, nil)
	if r := tr.await(t, moved.ID, func(r trackedRepository) bool { return r.SyncError != nil || r.SyncStatus == "synced" }); r.SyncError != nil {
		t.Errorf("error of the replaced remote is recorded: %+v", r.SyncError)
	}

	tr.sync(t, stalled.ID)
	tr.await(t, stalled.ID, func(r trackedRepository) bool { return r.SyncStatus == "syncing" })
	started := time.Now()
	srv.Stop(t)
	if elapsed := time.Since(started); elapsed > 2500*time.Millisecond {
		t.Errorf("shutdown waited %v for a stalled sync", elapsed)
	}
	// The interrupted sync let go of its repository and runs again.
	tr.srv = stack.Start(t)
	tr.await(t, stalled.ID, func(r trackedRepository) bool { return r.SyncStatus == "syncing" })
}

func TestTrackedRepositoryValidation(t *testing.T) {
	t.Parallel()
	stack := support.NewStack(t, nil)
	stack.KeepSecret("s3cretInTheURL")
	tr := newTracker(t, stack.Start(t))
	token, key := tr.token(t, "https://127.0.0.1:1", "ghp_accessToken"), tr.key(t, newSSHKey(t, ""))
	const unknown = "01930000-0000-7000-8000-000000000009"
	field := func(t *testing.T, res support.Response) string {
		t.Helper()
		var problem struct{ Details []struct{ Field string } }
		res.WantError(t, 400, "VALIDATION_FAILED")
		res.Want(t, 400, &problem)
		if len(problem.Details) != 1 {
			t.Fatalf("details = %+v, want one field", problem.Details)
		}
		return problem.Details[0].Field
	}
	for _, remoteURL := range []string{
		"file:///etc/repo.git", "/etc/repo.git", "repo.git", "http://git.acme.internal/web.git", "git://git.acme.internal/web.git",
		"ext::sh -c true", "a@ext::sh", "https://bot:s3cretInTheURL@git.acme.internal/web.git", "https://bot@git.acme.internal/web.git",
		"https://git.acme.internal/web.git?x=1", "https://git.acme.internal/", "https:///web.git", "https://-oProxyCommand=x/web.git",
		"ssh://git.acme.internal/web.git", "ssh://git:s3cretInTheURL@git.acme.internal/web.git", "ssh://-oProxyCommand=x@git.acme.internal/web.git",
		"git@-oProxyCommand=x:web.git", "git@git.acme.internal:-upload", "--upload-pack=touch", "https://git.acme.internal/web git", "https://git.acme.internal/web\n.git",
	} {
		body := map[string]string{"name": "Web", "remoteUrl": remoteURL}
		if got := field(t, tr.do(t, "POST", "", body)); got != "remoteUrl" {
			t.Errorf("%q blames %s, want remoteUrl", remoteURL, got)
		}
	}
	for name, body := range map[string]map[string]string{
		"SSH without a key":    {"remoteUrl": "git@git.acme.internal:web.git"},
		"SSH with a token":     {"remoteUrl": "git@git.acme.internal:web.git", "gitCredentialId": token},
		"https with a key":     {"remoteUrl": "https://git.acme.internal/web.git", "gitCredentialId": key},
		"token of a host":      {"remoteUrl": "https://git.acme.internal/web.git", "gitCredentialId": token},
		"unknown credential":   {"remoteUrl": "https://git.acme.internal/web.git", "gitCredentialId": unknown},
		"malformed credential": {"remoteUrl": "https://git.acme.internal/web.git", "gitCredentialId": "GitHub"},
	} {
		body["name"] = "Web"
		if got := field(t, tr.do(t, "POST", "", body)); got != "gitCredentialId" {
			t.Errorf("%s blames %s, want gitCredentialId", name, got)
		}
	}

	valid := map[string]string{"name": "Web", "remoteUrl": "https://127.0.0.1:1/web.git", "gitCredentialId": token}
	var repo trackedRepository
	tr.do(t, "POST", "", valid).Want(t, 201, &repo)
	tr.do(t, "POST", "", valid).WantError(t, 409, "TRACKED_REPOSITORY_NAME_TAKEN")
	if got := field(t, tr.do(t, "PATCH", "/"+repo.ID, map[string]string{"remoteUrl": "git@git.acme.internal:web.git"})); got != "gitCredentialId" {
		t.Errorf("new protocol blames %s, want gitCredentialId", got)
	}
	tr.await(t, repo.ID, failedWith("REMOTE_FORBIDDEN"))

	missing := "/api/v1/projects/" + unknown + "/tracked-repositories"
	tr.srv.Do(t, "GET", missing, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	tr.srv.Do(t, "POST", missing, tr.account.AccessToken, valid).WantError(t, 404, "NOT_FOUND")
	tr.srv.Do(t, "GET", missing+"/"+repo.ID, tr.account.AccessToken, nil).WantError(t, 404, "NOT_FOUND")
	tr.srv.Do(t, "GET", "/api/v1/projects/rights/tracked-repositories", tr.account.AccessToken, nil).WantError(t, 400, "BAD_REQUEST")
}

func TestTrackedRepositoryChanges(t *testing.T) {
	t.Parallel()
	old, moved := support.NewRemote(t), support.NewRemote(t)
	first, second := old.Commit(t, "main", "a.txt", "old"), moved.Commit(t, "trunk", "a.txt", "new")
	support.Git(t, moved.Dir, "symbolic-ref", "HEAD", "refs/heads/trunk")
	remoteURL, caFile := moved.ServeHTTPS(t, "git", "ghp_accessToken")
	stack := support.NewStack(t, with(localRemotes, map[string]string{"GIT_CA_FILE": caFile}))
	tr := newTracker(t, stack.Start(t))
	repo := tr.register(t, "Web", old.URL, "")
	tr.await(t, repo.ID, syncedAt(first))

	// A form that sends the remote unchanged keeps the sync state.
	var renamed trackedRepository
	tr.do(t, "PATCH", "/"+repo.ID, map[string]string{"name": "Frontend", "remoteUrl": old.URL, "gitCredentialId": ""}).Want(t, 200, &renamed)
	if renamed.Name != "Frontend" || !syncedAt(first)(renamed) {
		t.Errorf("renamed repository = %+v, want it still synced at %s", renamed, first)
	}

	token := tr.token(t, remoteURL, "ghp_accessToken")
	tr.do(t, "PATCH", "/"+repo.ID, map[string]string{"remoteUrl": remoteURL, "gitCredentialId": token}).Want(t, 200, nil)
	if got := tr.await(t, repo.ID, syncedAt(second)); got.DefaultBranch != "trunk" {
		t.Errorf("default branch = %q, want trunk", got.DefaultBranch)
	}
	if refs := support.Git(t, mirror(stack, repo.ID), "for-each-ref", "--format=%(refname)"); refs != "refs/heads/trunk" {
		t.Errorf("refs = %q, want only the new remote's", refs)
	}

	credential := "/api/v1/git-credentials/" + token
	tr.srv.Do(t, "DELETE", credential, tr.account.AccessToken, nil).WantError(t, 409, "GIT_CREDENTIAL_IN_USE")
	tr.do(t, "PATCH", "/"+repo.ID, map[string]string{"gitCredentialId": ""}).Want(t, 200, nil)
	tr.await(t, repo.ID, failedWith("AUTHENTICATION_FAILED"))
	tr.srv.Do(t, "DELETE", credential, tr.account.AccessToken, nil).Want(t, 204, nil)

	viewer := tr
	viewer.account = tr.member(t, tr.srv.SignIn(t, biz.RoleViewer))
	viewer.do(t, "GET", "", nil).Want(t, 200, nil)
	viewer.do(t, "GET", "/"+repo.ID, nil).Want(t, 200, nil)
	viewer.do(t, "POST", "/"+repo.ID+"/sync", nil).WantError(t, 403, "AUTH_FORBIDDEN")
}

func TestDeletionRemovesMirrors(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	commit := remote.Commit(t, "main", "a.txt", "a")
	stack := support.NewStack(t, localRemotes)
	tr := newTracker(t, stack.Start(t))
	web, api := tr.register(t, "Web", remote.URL, ""), tr.register(t, "API", remote.URL, "")
	tr.await(t, web.ID, syncedAt(commit))
	tr.await(t, api.ID, syncedAt(commit))
	mirrors := func() int {
		t.Helper()
		entries, err := os.ReadDir(stack.Env["GIT_MIRROR_ROOT"])
		if err != nil {
			t.Fatal(err)
		}
		return len(entries)
	}
	tr.do(t, "DELETE", "/"+web.ID, nil).Want(t, 204, nil)
	tr.do(t, "GET", "/"+web.ID, nil).WantError(t, 404, "NOT_FOUND")
	tr.do(t, "POST", "/"+web.ID+"/sync", nil).WantError(t, 404, "NOT_FOUND")
	if n := mirrors(); n != 1 {
		t.Errorf("%d mirrors after deleting a repository, want 1", n)
	}
	tr.srv.Do(t, "DELETE", "/api/v1/projects/"+tr.project.ID, tr.account.AccessToken, nil).Want(t, 204, nil)
	if n := mirrors(); n != 0 {
		t.Errorf("%d mirrors after deleting the Project, want none", n)
	}
}
