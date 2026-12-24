// Package workspace assembles the directories that runners see and cleans
// them up. All of it lives under one root, which every process of the control
// plane shares:
//
//	<root>/executions/<Workspace ID>/qa            QA Assets
//	<root>/executions/<Workspace ID>/artifacts     output of Playwright
//	<root>/executions/<Workspace ID>/snapshots     the snapshots in use, a line each
//	<root>/snapshots/<repository ID>/<commit>/tree          files of the commit
//	<root>/snapshots/<repository ID>/<commit>/snapshot.json
//
// A runner mounts qa, artifacts and trees, never a directory above them. A
// snapshot never changes, so any number of runners share it.
package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"edgerunner/internal/biz"
)

const (
	executionsDir  = "executions"
	snapshotsDir   = "snapshots"
	referencesFile = "snapshots"
	treeDir        = "tree"
	detailsFile    = "snapshot.json"
	// temporaryPrefix marks snapshots that are being written or deleted.
	temporaryPrefix = "tmp-"
	// maxTemporaryAge is longer than writing a snapshot takes.
	maxTemporaryAge = 6 * time.Hour
	// maxAttempts is how often a snapshot is looked up while cleaning up
	// interferes.
	maxAttempts = 3
	// unprivilegedID is the user and group of runners when the control plane
	// is root.
	unprivilegedID = 1000
)

// CleanUpInterval is how often CleanUp should run.
const CleanUpInterval = 15 * time.Minute

// Snapshotter writes the files of a commit into a new directory.
type Snapshotter interface {
	Snapshot(ctx context.Context, repositoryID, commit, dir string, limits biz.SnapshotLimits) (omitted int, err error)
}

// AssetSource writes the latest QA Assets of a Project into an empty
// directory and returns their commit.
type AssetSource interface {
	CheckOut(ctx context.Context, projectID, dir string) (commitID string, err error)
}

// Workspaces creates and removes Workspaces.
type Workspaces struct {
	Root      string
	Snapshots Snapshotter
	Assets    AssetSource
	Limits    biz.SnapshotLimits
	// KeepSnapshots is how long a snapshot stays after its last use.
	KeepSnapshots time.Duration
	// MaxAge is when a Workspace counts as left behind by a crash. It must be
	// longer than any runner lives.
	MaxAge time.Duration
}

// snapshotDetails is what a snapshot's directory says about it.
type snapshotDetails struct {
	Omitted int `json:"omitted"`
}

// Prepare creates a Workspace with the latest QA Assets of the Project and a
// snapshot for every ref that has a commit. The caller has checked that the
// refs belong to the Project, and removes the Workspace. It returns
// biz.TrackedRepositoryNotSynced, biz.ErrUnknownRevision when a commit has
// vanished since it was resolved, and biz.ErrRepositoryTooLarge.
func (w *Workspaces) Prepare(ctx context.Context, projectID string, refs []biz.RepositoryRef) (biz.Workspace, error) {
	return w.prepare(ctx, uuid.NewString(), projectID, refs, w.Assets)
}

// PrepareRun creates the Workspace with the given ID, a UUID, for a run that
// does not read product code. Remove works with nothing but the ID, also in
// another process. assetsDir holds the QA Assets of an agent turn that are
// not committed yet, or is empty for the latest ones of the Project.
func (w *Workspaces) PrepareRun(ctx context.Context, id, projectID, assetsDir string) (biz.Workspace, error) {
	if uuid.Validate(id) != nil {
		return biz.Workspace{}, fmt.Errorf("invalid Workspace ID %q", id)
	}
	assets := w.Assets
	if assetsDir != "" {
		assets = workingCopy(assetsDir)
	}
	return w.prepare(ctx, id, projectID, nil, assets)
}

