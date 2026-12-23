package gitstore

import (
	"bytes"
	"io"
	"iter"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/utils/diff"
	"github.com/sergi/go-diff/diffmatchpatch"
)

const (
	// maxMergeBytes is the largest file merged line by line.
	maxMergeBytes = 1 << 20
	// mergeDiffTimeout bounds one comparison. A comparison cut short reports
	// larger changes, so it can only cause a conflict.
	mergeDiffTimeout = 2 * time.Second
)

// fileChange is a change of one file, also a proposed one. A zero hash means
// no file.
type fileChange struct{ before, after plumbing.Hash }

// fileChanges maps paths to their changes.
type fileChanges map[string]fileChange

// changesBetween returns what turns before into after. A renamed file is a
// deletion and an addition.
func changesBetween(before, after assetFiles) fileChanges {
	changes := fileChanges{}
	for path, hash := range before {
		if after[path] != hash {
			changes[path] = fileChange{before: hash, after: after[path]}
		}
	}
	for path, hash := range after {
		if _, ok := before[path]; !ok {
			changes[path] = fileChange{after: hash}
		}
	}
	return changes
}

// apply makes changes to files that may have moved on since. Where both
// changed a file, their lines are merged. The changes that do not fit are
// left out, and their paths are returned in order.
func (files assetFiles) apply(repo *git.Repository, changes fileChanges) (conflicts []string, err error) {
	var added []string
	for _, path := range slices.Sorted(maps.Keys(changes)) {
		change, current := changes[path], files[path]
		switch current {
		case change.after:
			continue
		case change.before:
			if change.after.IsZero() {
				delete(files, path)
				continue
			}
			files[path] = change.after
			if change.before.IsZero() {
				added = append(added, path)
			}
			continue
		}
		merged, ok, err := mergeBlobs(repo, change.before, current, change.after)
		if err != nil {
			return nil, err
		}
		if !ok {
			conflicts = append(conflicts, path)
			continue
		}
		files[path] = merged
	}
	for _, path := range files.withoutRoom(added) {
		delete(files, path)
		conflicts = append(conflicts, path)
	}
	slices.Sort(conflicts)
	return conflicts, nil
}

// withoutRoom returns those of paths that are a folder of files too, or lie
// below a file.
func (files assetFiles) withoutRoom(paths []string) []string {
	folders := map[string]bool{}
	for path := range files {
		for folder := range parentFolders(path) {
			folders[folder] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool {
		for folder := range parentFolders(path) {
			if _, file := files[folder]; file {
				return false
			}
		}
		return !folders[path]
	})
}

// parentFolders yields a and a/b for a/b/c.
func parentFolders(path string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i, r := range path {
			if r == '/' && !yield(path[:i]) {
				return
			}
		}
	}
}

// mergeBlobs merges two changes of the text base. ok is false when they
// touch the same lines, or when one of the three is missing or no text.
func mergeBlobs(repo *git.Repository, base, ours, theirs plumbing.Hash) (merged plumbing.Hash, ok bool, err error) {
	var texts [3]string
	for i, hash := range []plumbing.Hash{base, ours, theirs} {
		if hash.IsZero() {
			return plumbing.ZeroHash, false, nil
		}
		text, ok, err := readText(repo, hash)
		if err != nil || !ok {
			return plumbing.ZeroHash, false, err
		}
		texts[i] = text
	}
	text, ok := mergeLines(texts[0], texts[1], texts[2])
	if !ok {
		return plumbing.ZeroHash, false, nil
	}
	merged, err = writeBlob(repo.Storer, []byte(text))
	return merged, err == nil, err
}

// readText reads a blob. ok is false when it is not text or too large to
// merge.
func readText(repo *git.Repository, hash plumbing.Hash) (text string, ok bool, err error) {
	blob, err := repo.BlobObject(hash)
	if err != nil || blob.Size > maxMergeBytes {
		return "", false, err
	}
	r, err := blob.Reader()
	if err != nil {
		return "", false, err
	}
	defer r.Close()
	content, err := io.ReadAll(r)
	if err != nil {
		return "", false, err
	}
	return string(content), utf8.Valid(content) && !bytes.ContainsRune(content, 0), nil
}

// lineEdit replaces the lines from start up to end of a base text.
type lineEdit struct {
	start, end int
	text       string
}

// mergeLines applies the edits that lead from base to ours and to theirs.
// ok is false when two different edits overlap or touch.
func mergeLines(base, ours, theirs string) (merged string, ok bool) {
	left, ok := lineEdits(base, ours)
	if !ok {
		return "", false
	}
	right, ok := lineEdits(base, theirs)
	if !ok {
		return "", false
	}
	edits := slices.Concat(left, right)
	slices.SortStableFunc(edits, func(a, b lineEdit) int { return a.start - b.start })
	edits = slices.Compact(edits) // Both sides made the same edit.
	lines := splitLines(base)
	var out strings.Builder
	next := 0
	for i, edit := range edits {
		if i > 0 && edit.start <= edits[i-1].end {
			return "", false
		}
		out.WriteString(strings.Join(lines[next:edit.start], ""))
		out.WriteString(edit.text)
		next = edit.end
	}
	out.WriteString(strings.Join(lines[next:], ""))
	return out.String(), true
}

// lineEdits returns the edits from base to changed in order, with at least
// one unchanged line between them.
func lineEdits(base, changed string) (edits []lineEdit, ok bool) {
	diffs := diff.DoWithTimeout(base, changed, mergeDiffTimeout)
	if diff.Src(diffs) != base || diff.Dst(diffs) != changed {
		return nil, false // The library loses lines of texts with very many.
	}
	at, open := 0, false
	for _, d := range diffs {
		count := len(splitLines(d.Text))
		if d.Type == diffmatchpatch.DiffEqual {
			at, open = at+count, open && count == 0
			continue
		}
		if !open {
			edits, open = append(edits, lineEdit{start: at, end: at}), true
		}
		edit := &edits[len(edits)-1]
		if d.Type == diffmatchpatch.DiffInsert {
			edit.text += d.Text
			continue
		}
		at += count
		edit.end = at
	}
	return edits, true
}

// splitLines splits text after each line feed.
func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
