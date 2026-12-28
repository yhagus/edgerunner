package gitstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/google/uuid"

	"edgerunner/internal/biz"
)

const (
	// maxAssetFiles is how many files the QA Assets of a Project may have.
	maxAssetFiles = 5000
	// maxAssetMessage cuts the text of a message, in characters. Reverts of
	// reverts could make it grow without end.
	maxAssetMessage = 2000

	platformName  = "Edgerunner"
	platformEmail = "platform@users.invalid"
	// authorDomain follows the user ID in an author's address. Names change
	// and email addresses are personal data, so only the ID identifies.
	authorDomain = "@users.invalid"
)

// Lines of the last paragraph of every commit message.
const (
	actorTrailer  = "Actor-Id: "
	revertTrailer = "Reverts-Commit: "
	// threadTrailer is only in the agent turns of earlier versions, whose
	// message quotes the prompt. See publicMessage.
	threadTrailer = "Chat-Thread-Id: "
)

// agentTurnMessage describes every agent turn. The history is shared and the
// Chat Thread is private, so it tells nothing about the conversation.
const agentTurnMessage = "Agent turn"

// assetFiles maps the path of each file to its content.
type assetFiles map[string]plumbing.Hash

// assetEntry describes a commit to make.
type assetEntry struct {
	author  biz.AssetAuthor
	message string
	// reverts is the commit that this one undoes, or zero.
	reverts plumbing.Hash
}

// assetEdit returns what becomes of files, which it may modify. Contents go
// into repo. Without commits there are no files yet.
type assetEdit func(repo *git.Repository, files assetFiles) (assetFiles, error)

// commit applies edit to the latest files of the Project and commits the
// result. When the files stay the same, it returns the latest commit and
// created is false.
func (a Assets) commit(ctx context.Context, projectID string, entry assetEntry, edit assetEdit) (commitID plumbing.Hash, created bool, err error) {
	err = a.Lock(ctx, projectID, func(ctx context.Context) (err error) {
		commitID, created, err = a.commitLocked(ctx, projectID, entry, edit)
		return err
	})
	return commitID, created, err
}

// commitLocked is commit for a caller that holds the lock.
func (a Assets) commitLocked(ctx context.Context, projectID string, entry assetEntry, edit assetEdit) (commitID plumbing.Hash, created bool, err error) {
	message, err := entry.text()
	if err != nil {
		return plumbing.ZeroHash, false, err
	}
	repo, err := a.Open(projectID)
	if err != nil {
		return plumbing.ZeroHash, false, err
	}
	head, err := headCommit(repo)
	if err != nil {
		return plumbing.ZeroHash, false, err
	}
	files, err := readFiles(repo, head)
	if err != nil {
		return plumbing.ZeroHash, false, err
	}
	count := len(files)
	if files, err = edit(repo, files); err != nil {
		return plumbing.ZeroHash, false, err
	}
	if len(files) > maxAssetFiles && len(files) > count {
		return plumbing.ZeroHash, false, biz.AssetLimitReached
	}
	tree, err := writeTree(repo.Storer, files)
	if err != nil {
		return plumbing.ZeroHash, false, fmt.Errorf("write QA Asset tree: %w", err)
	}
	if same, err := hasTree(repo, head, tree); err != nil || same {
		return head, false, err
	}
	now := time.Now().UTC()
	c := object.Commit{TreeHash: tree, Message: message,
		Author:    object.Signature{Name: signatureName(entry.author.Name), Email: entry.author.UserID + authorDomain, When: now},
		Committer: object.Signature{Name: platformName, Email: platformEmail, When: now}}
	if !head.IsZero() {
		c.ParentHashes = []plumbing.Hash{head}
	}
	commitID, err = writeObject(repo.Storer, &c)
	if err != nil {
		return plumbing.ZeroHash, false, fmt.Errorf("write QA Asset commit: %w", err)
	}
	if err := a.moveHead(ctx, projectID, head, commitID); err != nil {
		return plumbing.ZeroHash, false, err
	}
	return commitID, true, nil
}

// text returns the commit message. Its last paragraph is always written
// here, so nothing in the user's text can pass for it.
func (e assetEntry) text() (string, error) {
	trailers := []string{actorTrailer + e.author.UserID}
	if !e.reverts.IsZero() {
		trailers = append(trailers, revertTrailer+e.reverts.String())
	}
	if err := uuid.Validate(e.author.UserID); err != nil {
		return "", fmt.Errorf("attribute QA Asset change: %w", err)
	}
	message := strings.Map(func(r rune) rune {
		if r != '\n' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(e.message, ""))
	if runes := []rune(message); len(runes) > maxAssetMessage {
		message = string(runes[:maxAssetMessage])
	}
	if message = strings.TrimSpace(message); message == "" {
		message = "Change QA Assets"
	}
	return message + "\n\n" + strings.Join(trailers, "\n") + "\n", nil
}

// signatureName removes what could end the name inside a commit header.
func signatureName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '<' || r == '>' || unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))
	if name = strings.TrimSpace(name); name == "" {
		return "Unknown"
	}
	return name
}

