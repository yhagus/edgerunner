package gitstore

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"

	"edgerunner/internal/biz"
)

// maxPathLength bounds a path in a request.
const maxPathLength = 4096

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
