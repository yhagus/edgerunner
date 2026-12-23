package gitstore

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/utils/diff"
	"github.com/sergi/go-diff/diffmatchpatch"

	"edgerunner/internal/biz"
)

const (
	// contextLines is how many unchanged lines surround a change.
	contextLines = 3
	// maxDiffFiles is how many changed files a diff lists.
	maxDiffFiles = 1000
	// maxDiffLines and maxDiffBytes bound the hunks of a diff, and
	// maxDiffFileLines and maxDiffFileBytes those of a file among others.
	maxDiffLines     = 10000
	maxDiffBytes     = 1 << 20
	maxDiffFileLines = 2000
	maxDiffFileBytes = 256 << 10
	// maxDiffRead is the largest version of a file that is compared.
	maxDiffRead = 1 << 20
	// maxDiffTime is when a diff stops comparing further files, and
	// maxDiffFileTime when one file gets a coarser diff instead of the
	// shortest one. Both keep a diff within the request timeout.
	maxDiffTime     = 4 * time.Second
	maxDiffFileTime = time.Second

	// renameScore is the similarity in percent that makes a deleted and an
	// added file a rename.
	renameScore = 60
	// maxRenames is how many added or deleted files are searched for renames,
	// and maxRenameWork how many bytes that search may read.
	maxRenames    = 100
	maxRenameWork = 32 << 20
)

// DiffCommit compares a commit with its first parent as
// biz.GitReader.CommitDiff does.
func DiffCommit(ctx context.Context, repo *git.Repository, ref, path string) (biz.CommitDiff, error) {
	names, err := parsePath(path)
	if err != nil {
		return biz.CommitDiff{}, err
	}
	commit, err := ResolveCommit(repo, ref)
	if err != nil {
		return biz.CommitDiff{}, err
	}
	out := biz.CommitDiff{Commit: describeCommit(commit)}
	var parent *object.Commit
	if len(commit.ParentHashes) > 0 {
		if parent, err = repo.CommitObject(commit.ParentHashes[0]); err != nil {
			return biz.CommitDiff{}, err
		}
		out.Base = parent.Hash.String()
	}
	out.Diff, err = diffCommits(ctx, repo, parent, commit, names)
	return out, err
}

// Compare compares two refs as biz.GitReader.Compare does.
func Compare(ctx context.Context, repo *git.Repository, base, head, path string) (biz.GitComparison, error) {
	names, err := parsePath(path)
	if err != nil {
		return biz.GitComparison{}, err
	}
	from, err := resolveField(repo, "base", base)
	if err != nil {
		return biz.GitComparison{}, err
	}
	to, err := resolveField(repo, "head", head)
	if err != nil {
		return biz.GitComparison{}, err
	}
	out := biz.GitComparison{Base: from.Hash.String(), Head: to.Hash.String()}
	common, err := mergeBase(ctx, repo, from, to)
	if err != nil {
		return biz.GitComparison{}, err
	}
	if common != nil {
		from, out.MergeBase = common, common.Hash.String()
	}
	out.Diff, err = diffCommits(ctx, repo, from, to, names)
	return out, err
}

// diffCommits compares the trees of two commits; a nil from is empty.
func diffCommits(ctx context.Context, repo *git.Repository, from, to *object.Commit, path []string) (biz.GitDiff, error) {
	started := time.Now()
	oldTree := &object.Tree{}
	if from != nil {
		var err error
		if oldTree, err = from.Tree(); err != nil {
			return biz.GitDiff{}, err
		}
	}
	newTree, err := to.Tree()
	if err != nil {
		return biz.GitDiff{}, err
	}
	changes, err := object.DiffTreeWithOptions(ctx, oldTree, newTree, nil)
	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err() // go-git reports its own cancellation error.
		}
		return biz.GitDiff{}, err
	}
	if changes, err = findRenames(repo, changes); err != nil {
		return biz.GitDiff{}, err
	}
	limits := hunkLimits{lines: maxDiffFileLines, bytes: maxDiffFileBytes}
	if len(path) > 0 {
		limits = hunkLimits{lines: maxDiffLines, bytes: maxDiffBytes}
		prefix := strings.Join(path, "/")
		changes = slices.DeleteFunc(changes, func(c *object.Change) bool { return !isUnder(c.From.Name, prefix) && !isUnder(c.To.Name, prefix) })
	}
	slices.SortFunc(changes, func(a, b *object.Change) int { return strings.Compare(changedPath(a), changedPath(b)) })

	out := biz.GitDiff{Total: len(changes), Truncated: len(changes) > maxDiffFiles}
	left := hunkLimits{lines: maxDiffLines, bytes: maxDiffBytes}
	for _, change := range changes[:min(len(changes), maxDiffFiles)] {
		if err := ctx.Err(); err != nil {
			return biz.GitDiff{}, err
		}
		file := describeChange(change)
		if left.lines == 0 || left.bytes == 0 || time.Since(started) > maxDiffTime {
			file.Truncated = change.From.TreeEntry.Hash != change.To.TreeEntry.Hash
		} else if err := addHunks(repo, change, &file, limits, &left); err != nil {
			return biz.GitDiff{}, err
		}
		out.Files = append(out.Files, file)
	}
	return out, nil
}

