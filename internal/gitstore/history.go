package gitstore

import (
	"cmp"
	"container/heap"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"

	"edgerunner/internal/biz"
)

const (
	// maxScannedCommits is how many commits one page of a path's history
	// looks at.
	maxScannedCommits = 2000
	// maxMessageBytes and maxNameBytes cut the text of a commit.
	maxMessageBytes = 64 << 10
	maxNameBytes    = 512
	// maxCursorCommits is how many pending commits a cursor carries. A wider
	// history is walked again from its start.
	maxCursorCommits = 100
)

// ListCommits returns one page of history as biz.GitReader.Commits does. The
// limit must be positive.
func ListCommits(ctx context.Context, repo *git.Repository, query biz.CommitQuery) (biz.CommitPage, error) {
	path, err := parsePath(query.Path)
	if err != nil {
		return biz.CommitPage{}, err
	}
	walk, err := startWalk(ctx, repo, query)
	if err != nil {
		return biz.CommitPage{}, err
	}
	earlier := walk.visited
	page, err := walk.page(ctx, path, query.Limit)
	if errors.Is(err, errUnsureVisited) {
		if walk, err = replayWalk(ctx, repo, walk.start, earlier); err != nil {
			return biz.CommitPage{}, err
		}
		page, err = walk.page(ctx, path, query.Limit)
	}
	return page, err
}

// commitWalk visits a commit and its ancestors by commit date, newest first,
// like git log. Its state fits in a cursor, so a later page can continue
// without walking the earlier ones again.
type commitWalk struct {
	repo    *git.Repository
	start   plumbing.Hash
	pending commitQueue
	// seen holds the commits that are or were pending since the walk started
	// or resumed.
	seen map[plumbing.Hash]bool
	// visited counts the commits of all pages, and oldest is the earliest
	// date among them.
	visited uint64
	oldest  int64
	// resumedAt is oldest at the time the walk resumed from a cursor. Every
	// commit visited before has this date or a later one.
	resumedAt int64
}

// errUnsureVisited reports that a resumed walk cannot tell whether an earlier
// page had a commit: a parent is not older than its child, so the order by
// date does not decide it.
var errUnsureVisited = errors.New("commit may have been visited before")

func newWalk(repo *git.Repository, start plumbing.Hash) *commitWalk {
	return &commitWalk{repo: repo, start: start, seen: map[plumbing.Hash]bool{}, oldest: math.MaxInt64, resumedAt: math.MaxInt64}
}

// startWalk begins at the query's ref or continues at its cursor.
func startWalk(ctx context.Context, repo *git.Repository, query biz.CommitQuery) (*commitWalk, error) {
	if query.Cursor == "" {
		commit, err := ResolveCommit(repo, query.Ref)
		if err != nil {
			return nil, err
		}
		walk := newWalk(repo, commit.Hash)
		walk.add(commit)
		return walk, nil
	}
	at, err := parseCursor(query.Cursor)
	if err != nil {
		return nil, err
	}
	if len(at.pending) == 0 {
		return replayWalk(ctx, repo, at.start, at.visited)
	}
	walk := newWalk(repo, at.start)
	walk.visited, walk.oldest, walk.resumedAt = at.visited, at.oldest, at.oldest
	for _, hash := range at.pending {
		commit, err := cursorCommit(repo, hash)
		if err != nil {
			return nil, err
		}
		walk.add(commit)
	}
	return walk, nil
}

// replayWalk walks from start past the given number of commits.
func replayWalk(ctx context.Context, repo *git.Repository, start plumbing.Hash, visited uint64) (*commitWalk, error) {
	commit, err := cursorCommit(repo, start)
	if err != nil {
		return nil, err
	}
	walk := newWalk(repo, start)
	walk.add(commit)
	for walk.visited < visited && len(walk.pending) > 0 {
		if _, _, err := walk.next(ctx); err != nil {
			return nil, err
		}
	}
	return walk, nil
}

// cursorCommit reads a commit a cursor names. It can be gone when the remote
// dropped it and the mirror was downloaded afresh.
func cursorCommit(repo *git.Repository, hash plumbing.Hash) (*object.Commit, error) {
	commit, err := readCommit(repo, hash)
	if errors.Is(err, plumbing.ErrObjectNotFound) {
		return nil, biz.GitRefNotFound
	}
	return commit, err
}

func (w *commitWalk) add(commit *object.Commit) {
	if !w.seen[commit.Hash] {
		w.seen[commit.Hash] = true
		heap.Push(&w.pending, commit)
	}
}

// next visits one commit and returns it with its parents. There must be a
// pending one.
func (w *commitWalk) next(ctx context.Context) (commit *object.Commit, parents []*object.Commit, err error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	commit = heap.Pop(&w.pending).(*object.Commit)
	w.visited++
	w.oldest = min(w.oldest, commit.Committer.When.Unix())
	for _, hash := range commit.ParentHashes {
		parent, err := w.repo.CommitObject(hash)
		if err != nil {
			return nil, nil, err
		}
		if !w.seen[hash] && w.resumedAt != math.MaxInt64 && parent.Committer.When.Unix() >= w.resumedAt {
			return nil, nil, errUnsureVisited
		}
		w.add(parent)
		parents = append(parents, parent)
	}
	return commit, parents, nil
}

