package biz

import (
	"context"
	"time"
)

// GitReader reads one Git repository without changing it. It is safe for
// concurrent use, also while the repository receives new commits.
//
// A ref is a branch name, a tag name, a full refs/heads/ or refs/tags/ name,
// or a commit SHA of at least 7 digits. Empty and HEAD mean the default
// branch. A full SHA always means that commit; otherwise a branch goes before
// a tag, and a tag before a short SHA. Revision expressions such as main~1
// are refused.
//
// A path is relative to the repository's root, separated by slashes. Symbolic
// links are never followed.
//
// Text from the repository is valid UTF-8: other bytes become U+FFFD. Only
// GitFile.Content is raw.
//
// Methods return an *InvalidField for a malformed argument, GitRefNotFound,
// GitPathNotFound, or GitReadTimedOut when ctx expires.
type GitReader interface {
	// Branches lists the branches whose name contains search, ignoring case.
	// The default branch comes first and the rest by name.
	Branches(ctx context.Context, search string) (GitRefs, error)
	// Tags lists the tags whose name contains search, ignoring case, by name.
	// Tags of something else than a commit are left out.
	Tags(ctx context.Context, search string) (GitRefs, error)
	// Commits returns one page of history.
	Commits(ctx context.Context, query CommitQuery) (CommitPage, error)
	// Tree lists one directory; an empty path is the root. It returns
	// GitPathNotDirectory for anything else.
	Tree(ctx context.Context, ref, path string) (GitTree, error)
	// File reads one file, or the target of a symbolic link. It returns
	// GitPathNotFile for a directory or submodule.
	File(ctx context.Context, ref, path string) (GitFile, error)
	// CommitDiff compares a commit with its first parent, or a root commit
	// with nothing. A path limits the diff to one file or directory and
	// raises the limit per file.
	CommitDiff(ctx context.Context, ref, path string) (CommitDiff, error)
	// Compare returns what head changed since it diverged from base: the diff
	// from their merge base to head, as in a pull request. Refs without a
	// common commit are compared directly.
	Compare(ctx context.Context, base, head, path string) (GitComparison, error)
	// Contains reports whether commit is ref or one of its ancestors. That can
	// take long for an old commit in a large history.
	Contains(ctx context.Context, ref, commit string) (bool, error)
}

// GitRef is a branch or tag.
type GitRef struct {
	// Name is short, as in main; FullName is unambiguous, as in
	// refs/heads/main.
	Name, FullName string
	// Commit is the SHA of the commit it names.
	Commit string
	// Default marks the default branch.
	Default bool
}

// GitRefs is a list of branches or tags.
type GitRefs struct {
	Items []GitRef
	// Truncated reports that more match.
	Truncated bool
}

// GitSignature says who made a commit and when.
type GitSignature struct {
	Name, Email string
	Time        time.Time
}

// GitCommit describes a commit.
type GitCommit struct {
	SHA     string
	Parents []string
	// Message is the whole message without its trailing newline.
	Message           string
	Author, Committer GitSignature
}

// CommitQuery selects one page of history.
type CommitQuery struct {
	// Ref is where the history starts.
	Ref string
	// Path keeps the commits that changed this file or directory compared
	// with each of their parents. Renames are not followed.
	Path string
	// Limit is the most commits to return.
	Limit int
	// Cursor is CommitPage.Next of the previous page. It takes the place of
	// Ref, so all pages show one history while the branch moves on.
	Cursor string
}

// CommitPage is a part of a history, newest commits first.
type CommitPage struct {
	// Head is the commit the history starts at.
	Head    string
	Commits []GitCommit
	// Next is the cursor of the next page and empty on the last one. With a
	// path, a page may have fewer commits than its limit, or none, and still
	// not be the last.
	Next string
}

// GitEntryKind says what a path in a repository is.
type GitEntryKind string

// The kinds of tree entries.
const (
	GitDirectory GitEntryKind = "directory"
	GitRegular   GitEntryKind = "file"
	GitSymlink   GitEntryKind = "symlink"
	GitSubmodule GitEntryKind = "submodule"
)

// GitTreeEntry is one name in a directory.
type GitTreeEntry struct {
	Name, Path string
	Kind       GitEntryKind
	// SHA is the object ID of the content, or the commit of a submodule.
	SHA string
	// Size is the number of bytes of a file or symbolic link, else 0.
	Size int64
}

// GitTree is the content of a directory: subdirectories first, then by name.
type GitTree struct {
	Commit, Path string
	Entries      []GitTreeEntry
	// Total counts the entries, and Truncated reports that Entries has fewer.
	Total     int
	Truncated bool
}

// GitFile is a file at a commit.
type GitFile struct {
	Commit, Path string
	// Kind is GitRegular, or GitSymlink with the target as Content.
	Kind GitEntryKind
	SHA  string
	Size int64
	// Content is empty for a binary file and may end early at a line break
	// when Truncated is set.
	Content   []byte
	Binary    bool
	Truncated bool
}

// GitChange says what happened to a file.
type GitChange string

// The kinds of changes. A renamed file may have changed content too.
const (
	GitAdded    GitChange = "added"
	GitDeleted  GitChange = "deleted"
	GitModified GitChange = "modified"
	GitRenamed  GitChange = "renamed"
)

// GitLineKind says which side of a diff has a line.
type GitLineKind string

// The kinds of diff lines.
const (
	GitLineContext GitLineKind = "context"
	GitLineDeleted GitLineKind = "deleted"
	GitLineAdded   GitLineKind = "added"
)

// GitDiffLine is one line of a hunk.
type GitDiffLine struct {
	Kind GitLineKind
	// OldNumber and NewNumber count from 1; 0 means the side lacks the line.
	OldNumber, NewNumber int
	// Text excludes the line feed. NoNewline marks a last line without one.
	Text      string
	NoNewline bool
}

// GitHunk is a group of nearby changes with the lines around them. A start is
// the first line, or the line before when that side has none, as in Git.
type GitHunk struct {
	OldStart, OldLines int
	NewStart, NewLines int
	Lines              []GitDiffLine
}

// GitFileDiff is what changed in one file.
type GitFileDiff struct {
	Change GitChange
	// Path is the new path, or the old one of a deleted file. OldPath is set
	// for renamed files only.
	Path, OldPath string
	// OldMode and NewMode are Git file modes such as 100644, 100755
	// (executable), 120000 (symbolic link) and 160000 (submodule). The missing
	// side of an added or deleted file is empty.
	OldMode, NewMode string
	Hunks            []GitHunk
	// Additions and Deletions count the changed lines, also those cut from
	// Hunks. They are 0 when the file was not compared: it is binary, or
	// Truncated without hunks.
	Additions, Deletions int
	Binary               bool
	// Truncated reports that Hunks is incomplete or missing.
	Truncated bool
}

// GitDiff lists changed files by path.
type GitDiff struct {
	Files []GitFileDiff
	// Total counts the changed files, and Truncated reports that Files has
	// fewer.
	Total     int
	Truncated bool
}

// CommitDiff is a commit with what it changed.
type CommitDiff struct {
	Commit GitCommit
	// Base is the parent it was compared with; empty for a root commit.
	Base string
	Diff GitDiff
}

// GitComparison is the difference between two refs.
type GitComparison struct {
	Base, Head string
	// MergeBase is empty when the refs share no commit.
	MergeBase string
	Diff      GitDiff
}