// isUnder reports whether name is path or inside of it.
func isUnder(name, path string) bool {
	rest, ok := strings.CutPrefix(name, path)
	return ok && (rest == "" || rest[0] == '/')
}

func changedPath(c *object.Change) string { return cmp.Or(c.To.Name, c.From.Name) }

func describeChange(c *object.Change) biz.GitFileDiff {
	out := biz.GitFileDiff{Path: validText(changedPath(c))}
	if c.From.Name != "" {
		out.OldMode = modeText(c.From.TreeEntry.Mode)
	}
	if c.To.Name != "" {
		out.NewMode = modeText(c.To.TreeEntry.Mode)
	}
	switch {
	case c.From.Name == "":
		out.Change = biz.GitAdded
	case c.To.Name == "":
		out.Change = biz.GitDeleted
	case c.From.Name != c.To.Name:
		out.Change, out.OldPath = biz.GitRenamed, validText(c.From.Name)
	default:
		out.Change = biz.GitModified
	}
	return out
}

// modeText returns a mode the way Git prints it, without a leading zero.
func modeText(mode filemode.FileMode) string { return strings.TrimLeft(mode.String(), "0") }

// findRenames joins deleted and added files with the same or similar content.
// It looks only for equal content when comparing would read too much.
func findRenames(repo *git.Repository, changes object.Changes) (object.Changes, error) {
	options := object.DiffTreeOptions{RenameScore: renameScore, RenameLimit: maxRenames}
	work, err := renameWork(repo, changes)
	if err != nil {
		return nil, err
	}
	if work <= maxRenameWork {
		if joined, err := object.DetectRenames(slices.Clone(changes), &options); err == nil && countSides(joined) == countSides(changes) {
			return joined, nil
		}
	}
	options.OnlyExactRenames = true
	joined, err := object.DetectRenames(slices.Clone(changes), &options)
	if err != nil {
		return nil, err
	}
	// go-git can lose a file whose mode changed together with its name.
	if countSides(joined) != countSides(changes) {
		return changes, nil
	}
	return joined, nil
}

// renameWork estimates how many bytes the search for similar files reads:
// each added file once per deleted one.
func renameWork(repo *git.Repository, changes object.Changes) (int64, error) {
	var added, deleted []object.TreeEntry
	for _, c := range changes {
		switch {
		case c.From.Name == "":
			added = append(added, c.To.TreeEntry)
		case c.To.Name == "":
			deleted = append(deleted, c.From.TreeEntry)
		}
	}
	if len(added) == 0 || len(deleted) == 0 || max(len(added), len(deleted)) > maxRenames {
		return 0, nil // go-git compares nothing.
	}
	var work int64
	for i, entry := range slices.Concat(added, deleted) {
		if !entry.Mode.IsFile() {
			continue
		}
		size, err := repo.Storer.EncodedObjectSize(entry.Hash)
		if err != nil {
			return 0, err
		}
		if i < len(added) {
			size *= int64(len(deleted))
		}
		work += size
	}
	return work, nil
}

// countSides counts the old and new files in changes, which finding renames
// must not alter.
func countSides(changes object.Changes) (n int) {
	for _, c := range changes {
		if c.From.Name != "" {
			n++
		}
		if c.To.Name != "" {
			n++
		}
	}
	return n
}

// hunkLimits bounds the text of hunks.
type hunkLimits struct{ lines, bytes int }