// page visits commits until limit of them changed path or enough were tried.
func (w *commitWalk) page(ctx context.Context, path []string, limit int) (biz.CommitPage, error) {
	out := biz.CommitPage{Head: w.start.String()}
	for scanned := 0; len(w.pending) > 0; scanned++ {
		if len(out.Commits) == limit || scanned == maxScannedCommits {
			out.Next = w.cursor()
			break
		}
		commit, parents, err := w.next(ctx)
		if err != nil {
			return biz.CommitPage{}, err
		}
		if len(path) > 0 {
			changed, err := changesPath(w.repo, commit, parents, path)
			if err != nil {
				return biz.CommitPage{}, err
			}
			if !changed {
				continue
			}
		}
		out.Commits = append(out.Commits, describeCommit(commit))
	}
	return out, nil
}

// changesPath reports whether the content at path differs from every parent.
// A root commit changes everything it has.
func changesPath(repo *git.Repository, commit *object.Commit, parents []*object.Commit, path []string) (bool, error) {
	own, err := entryIfAny(repo, commit, path)
	if err != nil {
		return false, err
	}
	if len(parents) == 0 {
		return own != object.TreeEntry{}, nil
	}
	for _, parent := range parents {
		other, err := entryIfAny(repo, parent, path)
		if err != nil {
			return false, err
		}
		if own == other {
			return false, nil
		}
	}
	return true, nil
}

// entryIfAny is findEntry with a zero entry for a missing path.
func entryIfAny(repo *git.Repository, commit *object.Commit, path []string) (object.TreeEntry, error) {
	entry, err := findEntry(repo, commit, path)
	if errors.Is(err, biz.GitPathNotFound) {
		return object.TreeEntry{}, nil
	}
	return entry, err
}

func describeCommit(commit *object.Commit) biz.GitCommit {
	out := biz.GitCommit{SHA: commit.Hash.String(), Message: cutText(strings.TrimRight(commit.Message, "\n"), maxMessageBytes),
		Author: describeSignature(commit.Author), Committer: describeSignature(commit.Committer)}
	for _, parent := range commit.ParentHashes {
		out.Parents = append(out.Parents, parent.String())
	}
	return out
}

func describeSignature(s object.Signature) biz.GitSignature {
	return biz.GitSignature{Name: cutText(s.Name, maxNameBytes), Email: cutText(s.Email, maxNameBytes), Time: s.When}
}

// cutText returns at most limit bytes of s as valid text.
func cutText(s string, limit int) string {
	if len(s) > limit {
		s = string(cutRune([]byte(s[:limit]))) + "…"
	}
	return validText(s)
}

// commitQueue is a heap of commits, newest first. Commits of the same second
// are ordered by SHA, so a replayed walk repeats the same order.
type commitQueue []*object.Commit

func (q commitQueue) Len() int      { return len(q) }
func (q commitQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q commitQueue) Less(i, j int) bool {
	a, b := q[i], q[j]
	return cmp.Or(cmp.Compare(b.Committer.When.Unix(), a.Committer.When.Unix()), strings.Compare(a.Hash.String(), b.Hash.String())) < 0
}
func (q *commitQueue) Push(x any) { *q = append(*q, x.(*object.Commit)) }
func (q *commitQueue) Pop() any {
	last := (*q)[len(*q)-1]
	*q = (*q)[:len(*q)-1]
	return last
}

// cursorState is the content of a cursor.
type cursorState struct {
	start   plumbing.Hash
	visited uint64
	oldest  int64
	// pending is empty when there were too many to carry.
	pending []plumbing.Hash
}

// cursor encodes the state of the walk: the start, the numbers and the
// pending commits.
func (w *commitWalk) cursor() string {
	data := append([]byte(nil), w.start[:]...)
	data = binary.AppendUvarint(data, w.visited)
	data = binary.AppendVarint(data, w.oldest)
	if len(w.pending) <= maxCursorCommits {
		for _, commit := range w.pending {
			data = append(data, commit.Hash[:]...)
		}
	}
	return base64.RawURLEncoding.EncodeToString(data)
}

func parseCursor(cursor string) (cursorState, error) {
	invalid := &biz.InvalidField{Code: biz.InvalidGitCursor, Field: "pageToken", Reason: "Must be the nextPageToken of the previous page"}
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(data) < len(plumbing.ZeroHash) {
		return cursorState{}, invalid
	}
	var out cursorState
	data = data[copy(out.start[:], data):]
	var n int
	if out.visited, n = binary.Uvarint(data); n <= 0 {
		return cursorState{}, invalid
	}
	data = data[n:]
	if out.oldest, n = binary.Varint(data); n <= 0 {
		return cursorState{}, invalid
	}
	data = data[n:]
	if len(data)%len(plumbing.ZeroHash) != 0 || len(data) > maxCursorCommits*len(plumbing.ZeroHash) {
		return cursorState{}, invalid
	}
	for len(data) > 0 {
		var hash plumbing.Hash
		data = data[copy(hash[:], data):]
		out.pending = append(out.pending, hash)
	}
	return out, nil
}