// moveHead makes the commit to the latest one, if from still is. The caller holds the lock; the
// comparison still catches a lock that was lost. Readers see the old or the
// new commit, also when the process dies half-way.
func (a Assets) moveHead(ctx context.Context, projectID string, from, to plumbing.Hash) (err error) {
	dir := filepath.Join(a.Root, projectID)
	next, err := os.CreateTemp(dir, "next-main-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(next.Name()))
		}
	}()
	_, err = next.WriteString(to.String() + "\n")
	if err = errors.Join(err, next.Sync(), next.Close()); err != nil {
		return err
	}
	repo, err := a.Open(projectID)
	if err != nil {
		return err
	}
	head, err := headCommit(repo)
	if err != nil {
		return err
	}
	if head != from {
		return errors.New("QA Assets changed by a process without the lock")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(next.Name(), filepath.Join(dir, "refs", "heads", assetBranch))
}

// headCommit returns the latest commit, or zero when there is none.
func headCommit(repo *git.Repository) (plumbing.Hash, error) {
	ref, err := repo.Reference(plumbing.NewBranchReferenceName(assetBranch), true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return plumbing.ZeroHash, nil
	}
	if err != nil {
		return plumbing.ZeroHash, err
	}
	return ref.Hash(), nil
}

// readFiles lists the files of a commit; the zero commit has none.
func readFiles(repo *git.Repository, commit plumbing.Hash) (assetFiles, error) {
	files := assetFiles{}
	if commit.IsZero() {
		return files, nil
	}
	c, err := repo.CommitObject(commit)
	if err != nil {
		return nil, err
	}
	tree, err := c.Tree()
	if err != nil {
		return nil, err
	}
	walker := object.NewTreeWalker(tree, true, nil)
	defer walker.Close()
	for {
		path, entry, err := walker.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		switch entry.Mode {
		case filemode.Dir:
		case filemode.Regular:
			files[path] = entry.Hash
		default:
			return nil, fmt.Errorf("QA Asset %q has the unexpected mode %s", path, entry.Mode)
		}
	}
}

// hasTree reports whether the files of commit are those of tree. The zero
// commit has the empty tree.
func hasTree(repo *git.Repository, commit, tree plumbing.Hash) (bool, error) {
	if commit.IsZero() {
		empty, err := writeTree(repo.Storer, nil)
		return empty == tree, err
	}
	c, err := repo.CommitObject(commit)
	if err != nil {
		return false, err
	}
	return c.TreeHash == tree, nil
}

// writeTree stores files as a tree with its subtrees.
func writeTree(store storer.EncodedObjectStorer, files assetFiles) (plumbing.Hash, error) {
	folders := map[string]assetFiles{}
	tree := &object.Tree{}
	for path, hash := range files {
		folder, rest, nested := strings.Cut(path, "/")
		if !nested {
			tree.Entries = append(tree.Entries, object.TreeEntry{Name: path, Mode: filemode.Regular, Hash: hash})
			continue
		}
		if folders[folder] == nil {
			folders[folder] = assetFiles{}
		}
		folders[folder][rest] = hash
	}
	for name, content := range folders {
		hash, err := writeTree(store, content)
		if err != nil {
			return plumbing.ZeroHash, err
		}
		tree.Entries = append(tree.Entries, object.TreeEntry{Name: name, Mode: filemode.Dir, Hash: hash})
	}
	slices.SortFunc(tree.Entries, func(a, b object.TreeEntry) int { return strings.Compare(sortName(a), sortName(b)) })
	return writeObject(store, tree)
}

// sortName is the name Git orders a tree entry by.
func sortName(e object.TreeEntry) string {
	if e.Mode == filemode.Dir {
		return e.Name + "/"
	}
	return e.Name
}

func writeObject(store storer.EncodedObjectStorer, content interface {
	Encode(plumbing.EncodedObject) error
}) (plumbing.Hash, error) {
	encoded := store.NewEncodedObject()
	if err := content.Encode(encoded); err != nil {
		return plumbing.ZeroHash, err
	}
	return store.SetEncodedObject(encoded)
}

func writeBlob(store storer.EncodedObjectStorer, content []byte) (plumbing.Hash, error) {
	encoded := store.NewEncodedObject()
	encoded.SetType(plumbing.BlobObject)
	w, err := encoded.Writer()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	if _, err := w.Write(content); err != nil {
		return plumbing.ZeroHash, err
	}
	if err := w.Close(); err != nil {
		return plumbing.ZeroHash, err
	}
	return store.SetEncodedObject(encoded)
}

// hasRoom reports whether a new file fits at path: no file or folder is
// there, and no file is where it needs a folder.
func (files assetFiles) hasRoom(path string) bool {
	_, exists := files[path]
	return !exists && len(files.withoutRoom([]string{path})) == 0
}
