// Package gitstore keeps the platform's Git repositories on disk: read-only
// mirrors of Tracked Repositories and the internal QA Asset repository of
// each Project. It uses go-git, so the server needs no git command and Git
// runs no hooks, helpers or submodules and reads no user configuration.
package gitstore

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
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

// template holds the files a new Project starts with.
//
//go:embed all:template
var template embed.FS

// Create creates the repository of a new Project with its first commit, which
// author makes. It leaves nothing behind when it fails.
func (a Assets) Create(projectID string, author biz.AssetAuthor) error {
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
	if err == nil {
		// Nobody else knows the Project yet, so there is nothing to lock.
		_, _, err = a.commitLocked(context.Background(), projectID, assetEntry{author: author, message: "Create QA Assets"}, addTemplate)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("create QA Asset repository: %w", err), os.RemoveAll(path))
	}
	return nil
}

func addTemplate(repo *git.Repository, files assetFiles) (assetFiles, error) {
	root, err := fs.Sub(template, "template")
	if err != nil {
		return nil, err
	}
	return files, fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		files[path], err = writeBlob(repo.Storer, content)
		return err
	})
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
