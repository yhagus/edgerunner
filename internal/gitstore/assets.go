// Package gitstore keeps the platform's Git repositories on disk: read-only
// mirrors of Tracked Repositories and the internal QA Asset repository of
// each Project. It uses go-git, so the server needs no git command and Git
// runs no hooks, helpers or submodules and reads no user configuration.
package gitstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"

	"edgerunner/internal/biz"
)

// assetBranch is the only branch of a QA Asset repository.
const assetBranch = "main"

// Assets holds one bare repository per Project under Root. Its history is a
// single line of commits on the main branch.
type Assets struct {
	Root string
	// Lock runs critical while nobody else, in any process, changes or
	// deletes the repository of the Project. Only changes need it.
	Lock func(ctx context.Context, projectID string, critical func(ctx context.Context) error) error
}

// Create creates the repository of a new Project. It leaves nothing behind
// when it fails.
func (a Assets) Create(projectID string) error {
	path := filepath.Join(a.Root, projectID)
	if err := os.MkdirAll(a.Root, 0o700); err != nil {
		return fmt.Errorf("create QA Asset root: %w", err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		return fmt.Errorf("create QA Asset repository: %w", err)
	}
	_, err := git.PlainInitWithOptions(path, &git.PlainInitOptions{
		Bare: true, InitOptions: git.InitOptions{DefaultBranch: plumbing.NewBranchReferenceName(assetBranch)},
	})
	if err != nil {
		return errors.Join(fmt.Errorf("create QA Asset repository: %w", err), os.RemoveAll(path))
	}
	return nil
}

// Open returns the repository of the Project, or biz.NotFound. Open it anew
// for each operation: the result is not safe for concurrent use.
func (a Assets) Open(projectID string) (*git.Repository, error) {
	repo, err := git.PlainOpen(filepath.Join(a.Root, projectID))
	if errors.Is(err, git.ErrRepositoryNotExists) {
		return nil, biz.NotFound
	}
	return repo, err
}

// Remove deletes the repository of a deleted Project.
func (a Assets) Remove(projectID string) error {
	return os.RemoveAll(filepath.Join(a.Root, projectID))
}
