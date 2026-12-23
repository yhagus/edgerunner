package gitstore

import (
	"bytes"
	"context"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"

	"edgerunner/internal/biz"
)

const (
	// maxPathLength bounds a path in a request.
	maxPathLength = 4096
	// maxTreeEntries is how many names of one directory are listed.
	maxTreeEntries = 5000
	// maxFileContent is how much of a file is returned.
	maxFileContent = 1 << 20
	// maxFileRead is the largest file that is opened, because it is held in
	// memory as a whole.
	maxFileRead = 16 << 20
	// binaryProbe is how much of a file Git searches for a zero byte to tell
	// binary files from text.
	binaryProbe = 8000
)

// ReadTree lists a directory as biz.GitReader.Tree does.
func ReadTree(ctx context.Context, repo *git.Repository, ref, path string) (biz.GitTree, error) {
	commit, dir, err := resolvePath(repo, ref, path)
	if err != nil {
		return biz.GitTree{}, err
	}
	if dir.Mode != filemode.Dir {
		return biz.GitTree{}, biz.GitPathNotDirectory
	}
	tree, err := repo.TreeObject(dir.Hash)
	if err != nil {
		return biz.GitTree{}, err
	}
	out := biz.GitTree{Commit: commit.Hash.String(), Path: path, Total: len(tree.Entries), Truncated: len(tree.Entries) > maxTreeEntries}
	slices.SortFunc(tree.Entries, func(a, b object.TreeEntry) int {
		if aDir := a.Mode == filemode.Dir; aDir != (b.Mode == filemode.Dir) {
			if aDir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	for _, entry := range tree.Entries[:min(len(tree.Entries), maxTreeEntries)] {
		if err := ctx.Err(); err != nil {
			return biz.GitTree{}, err
		}
		item := biz.GitTreeEntry{Name: validText(entry.Name), Kind: entryKind(entry.Mode), SHA: entry.Hash.String()}
		item.Path = strings.TrimPrefix(path+"/"+item.Name, "/")
		if item.Kind == biz.GitRegular || item.Kind == biz.GitSymlink {
			if item.Size, err = repo.Storer.EncodedObjectSize(entry.Hash); err != nil {
				return biz.GitTree{}, err
			}
		}
		out.Entries = append(out.Entries, item)
	}
	return out, nil
}

// ReadFile reads a file as biz.GitReader.File does.
func ReadFile(repo *git.Repository, ref, path string) (biz.GitFile, error) {
	commit, entry, err := resolvePath(repo, ref, path)
	if err != nil {
		return biz.GitFile{}, err
	}
	out := biz.GitFile{Commit: commit.Hash.String(), Path: path, Kind: entryKind(entry.Mode), SHA: entry.Hash.String()}
	if out.Kind != biz.GitRegular && out.Kind != biz.GitSymlink {
		return biz.GitFile{}, biz.GitPathNotFile
	}
	content, size, err := readBlob(repo, entry.Hash, maxFileRead)
	if err != nil {
		return biz.GitFile{}, err
	}
	out.Size = size
	switch {
	case size > maxFileRead:
		out.Truncated = true
	case isBinary(content):
		out.Binary = true
	case size > maxFileContent:
		out.Truncated, out.Content = true, cutLines(content, maxFileContent)
	default:
		out.Content = content
	}
	return out, nil
}

// resolvePath returns the commit ref names and its entry at path.
func resolvePath(repo *git.Repository, ref, path string) (*object.Commit, object.TreeEntry, error) {
	names, err := parsePath(path)
	if err != nil {
		return nil, object.TreeEntry{}, err
	}
	commit, err := ResolveCommit(repo, ref)
	if err != nil {
		return nil, object.TreeEntry{}, err
	}
	entry, err := findEntry(repo, commit, names)
	return commit, entry, err
}

func entryKind(mode filemode.FileMode) biz.GitEntryKind {
	switch mode {
	case filemode.Dir:
		return biz.GitDirectory
	case filemode.Symlink:
		return biz.GitSymlink
	case filemode.Submodule:
		return biz.GitSubmodule
	default:
		return biz.GitRegular
	}
}

// readBlob returns the content and size of a blob, or only the size when it
// is over limit.
func readBlob(repo *git.Repository, hash plumbing.Hash, limit int64) ([]byte, int64, error) {
	size, err := repo.Storer.EncodedObjectSize(hash)
	if err != nil || size > limit {
		return nil, size, err
	}
	blob, err := repo.BlobObject(hash)
	if err != nil {
		return nil, 0, err
	}
	reader, err := blob.Reader()
	if err != nil {
		return nil, 0, err
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	return content, size, err
}

func isBinary(content []byte) bool {
	return bytes.IndexByte(content[:min(len(content), binaryProbe)], 0) >= 0
}

// cutLines returns the whole lines in the first limit bytes of content, or as
// much of the first line as fits.
func cutLines(content []byte, limit int) []byte {
	content = content[:limit]
	if end := bytes.LastIndexByte(content, '\n'); end >= 0 {
		return content[:end+1]
	}
	return cutRune(content)
}

// parsePath splits a path from a request into its names. The root has none.
// Objects are looked up by name and never on disk, so the check only keeps
// callers from relying on a path that means something else elsewhere.
func parsePath(path string) ([]string, error) {
	if path == "" {
		return nil, nil
	}
	names := strings.Split(path, "/")
	valid := len(path) <= maxPathLength && utf8.ValidString(path) &&
		!strings.ContainsFunc(path, func(r rune) bool { return r < ' ' || r == 0x7f || r == '\\' })
	for _, name := range names {
		valid = valid && name != "" && name != "." && name != ".."
	}
	if !valid {
		return nil, &biz.InvalidField{Code: biz.InvalidGitPath, Field: "path", Reason: "Must be a path from the repository's root, such as src/main.go"}
	}
	return names, nil
}

// findEntry returns the tree entry at path in commit; the root is a directory
// without a name. It returns biz.GitPathNotFound when a name is missing or
// leads through anything but a directory, such as a symbolic link.
func findEntry(repo *git.Repository, commit *object.Commit, path []string) (object.TreeEntry, error) {
	entry := object.TreeEntry{Mode: filemode.Dir, Hash: commit.TreeHash}
	for _, name := range path {
		if entry.Mode != filemode.Dir {
			return object.TreeEntry{}, biz.GitPathNotFound
		}
		tree, err := repo.TreeObject(entry.Hash)
		if err != nil {
			return object.TreeEntry{}, err
		}
		i := slices.IndexFunc(tree.Entries, func(e object.TreeEntry) bool { return e.Name == name })
		if i < 0 {
			return object.TreeEntry{}, biz.GitPathNotFound
		}
		entry = tree.Entries[i]
	}
	return entry, nil
}

// cutRune drops the start of a character that was cut off at the end of data.
func cutRune(data []byte) []byte {
	for i := 1; i <= min(len(data), utf8.UTFMax); i++ {
		if last := data[len(data)-i:]; utf8.RuneStart(last[0]) {
			if !utf8.FullRune(last) {
				return data[:len(data)-i]
			}
			break
		}
	}
	return data
}