func (w *Workspaces) prepare(ctx context.Context, id, projectID string, refs []biz.RepositoryRef, assets AssetSource) (_ biz.Workspace, err error) {
	// Product code is not for other users of the host. Mounting a directory
	// below does not depend on this one's mode.
	if err := os.MkdirAll(w.Root, 0o700); err != nil {
		return biz.Workspace{}, err
	}
	dir := filepath.Join(w.Root, executionsDir, id)
	out := w.locate(id)
	for _, path := range []string{out.AssetsDir, out.ArtifactsDir} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			return biz.Workspace{}, err
		}
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, removeAll(dir))
		}
	}()

	names := map[string]bool{}
	var references strings.Builder
	for _, ref := range refs {
		if ref.Commit == "" {
			continue
		}
		if uuid.Validate(ref.RepositoryID) != nil || !commitID.MatchString(ref.Commit) {
			return biz.Workspace{}, fmt.Errorf("invalid commit %q of repository %q", ref.Commit, ref.RepositoryID)
		}
		out.Repositories = append(out.Repositories, biz.WorkspaceRepository{RepositoryRef: ref, Name: folderName(ref.RepositoryName, names),
			Dir: filepath.Join(w.Root, snapshotsDir, ref.RepositoryID, ref.Commit, treeDir)})
		fmt.Fprintf(&references, "%s/%s\n", ref.RepositoryID, ref.Commit)
	}
	// References come first: CleanUp may run between any two steps.
	if err := os.WriteFile(filepath.Join(dir, referencesFile), []byte(references.String()), 0o600); err != nil {
		return biz.Workspace{}, err
	}
	for i := range out.Repositories {
		r := &out.Repositories[i]
		if r.Omitted, err = w.snapshot(ctx, r.RepositoryRef); err != nil {
			return biz.Workspace{}, fmt.Errorf("snapshot of %q: %w", r.RepositoryName, err)
		}
	}
	if out.AssetsCommit, err = assets.CheckOut(ctx, projectID, out.AssetsDir); err != nil {
		return biz.Workspace{}, fmt.Errorf("check out QA Assets: %w", err)
	}
	if out.UserID, out.GroupID, err = handOver(out.AssetsDir, out.ArtifactsDir); err != nil {
		return biz.Workspace{}, err
	}
	return out, nil
}

// commitID matches a full commit ID, which is safe in a path.
var commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)

// unsafeCharacters are replaced in the folder names of repositories.
var unsafeCharacters = regexp.MustCompile(`[^a-z0-9._]+`)

// folderName makes a readable folder name of a repository's name that is not
// among taken, and adds it there.
func folderName(repository string, taken map[string]bool) string {
	name := strings.Trim(unsafeCharacters.ReplaceAllString(strings.ToLower(repository), "-"), "-.")
	if name == "" {
		name = "repository"
	}
	unique := name
	for i := 2; taken[unique]; i++ {
		unique = fmt.Sprintf("%s-%d", name, i)
	}
	taken[unique] = true
	return unique
}

// snapshot makes sure that the snapshot of a commit exists and stays for a
// while. It returns how many files it lacks.
func (w *Workspaces) snapshot(ctx context.Context, ref biz.RepositoryRef) (omitted int, err error) {
	parent := filepath.Join(w.Root, snapshotsDir, ref.RepositoryID)
	dir := filepath.Join(parent, ref.Commit)
	for range maxAttempts {
		// The time of the directory is that of its last use.
		now := time.Now()
		if err = os.Chtimes(dir, now, now); err == nil {
			var details snapshotDetails
			var data []byte
			if data, err = os.ReadFile(filepath.Join(dir, detailsFile)); err == nil {
				err = json.Unmarshal(data, &details)
				return details.Omitted, err
			}
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
		if err = w.create(ctx, ref, parent, dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
	}
	return 0, errors.Join(errors.New("the snapshot keeps disappearing"), err)
}

// create writes a snapshot and puts it at dir in one step. It is no error
// when another execution was faster.
func (w *Workspaces) create(ctx context.Context, ref biz.RepositoryRef, parent, dir string) (err error) {
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	temporary, err := os.MkdirTemp(parent, temporaryPrefix)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeAll(temporary)) }()
	omitted, err := w.Snapshots.Snapshot(ctx, ref.RepositoryID, ref.Commit, filepath.Join(temporary, treeDir), w.Limits)
	if err != nil {
		return err
	}
	details, err := json.Marshal(snapshotDetails{Omitted: omitted})
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(temporary, detailsFile), details, 0o600); err != nil {
		return err
	}
	if err := os.Rename(temporary, dir); err != nil {
		if _, statErr := os.Stat(dir); statErr != nil {
			return err
		}
	}
	return nil
}

// handOver returns the user a runner works as, and gives that user the
// directories. Only root can and must give them to somebody else.
func handOver(dirs ...string) (userID, groupID int, err error) {
	if os.Geteuid() != 0 {
		return os.Geteuid(), max(os.Getegid(), 1), nil
	}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			return os.Lchown(path, unprivilegedID, unprivilegedID)
		})
		if err != nil {
			return 0, 0, err
		}
	}
	return unprivilegedID, unprivilegedID, nil
}

// Find returns the ID and the directories of a Workspace that Prepare
// created, also in another process, or biz.NotFound.
func (w *Workspaces) Find(id string) (biz.Workspace, error) {
	if uuid.Validate(id) != nil {
		return biz.Workspace{}, biz.NotFound
	}
	found := w.locate(id)
	if _, err := os.Stat(found.AssetsDir); errors.Is(err, fs.ErrNotExist) {
		return biz.Workspace{}, biz.NotFound
	} else if err != nil {
		return biz.Workspace{}, err
	}
	return found, nil
}