// addHunks compares both versions of a changed file within limits and what is
// left for the whole diff, and takes its share from left.
func addHunks(repo *git.Repository, change *object.Change, file *biz.GitFileDiff, limits hunkLimits, left *hunkLimits) error {
	if change.From.TreeEntry.Hash == change.To.TreeEntry.Hash {
		return nil // Only the name or mode changed.
	}
	from, err := diffText(repo, change.From.TreeEntry)
	if errors.Is(err, errTooLarge) {
		file.Truncated = true
		return nil
	}
	if err != nil {
		return err
	}
	to, err := diffText(repo, change.To.TreeEntry)
	if errors.Is(err, errTooLarge) {
		file.Truncated = true
		return nil
	}
	if err != nil {
		return err
	}
	if isBinary(from) || isBinary(to) {
		file.Binary = true
		return nil
	}
	b := hunkBuilder{file: file, left: hunkLimits{lines: min(limits.lines, left.lines), bytes: min(limits.bytes, left.bytes)}, oldNumber: 1, newNumber: 1}
	granted := b.left
	b.build(diff.DoWithTimeout(string(from), string(to), maxDiffFileTime))
	left.lines -= granted.lines - b.left.lines
	left.bytes -= granted.bytes - b.left.bytes
	return nil
}

var errTooLarge = errors.New("file too large to compare")

// diffText returns what a diff shows of an entry; a missing file is empty.
func diffText(repo *git.Repository, entry object.TreeEntry) ([]byte, error) {
	switch entry.Mode {
	case filemode.Empty:
		return nil, nil
	case filemode.Submodule:
		return []byte("Subproject commit " + entry.Hash.String() + "\n"), nil
	}
	content, size, err := readBlob(repo, entry.Hash, maxDiffRead)
	if err == nil && size > maxDiffRead {
		return nil, errTooLarge
	}
	return content, err
}

// hunkBuilder turns a line diff into the hunks of file.
type hunkBuilder struct {
	file *biz.GitFileDiff
	// left is what may still be added. Once a line does not fit, the file is
	// truncated and only its changes are counted.
	left hunkLimits
	open *biz.GitHunk
	// oldNumber and newNumber are the numbers of the next line on each side.
	oldNumber, newNumber int
}

func (b *hunkBuilder) build(chunks []diffmatchpatch.Diff) {
	for i, chunk := range chunks {
		lines := splitLines(chunk.Text)
		if chunk.Type != diffmatchpatch.DiffEqual {
			for _, line := range lines {
				b.change(chunk.Type, line)
			}
			continue
		}
		after, before := contextLines, contextLines
		if i == 0 {
			after = 0
		}
		if i == len(chunks)-1 {
			before = 0
		}
		if len(lines) <= after+before {
			b.context(lines)
			continue
		}
		b.context(lines[:after])
		b.close()
		b.oldNumber += len(lines) - after - before
		b.newNumber += len(lines) - after - before
		b.context(lines[len(lines)-before:])
	}
	b.close()
}

func (b *hunkBuilder) context(lines []string) {
	for _, line := range lines {
		b.add(biz.GitDiffLine{Kind: biz.GitLineContext, OldNumber: b.oldNumber, NewNumber: b.newNumber}, line)
		b.oldNumber++
		b.newNumber++
	}
}

func (b *hunkBuilder) change(side diffmatchpatch.Operation, line string) {
	if side == diffmatchpatch.DiffDelete {
		b.add(biz.GitDiffLine{Kind: biz.GitLineDeleted, OldNumber: b.oldNumber}, line)
		b.file.Deletions++
		b.oldNumber++
		return
	}
	b.add(biz.GitDiffLine{Kind: biz.GitLineAdded, NewNumber: b.newNumber}, line)
	b.file.Additions++
	b.newNumber++
}

// add appends a line with the given text, which may end with a line feed.
func (b *hunkBuilder) add(line biz.GitDiffLine, text string) {
	if b.file.Truncated || b.left.lines == 0 || b.left.bytes < len(text) {
		b.file.Truncated = true
		return
	}
	b.left.lines--
	b.left.bytes -= len(text)
	if b.open == nil {
		b.open = &biz.GitHunk{OldStart: b.oldNumber, NewStart: b.newNumber}
	}
	content, terminated := strings.CutSuffix(text, "\n")
	line.Text, line.NoNewline = validText(content), !terminated
	b.open.Lines = append(b.open.Lines, line)
	if line.OldNumber > 0 {
		b.open.OldLines++
	}
	if line.NewNumber > 0 {
		b.open.NewLines++
	}
}

// close ends the open hunk. A side without lines starts at the line before.
func (b *hunkBuilder) close() {
	if b.open == nil {
		return
	}
	if b.open.OldLines == 0 {
		b.open.OldStart--
	}
	if b.open.NewLines == 0 {
		b.open.NewStart--
	}
	b.file.Hunks = append(b.file.Hunks, *b.open)
	b.open = nil
}

// splitLines splits text after each line feed.
func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