// locate returns where the Workspace with the given ID has its directories.
func (w *Workspaces) locate(id string) biz.Workspace {
	dir := filepath.Join(w.Root, executionsDir, id)
	return biz.Workspace{ID: id, AssetsDir: filepath.Join(dir, "qa"), ArtifactsDir: filepath.Join(dir, "artifacts")}
}

// Remove deletes a Workspace after its runner is gone. Snapshots stay for
// the next one.
func (w *Workspaces) Remove(workspace biz.Workspace) error {
	if uuid.Validate(workspace.ID) != nil {
		return fmt.Errorf("invalid Workspace ID %q", workspace.ID)
	}
	return removeAll(filepath.Join(w.Root, executionsDir, workspace.ID))
}

// removeAll deletes dir, also when a runner took away the permission to list
// a directory in it. No runner may use it any more.
func removeAll(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if entry != nil && entry.IsDir() {
			return os.Chmod(path, 0o700)
		}
		return err
	})
	return errors.Join(err, os.RemoveAll(dir))
}

// CleanUp deletes the snapshots that nobody needed for a while and what
// crashed processes left. It is safe while other processes prepare
// Workspaces.
func (w *Workspaces) CleanUp(ctx context.Context) error {
	used, err := w.removeOldExecutions(ctx)
	if err != nil {
		return err
	}
	repositories, err := list(filepath.Join(w.Root, snapshotsDir))
	if err != nil {
		return err
	}
	var errs []error
	for _, repository := range repositories {
		parent := filepath.Join(w.Root, snapshotsDir, repository.Name())
		snapshots, err := list(parent)
		errs = append(errs, err)
		for _, snapshot := range snapshots {
			if err := ctx.Err(); err != nil {
				return errors.Join(append(errs, err)...)
			}
			if !used[repository.Name()+"/"+snapshot.Name()] {
				errs = append(errs, w.expire(parent, snapshot.Name()))
			}
		}
		_ = os.Remove(parent) // It fails unless the directory is empty.
	}
	return errors.Join(errs...)
}

// CleanUpJob returns the periodic job that runs CleanUp.
func (w *Workspaces) CleanUpJob() biz.PeriodicJob {
	return biz.PeriodicJob{Name: "workspaces.clean_up", Every: CleanUpInterval, Run: w.CleanUp}
}

// removeOldExecutions deletes Workspaces older than MaxAge and returns the
// snapshots that the others use.
func (w *Workspaces) removeOldExecutions(ctx context.Context) (used map[string]bool, err error) {
	executions, err := list(filepath.Join(w.Root, executionsDir))
	if err != nil {
		return nil, err
	}
	used = map[string]bool{}
	for _, execution := range executions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dir := filepath.Join(w.Root, executionsDir, execution.Name())
		if older(dir, w.MaxAge) {
			if err := removeAll(dir); err != nil {
				return nil, err
			}
			continue
		}
		references, err := os.ReadFile(filepath.Join(dir, referencesFile))
		if errors.Is(err, fs.ErrNotExist) {
			continue // Removed meanwhile, or so new that its snapshots are recent.
		}
		if err != nil {
			return nil, err
		}
		for snapshot := range strings.SplitSeq(string(references), "\n") {
			used[snapshot] = true
		}
	}
	return used, nil
}

// expire deletes an unused snapshot, or a temporary one, when it is old.
func (w *Workspaces) expire(parent, name string) error {
	dir := filepath.Join(parent, name)
	if strings.HasPrefix(name, temporaryPrefix) {
		if older(dir, maxTemporaryAge) {
			return removeAll(dir)
		}
		return nil
	}
	if !older(dir, w.KeepSnapshots) {
		return nil
	}
	// Prepare may have picked it up since. Out of the way nobody else can, so
	// a second look decides.
	aside := filepath.Join(parent, temporaryPrefix+uuid.NewString())
	if err := os.Rename(dir, aside); err != nil {
		return err
	}
	if !older(aside, w.KeepSnapshots) && os.Rename(aside, dir) == nil {
		return nil
	}
	return removeAll(aside)
}

// older reports whether the last change of dir was more than age ago. It is
// false for a directory that is gone.
func older(dir string, age time.Duration) bool {
	info, err := os.Stat(dir)
	return err == nil && time.Since(info.ModTime()) > age
}

// list returns the entries of dir, none when it does not exist.
func list(dir string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}
