package platform_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"

	"edgerunner/internal/biz"
	"edgerunner/internal/gitstore"
	"edgerunner/tests/support"
)

func openRepository(t *testing.T, dir string) *git.Repository {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func refNames(refs biz.GitRefs) []string {
	names := []string{}
	for _, ref := range refs.Items {
		names = append(names, ref.Name)
	}
	return names
}

func TestGitRefs(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	first := remote.Commit(t, "main", "a.txt", "1")
	remote.Tag(t, "v1.0")
	login := remote.Commit(t, "feature/login", "a.txt", "2")
	support.Git(t, remote.Dir, "tag", "feature/login", first)
	support.Git(t, remote.Dir, "tag", "light", login)
	support.Git(t, remote.Dir, "tag", "a-file", login+":a.txt")
	support.Git(t, remote.Dir, "branch", "Fix-LOGIN", first)
	// A branch must not capture the permanent link to a commit.
	support.Git(t, remote.Dir, "update-ref", "refs/heads/"+first, login)
	support.Git(t, remote.Dir, "update-ref", "refs/heads/"+first[:7], login)
	support.Git(t, remote.Dir, "pack-refs", "--all") // as in a mirror
	repo := openRepository(t, remote.Dir)

	branches, err := gitstore.ListBranches(t.Context(), repo, "login")
	if err != nil {
		t.Fatal(err)
	}
	if got := refNames(branches); !equal(got, "Fix-LOGIN", "feature/login") || branches.Truncated {
		t.Errorf("branches with login = %v", got)
	}
	branches, err = gitstore.ListBranches(t.Context(), repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := (biz.GitRef{Name: "main", FullName: "refs/heads/main", Commit: first, Default: true}); len(branches.Items) != 5 || branches.Items[0] != want {
		t.Errorf("branches = %+v, want %+v first", branches.Items, want)
	}
	tags, err := gitstore.ListTags(t.Context(), repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := refNames(tags); !equal(got, "feature/login", "light", "v1.0") {
		t.Errorf("tags = %v, want those of commits", got)
	} else if got := tags.Items[2]; got.Commit != first || got.FullName != "refs/tags/v1.0" {
		t.Errorf("annotated tag = %+v, want the commit %s", got, first)
	}

	for ref, want := range map[string]string{
		"": first, "HEAD": first, "main": first, "v1.0": first, "light": login,
		"feature/login": login, "refs/heads/feature/login": login, "refs/tags/feature/login": first,
		first: first, login[:7]: login, login[:12]: login, first[:7]: login, first[:9]: first,
		support.Git(t, remote.Dir, "rev-parse", "v1.0"): first, // the tag object
	} {
		if got, err := gitstore.ResolveCommit(repo, ref); err != nil || got.Hash.String() != want {
			t.Errorf("ref %q = %v, %v; want %s", ref, got, err, want)
		}
	}
	blob := support.Git(t, remote.Dir, "rev-parse", login+":a.txt")
	for ref, want := range map[string]biz.Failure{
		"nope": biz.GitRefNotFound, "Main": biz.GitRefNotFound, "refs/heads/nope": biz.GitRefNotFound, "a-file": biz.GitRefNotFound,
		blob: biz.GitRefNotFound, blob[:10]: biz.GitRefNotFound, "0123456789012345678901234567890123456789": biz.GitRefNotFound, login[:5]: biz.GitRefNotFound,
		"main~1": biz.InvalidGitRef, "main^": biz.InvalidGitRef, "main:a.txt": biz.InvalidGitRef, "main@{1}": biz.InvalidGitRef, "main..light": biz.InvalidGitRef,
		"../../HEAD": biz.InvalidGitRef, "/etc/passwd": biz.InvalidGitRef, "-main": biz.InvalidGitRef, "refs/remotes/origin/main": biz.InvalidGitRef, "a b": biz.InvalidGitRef, "a\x00": biz.InvalidGitRef,
	} {
		if got, err := gitstore.ResolveCommit(repo, ref); !errors.Is(err, want) {
			t.Errorf("ref %q = %v, %v; want %v", ref, got, err, want)
		}
	}
}

func equal(got []string, want ...string) bool { return slices.Equal(got, want) }

// importHistory adds the commits of a fast-import stream to the repository.
func importHistory(t *testing.T, dir, stream string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stream")
	if err := os.WriteFile(path, []byte(stream), 0o600); err != nil {
		t.Fatal(err)
	}
	support.Git(t, dir, "-c", "alias.load=!git fast-import --quiet <"+path, "load")
}

// longHistory creates main with 2,600 commits and side branches that merge
// back. The clock of two commits is far behind.
func longHistory(t *testing.T, dir string) {
	t.Helper()
	var stream strings.Builder
	commit := func(branch string, mark, date int, parents, path string) {
		fmt.Fprintf(&stream, "commit refs/heads/%s\nmark :%d\ncommitter Dev <dev@acme.internal> %d +0000\ndata 1\n.\n%sM 100644 inline %s\ndata <<.\n%d\n.\n\n",
			branch, mark, date, parents, path, mark)
	}
	for i := 1; i <= 2600; i++ {
		parents, path, date := "", "src/a.txt", i*100
		if i > 1 {
			parents = fmt.Sprintf("from :%d\n", i-1)
		}
		if i%50 == 0 {
			side := date - 1550
			if i == 2500 {
				side = 1
			}
			commit("side", 10000+i, side, fmt.Sprintf("from :%d\n", i-30), "docs/side.md")
			parents += fmt.Sprintf("merge :%d\n", 10000+i)
		}
		if i%400 == 7 {
			path = "docs/guide.md"
		}
		if i == 600 {
			date = 1
		}
		commit("main", i, date, parents, path)
	}
	importHistory(t, dir, stream.String())
}

func TestGitHistory(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	longHistory(t, remote.Dir)
	repo := openRepository(t, remote.Dir)
	// walk reads every page and returns the SHAs and the number of pages.
	walk := func(t *testing.T, query biz.CommitQuery) (shas []string, pages int) {
		t.Helper()
		for {
			page, err := gitstore.ListCommits(t.Context(), repo, query)
			if err != nil {
				t.Fatal(err)
			}
			pages++
			if len(page.Commits) > query.Limit || page.Head != support.Git(t, remote.Dir, "rev-parse", "main") {
				t.Fatalf("page %d has %d commits from %s", pages, len(page.Commits), page.Head)
			}
			for _, commit := range page.Commits {
				shas = append(shas, commit.SHA)
			}
			if page.Next == "" {
				return shas, pages
			}
			query.Cursor = page.Next
		}
	}
	if got, _ := walk(t, biz.CommitQuery{Ref: "main", Limit: 90}); !equal(got, strings.Fields(support.Git(t, remote.Dir, "rev-list", "main"))...) {
		t.Errorf("%d commits differ from git rev-list", len(got))
	}
	// The merges of this history take the path from one parent as it is.
	for _, path := range []string{"docs", "docs/guide.md"} {
		got, pages := walk(t, biz.CommitQuery{Path: path, Limit: 5})
		if want := strings.Fields(support.Git(t, remote.Dir, "rev-list", "--full-history", "--no-merges", "main", "--", path)); !equal(got, want...) {
			t.Errorf("history of %s = %d commits, want %d as in git rev-list", path, len(got), len(want))
		}
		if pages > 20 {
			t.Errorf("history of %s takes %d pages", path, pages)
		}
	}
	if page, err := gitstore.ListCommits(t.Context(), repo, biz.CommitQuery{Path: "missing", Limit: 5}); err != nil || len(page.Commits) != 0 || page.Next == "" {
		t.Errorf("history of a missing path = %+v, %v; want to stop before the end", page, err)
	}

	// Pages continue the history they started with.
	first, err := gitstore.ListCommits(t.Context(), repo, biz.CommitQuery{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	remote.Commit(t, "other", "a.txt", "unrelated")
	second, err := gitstore.ListCommits(t.Context(), openRepository(t, remote.Dir), biz.CommitQuery{Ref: "other", Limit: 1, Cursor: first.Next})
	if err != nil || second.Head != first.Head || second.Commits[0].SHA != first.Commits[0].Parents[0] {
		t.Errorf("second page = %+v, %v; want the parent of %+v", second, err, first)
	}
	for _, cursor := range []string{"x", "!", first.Next[:20], first.Next + "AAAA", strings.Repeat("A", 100000)} {
		if _, err := gitstore.ListCommits(t.Context(), repo, biz.CommitQuery{Limit: 1, Cursor: cursor}); !errors.Is(err, biz.InvalidGitCursor) {
			t.Errorf("cursor %.30q = %v, want InvalidGitCursor", cursor, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := gitstore.ListCommits(ctx, repo, biz.CommitQuery{Limit: 1}); !errors.Is(err, context.Canceled) {
		t.Errorf("history after a cancellation = %v", err)
	}
}

func TestGitCommitDetails(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	parent := remote.Commit(t, "main", "a.txt", "1")
	importHistory(t, remote.Dir, "commit refs/heads/main\nauthor Zo\xeb <zoe@acme.internal> 1700000000 +0200\ncommitter Bot <bot@acme.internal> 1700000100 +0000\n"+
		"data <<END\nFix login\n\nThe form lost its caf\xe9.\nEND\nfrom "+parent+"\n\n")
	page, err := gitstore.ListCommits(t.Context(), openRepository(t, remote.Dir), biz.CommitQuery{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	got := page.Commits[0]
	if got.Message != "Fix login\n\nThe form lost its caf\uFFFD." || !equal(got.Parents, parent) ||
		got.Author.Name != "Zo\uFFFD" || got.Author.Email != "zoe@acme.internal" || got.Author.Time.Unix() != 1700000000 ||
		got.Committer.Name != "Bot" || got.Committer.Time.Unix() != 1700000100 {
		t.Errorf("commit = %+v", got)
	}
}

// change is one line of a commit made by commitFiles.
type change struct{ mode, path, content string }

// commitFiles adds a commit with exactly these files to the branch.
func commitFiles(t *testing.T, dir, branch string, files ...change) string {
	t.Helper()
	var stream strings.Builder
	fmt.Fprintf(&stream, "commit refs/heads/%s\ncommitter Dev <dev@acme.internal> 1700000000 +0000\ndata 1\n.\n", branch)
	if parent, err := openRepository(t, dir).Reference(plumbing.NewBranchReferenceName(branch), true); err == nil {
		fmt.Fprintf(&stream, "from %s\ndeleteall\n", parent.Hash())
	}
	for _, f := range files {
		if f.mode == "160000" {
			fmt.Fprintf(&stream, "M %s %s %q\n", f.mode, f.content, f.path)
			continue
		}
		fmt.Fprintf(&stream, "M %s inline %q\ndata %d\n%s\n", f.mode, f.path, len(f.content), f.content)
	}
	importHistory(t, dir, stream.String()+"\n")
	return support.Git(t, dir, "rev-parse", "refs/heads/"+branch)
}

func TestGitTreesAndFiles(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	const module = "1234567890123456789012345678901234567890"
	long := strings.Repeat(strings.Repeat("é", 50)+"\n", 20000)
	head := commitFiles(t, remote.Dir, "main",
		change{"100644", "README.md", "# Rights\n"}, change{"100755", "run.sh", "exit\n"}, change{"100644", "src/app/main.go", "package main\n"},
		change{"100644", "src.txt", ""}, change{"120000", "link", "src/app"}, change{"120000", "secret", "../../../../etc/passwd"},
		change{"160000", "vendor", module}, change{"100644", "logo.png", "\x89PNG\x00\x01"}, change{"100644", "latin.txt", "caf\xe9\n"},
		change{"100644", "long.txt", long}, change{"100644", "line.txt", "x" + strings.Repeat("é", 1<<20)}, change{"100644", "huge.txt", strings.Repeat("0123456\n", 1<<21+1)})
	repo := openRepository(t, remote.Dir)

	root, err := gitstore.ReadTree(t.Context(), repo, "main", "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	kinds := map[string]biz.GitTreeEntry{}
	for _, entry := range root.Entries {
		names = append(names, entry.Name)
		kinds[entry.Name] = entry
	}
	if root.Commit != head || root.Total != 12 || root.Truncated || !equal(names, "src", "README.md", "huge.txt", "latin.txt", "line.txt", "link", "logo.png", "long.txt", "run.sh", "secret", "src.txt", "vendor") {
		t.Errorf("root at %s = %v, want directories first at %s", root.Commit, names, head)
	}
	for name, want := range map[string]biz.GitTreeEntry{
		"src":       {Kind: biz.GitDirectory},
		"README.md": {Kind: biz.GitRegular, Size: 9},
		"link":      {Kind: biz.GitSymlink, Size: 7},
		"vendor":    {Kind: biz.GitSubmodule},
	} {
		want.Name, want.Path, want.SHA = name, name, support.Git(t, remote.Dir, "rev-parse", "main:"+name)
		if kinds[name] != want {
			t.Errorf("%s = %+v, want %+v", name, kinds[name], want)
		}
	}
	if app, err := gitstore.ReadTree(t.Context(), repo, "main", "src/app"); err != nil || len(app.Entries) != 1 || app.Entries[0].Path != "src/app/main.go" || app.Path != "src/app" {
		t.Errorf("src/app = %+v, %v", app, err)
	}

	for path, want := range map[string]biz.GitFile{
		"src/app/main.go": {Kind: biz.GitRegular, Size: 13, Content: []byte("package main\n")},
		"src.txt":         {Kind: biz.GitRegular},
		"secret":          {Kind: biz.GitSymlink, Size: 22, Content: []byte("../../../../etc/passwd")},
		"logo.png":        {Kind: biz.GitRegular, Size: 6, Binary: true},
		"latin.txt":       {Kind: biz.GitRegular, Size: 5, Content: []byte("caf\xe9\n")},
		"long.txt":        {Kind: biz.GitRegular, Size: int64(len(long)), Truncated: true, Content: []byte(long[:(1<<20)/101*101])},
		"line.txt":        {Kind: biz.GitRegular, Size: 1 + 2<<20, Truncated: true, Content: []byte("x" + strings.Repeat("é", 1<<19-1))},
		"huge.txt":        {Kind: biz.GitRegular, Size: 1<<24 + 8, Truncated: true},
	} {
		want.Commit, want.Path, want.SHA = head, path, support.Git(t, remote.Dir, "rev-parse", "main:"+path)
		got, err := gitstore.ReadFile(repo, "main", path)
		if err != nil || string(got.Content) != string(want.Content) {
			t.Errorf("%s has %d bytes, %v; want %d", path, len(got.Content), err, len(want.Content))
		}
		got.Content, want.Content = nil, nil
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %+v, want %+v", path, got, want)
		}
	}

	for path, want := range map[string]struct{ tree, file error }{
		"":                 {nil, biz.GitPathNotFile},
		"src":              {nil, biz.GitPathNotFile},
		"README.md":        {biz.GitPathNotDirectory, nil},
		"vendor":           {biz.GitPathNotDirectory, biz.GitPathNotFile},
		"link":             {biz.GitPathNotDirectory, nil},
		"link/main.go":     {biz.GitPathNotFound, biz.GitPathNotFound},
		"README.md/x":      {biz.GitPathNotFound, biz.GitPathNotFound},
		"readme.md":        {biz.GitPathNotFound, biz.GitPathNotFound},
		"../main":          {biz.InvalidGitPath, biz.InvalidGitPath},
		"src/../README.md": {biz.InvalidGitPath, biz.InvalidGitPath},
		"/etc/passwd":      {biz.InvalidGitPath, biz.InvalidGitPath},
		"src/":             {biz.InvalidGitPath, biz.InvalidGitPath},
		"./src":            {biz.InvalidGitPath, biz.InvalidGitPath},
		`..\main`:          {biz.InvalidGitPath, biz.InvalidGitPath},
		"src\x00":          {biz.InvalidGitPath, biz.InvalidGitPath},
		"caf\xe9":          {biz.InvalidGitPath, biz.InvalidGitPath},
	} {
		if _, err := gitstore.ReadTree(t.Context(), repo, "main", path); !errors.Is(err, want.tree) {
			t.Errorf("tree %q = %v, want %v", path, err, want.tree)
		}
		if _, err := gitstore.ReadFile(repo, "main", path); !errors.Is(err, want.file) {
			t.Errorf("file %q = %v, want %v", path, err, want.file)
		}
	}
	if _, err := gitstore.ReadFile(repo, "nope", "README.md"); !errors.Is(err, biz.GitRefNotFound) {
		t.Errorf("file at an unknown ref = %v", err)
	}
}

func TestGitTreeIsBounded(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	files := make([]change, 5001)
	for i := range files {
		files[i] = change{"100644", fmt.Sprintf("%04d.txt", i), "x"}
	}
	commitFiles(t, remote.Dir, "main", files...)
	tree, err := gitstore.ReadTree(t.Context(), openRepository(t, remote.Dir), "", "")
	if err != nil || len(tree.Entries) != 5000 || tree.Total != 5001 || !tree.Truncated {
		t.Errorf("tree has %d of %d entries, %v; want 5000 of 5001", len(tree.Entries), tree.Total, err)
	}
}

func numbered(from, to int) string {
	var out strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&out, "line %d\n", i)
	}
	return out.String()
}

// summary describes a file of a diff in one line.
func summary(f biz.GitFileDiff) string {
	out := fmt.Sprintf("%s %s>%s %s>%s +%d -%d", f.Change, f.OldMode, f.NewMode, f.OldPath, f.Path, f.Additions, f.Deletions)
	if f.Binary {
		out += " binary"
	}
	if f.Truncated {
		out += " truncated"
	}
	return out
}

func summaries(d biz.GitDiff) []string {
	out := []string{}
	for _, f := range d.Files {
		out = append(out, summary(f))
	}
	return out
}

func TestGitCommitDiff(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	const module = "1234567890123456789012345678901234567890"
	root := commitFiles(t, remote.Dir, "main",
		change{"100644", "a.txt", numbered(1, 30)}, change{"100644", "end.txt", "same\nlast"}, change{"100644", "gone.txt", "bye\n"},
		change{"100644", "old/name.txt", numbered(1, 9)}, change{"100644", "old/edited.txt", numbered(100, 130)}, change{"100644", "run.sh", "exit\n"},
		change{"100644", "logo.png", "\x00\x01"}, change{"120000", "link", "a.txt"}, change{"160000", "vendor", module},
		change{"100644", "big.txt", strings.Repeat("x", 1<<20+1)}, change{"100644", "latin.txt", "caf\xe9\n"})
	edited := strings.Replace(strings.Replace(numbered(1, 30), "line 5\n", "line five\n", 1), "line 25\n", "", 1)
	next := commitFiles(t, remote.Dir, "main",
		change{"100644", "a.txt", edited}, change{"100644", "end.txt", "same\nlast\n"}, change{"100644", "fresh/new.txt", "one\ntwo"},
		change{"100644", "new/name.txt", numbered(1, 9)}, change{"100644", "new/edited.txt", numbered(100, 131)}, change{"100755", "run.sh", "exit\n"},
		change{"100644", "logo.png", "\x00\x02"}, change{"120000", "link", "end.txt"}, change{"160000", "vendor", root},
		change{"100644", "big.txt", strings.Repeat("y", 1<<20+1)}, change{"100644", "latin.txt", "caf\xe8\n"})
	repo := openRepository(t, remote.Dir)

	got, err := gitstore.DiffCommit(t.Context(), repo, "main", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Commit.SHA != next || got.Base != root || got.Diff.Total != 12 || got.Diff.Truncated {
		t.Errorf("diff of %s against %s with %d files, want %s, %s and 12", got.Commit.SHA, got.Base, got.Diff.Total, next, root)
	}
	if files := summaries(got.Diff); !equal(files,
		"modified 100644>100644 >a.txt +1 -2",
		"modified 100644>100644 >big.txt +0 -0 truncated",
		"modified 100644>100644 >end.txt +1 -1",
		"added >100644 >fresh/new.txt +2 -0",
		"deleted 100644> >gone.txt +0 -1",
		"modified 100644>100644 >latin.txt +1 -1",
		"modified 120000>120000 >link +1 -1",
		"modified 100644>100644 >logo.png +0 -0 binary",
		"renamed 100644>100644 old/edited.txt>new/edited.txt +1 -0",
		"renamed 100644>100644 old/name.txt>new/name.txt +0 -0",
		"modified 100644>100755 >run.sh +0 -0",
		"modified 160000>160000 >vendor +1 -1",
	) {
		t.Errorf("files:\n%s", strings.Join(files, "\n"))
	}
	byPath := map[string][]biz.GitHunk{}
	for _, f := range got.Diff.Files {
		byPath[f.Path] = f.Hunks
	}
	context := func(old, now int) biz.GitDiffLine {
		return biz.GitDiffLine{Kind: biz.GitLineContext, OldNumber: old, NewNumber: now, Text: fmt.Sprintf("line %d", old)}
	}
	for path, want := range map[string][]biz.GitHunk{
		"a.txt": {
			{OldStart: 2, OldLines: 7, NewStart: 2, NewLines: 7, Lines: []biz.GitDiffLine{context(2, 2), context(3, 3), context(4, 4),
				{Kind: biz.GitLineDeleted, OldNumber: 5, Text: "line 5"}, {Kind: biz.GitLineAdded, NewNumber: 5, Text: "line five"},
				context(6, 6), context(7, 7), context(8, 8)}},
			{OldStart: 22, OldLines: 7, NewStart: 22, NewLines: 6, Lines: []biz.GitDiffLine{context(22, 22), context(23, 23), context(24, 24),
				{Kind: biz.GitLineDeleted, OldNumber: 25, Text: "line 25"}, context(26, 25), context(27, 26), context(28, 27)}},
		},
		"end.txt": {{OldStart: 1, OldLines: 2, NewStart: 1, NewLines: 2, Lines: []biz.GitDiffLine{
			{Kind: biz.GitLineContext, OldNumber: 1, NewNumber: 1, Text: "same"},
			{Kind: biz.GitLineDeleted, OldNumber: 2, Text: "last", NoNewline: true}, {Kind: biz.GitLineAdded, NewNumber: 2, Text: "last"}}}},
		"fresh/new.txt": {{OldStart: 0, OldLines: 0, NewStart: 1, NewLines: 2, Lines: []biz.GitDiffLine{
			{Kind: biz.GitLineAdded, NewNumber: 1, Text: "one"}, {Kind: biz.GitLineAdded, NewNumber: 2, Text: "two", NoNewline: true}}}},
		"latin.txt": {{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []biz.GitDiffLine{
			{Kind: biz.GitLineDeleted, OldNumber: 1, Text: "caf\uFFFD"}, {Kind: biz.GitLineAdded, NewNumber: 1, Text: "caf\uFFFD"}}}},
		"link": {{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []biz.GitDiffLine{
			{Kind: biz.GitLineDeleted, OldNumber: 1, Text: "a.txt", NoNewline: true}, {Kind: biz.GitLineAdded, NewNumber: 1, Text: "end.txt", NoNewline: true}}}},
		"vendor": {{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []biz.GitDiffLine{
			{Kind: biz.GitLineDeleted, OldNumber: 1, Text: "Subproject commit " + module}, {Kind: biz.GitLineAdded, NewNumber: 1, Text: "Subproject commit " + root}}}},
		"new/name.txt": nil, "run.sh": nil, "logo.png": nil, "big.txt": nil,
	} {
		if !reflect.DeepEqual(byPath[path], want) {
			t.Errorf("hunks of %s = %+v\nwant %+v", path, byPath[path], want)
		}
	}

	first, err := gitstore.DiffCommit(t.Context(), repo, root, "old")
	if err != nil || first.Base != "" || !equal(summaries(first.Diff), "added >100644 >old/edited.txt +31 -0", "added >100644 >old/name.txt +9 -0") {
		t.Errorf("old/ in the root commit = %v against %q, %v", summaries(first.Diff), first.Base, err)
	}
	for path, want := range map[string]int{"a.txt": 1, "old/name.txt": 1, "new": 2, "a": 0, "untouched": 0} {
		if d, err := gitstore.DiffCommit(t.Context(), repo, next, path); err != nil || len(d.Diff.Files) != want {
			t.Errorf("diff of %s = %v, %v; want %d files", path, summaries(d.Diff), err, want)
		}
	}
	if _, err := gitstore.DiffCommit(t.Context(), repo, next, "../a.txt"); !errors.Is(err, biz.InvalidGitPath) {
		t.Errorf("traversal = %v", err)
	}
}

func TestGitCompare(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	fork := remote.Commit(t, "main", "a.txt", "1\n")
	feature := remote.Commit(t, "feature/login", "login.txt", "form\n")
	ahead := remote.Commit(t, "main", "main.txt", "news\n")
	repo := func() *git.Repository { return openRepository(t, remote.Dir) }

	got, err := gitstore.Compare(t.Context(), repo(), "main", "feature/login", "")
	if err != nil || got.Base != ahead || got.Head != feature || got.MergeBase != fork || !equal(summaries(got.Diff), "added >100644 >login.txt +1 -0") {
		t.Errorf("feature against main = %+v, %v; want only login.txt since %s", got, err, fork)
	}
	if same, err := gitstore.Compare(t.Context(), repo(), "main", "", ""); err != nil || same.MergeBase != ahead || len(same.Diff.Files) != 0 {
		t.Errorf("main against itself = %+v, %v", same, err)
	}

	// After main is merged into the feature, the merge base moves on, and the
	// merge commit shows what it brought to its first parent.
	merge := support.Git(t, remote.Dir, "commit-tree", "-m", "Merge", "-p", feature, "-p", ahead, support.Git(t, remote.Dir, "merge-tree", "--write-tree", feature, ahead))
	support.Git(t, remote.Dir, "update-ref", "refs/heads/feature/login", merge)
	if got, err = gitstore.Compare(t.Context(), repo(), "main", "feature/login", ""); err != nil || got.MergeBase != ahead || !equal(summaries(got.Diff), "added >100644 >login.txt +1 -0") {
		t.Errorf("merged feature against main = %+v, %v", got, err)
	}
	if merged, err := gitstore.DiffCommit(t.Context(), repo(), merge, ""); err != nil || merged.Base != feature || !equal(summaries(merged.Diff), "added >100644 >main.txt +1 -0") {
		t.Errorf("merge commit = %+v, %v; want main.txt against %s", merged, err, feature)
	}

	commitFiles(t, remote.Dir, "orphan", change{"100644", "other.txt", "x\n"})
	if got, err = gitstore.Compare(t.Context(), repo(), fork, "orphan", ""); err != nil || got.MergeBase != "" || !equal(summaries(got.Diff), "deleted 100644> >a.txt +0 -1", "added >100644 >other.txt +1 -0") {
		t.Errorf("unrelated history = %+v, %v", got, err)
	}
	for field, refs := range map[string][2]string{"base": {"a..b", "main"}, "head": {"main", "a..b"}} {
		_, err := gitstore.Compare(t.Context(), repo(), refs[0], refs[1], "")
		if invalid, ok := errors.AsType[*biz.InvalidField](err); !ok || invalid.Field != field {
			t.Errorf("malformed %s = %v", field, err)
		}
	}
}

func TestGitMergeBase(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	longHistory(t, remote.Dir)
	repo := openRepository(t, remote.Dir)
	support.Git(t, remote.Dir, "branch", "old", "main~900")
	fork := remote.Commit(t, "fork", "f.txt", "f")
	support.Git(t, remote.Dir, "update-ref", "refs/heads/fork", support.Git(t, remote.Dir, "commit-tree", "-m", "Fork", "-p", "main~1500", fork+"^{tree}"))
	for _, refs := range [][2]string{{"main", "side"}, {"side", "main"}, {"main", "old"}, {"old", "side"}, {"main", "fork"}, {"fork", "side"}, {"main~100^2", "main~101"}} {
		base, head := support.Git(t, remote.Dir, "rev-parse", refs[0]), support.Git(t, remote.Dir, "rev-parse", refs[1])
		got, err := gitstore.Compare(t.Context(), repo, base, head, "none")
		if want := support.Git(t, remote.Dir, "merge-base", base, head); err != nil || got.MergeBase != want {
			t.Errorf("merge base of %v = %s, %v; want %s", refs, got.MergeBase, err, want)
		}
	}
}

// patch writes a diff the way Git does, so that git apply can judge it.
func patch(d biz.GitDiff) string {
	var out strings.Builder
	for _, f := range d.Files {
		fmt.Fprintf(&out, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", f.Path, f.Path, f.Path, f.Path)
		for _, h := range f.Hunks {
			fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
			for _, line := range h.Lines {
				out.WriteString(map[biz.GitLineKind]string{biz.GitLineContext: " ", biz.GitLineAdded: "+", biz.GitLineDeleted: "-"}[line.Kind] + line.Text + "\n")
				if line.NoNewline {
					out.WriteString("\\ No newline at end of file\n")
				}
			}
		}
	}
	return out.String()
}

// TestGitDiffApplies rebuilds the new version of randomly edited files from
// their diff.
func TestGitDiffApplies(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	rng := rand.New(rand.NewPCG(8, 8))
	version := func(edits int) []change {
		var files []change
		for i := range 20 {
			lines := strings.SplitAfter(strings.TrimSuffix(numbered(1, 60+i), "\n"), "\n")
			for range edits {
				at := rng.IntN(len(lines))
				switch rng.IntN(3) {
				case 0:
					lines = slices.Delete(lines, at, at+1)
				case 1:
					lines = slices.Insert(lines, at, fmt.Sprintf("new %d\n", rng.IntN(5)))
				default:
					lines[at] = "\n"
				}
			}
			files = append(files, change{"100644", fmt.Sprintf("%02d.txt", i), strings.Join(lines, "")})
		}
		return files
	}
	commitFiles(t, remote.Dir, "main", version(0)...)
	for edits := 1; edits <= 32; edits *= 2 {
		commitFiles(t, remote.Dir, "main", version(edits)...)
		got, err := gitstore.DiffCommit(t.Context(), openRepository(t, remote.Dir), "main", "")
		if err != nil {
			t.Fatal(err)
		}
		work := t.TempDir()
		support.Git(t, work, "clone", "--quiet", remote.Dir, ".")
		support.Git(t, work, "checkout", "--quiet", "HEAD~1")
		file := filepath.Join(t.TempDir(), "patch")
		if err := os.WriteFile(file, []byte(patch(got.Diff)), 0o600); err != nil {
			t.Fatal(err)
		}
		support.Git(t, work, "apply", "--index", file)
		if tree, want := support.Git(t, work, "write-tree"), support.Git(t, remote.Dir, "rev-parse", "main^{tree}"); tree != want {
			t.Errorf("%d edits: the patch leads to another tree:\n%s", edits, support.Git(t, work, "diff", "origin/main"))
		}
	}
}

func TestGitDiffIsBounded(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	files := []change{{"100644", "0.txt", numbered(1, 3000)}, {"100644", "1.txt", strings.Repeat("x", 300<<10)}}
	for i := range 1010 {
		files = append(files, change{"100644", fmt.Sprintf("many/%04d.txt", i), numbered(1, 10)})
	}
	head := commitFiles(t, remote.Dir, "main", files...)
	repo := openRepository(t, remote.Dir)
	got, err := gitstore.DiffCommit(t.Context(), repo, head, "")
	if err != nil {
		t.Fatal(err)
	}
	lines, whole := 0, 0
	for _, f := range got.Diff.Files {
		for _, h := range f.Hunks {
			lines += len(h.Lines)
		}
		if !f.Truncated {
			whole++
		}
	}
	if len(got.Diff.Files) != 1000 || got.Diff.Total != 1012 || !got.Diff.Truncated || lines != 10000 || whole != 800 {
		t.Errorf("%d of %d files, %d whole, %d lines; want 1000 of 1012, 800 whole and 10000 lines", len(got.Diff.Files), got.Diff.Total, whole, lines)
	}
	if f := got.Diff.Files[0]; !f.Truncated || f.Additions != 3000 || len(f.Hunks) != 1 || f.Hunks[0].NewLines != 2000 {
		t.Errorf("long file = %s", summary(f))
	}
	if f := got.Diff.Files[1]; !f.Truncated || f.Additions != 1 || len(f.Hunks) != 0 {
		t.Errorf("file with a long line = %s with %d hunks", summary(f), len(f.Hunks))
	}
	// Asking for one file shows more of it.
	for _, name := range []string{"0.txt", "1.txt"} {
		if one, err := gitstore.DiffCommit(t.Context(), repo, head, name); err != nil || len(one.Diff.Files) != 1 || one.Diff.Files[0].Truncated {
			t.Errorf("%s alone = %v, %v", name, summaries(one.Diff), err)
		}
	}
}

func TestGitContains(t *testing.T) {
	t.Parallel()
	remote := support.NewRemote(t)
	longHistory(t, remote.Dir)
	remote.Commit(t, "unrelated", "a.txt", "a")
	repo := openRepository(t, remote.Dir)
	sha := func(revision string) string { return support.Git(t, remote.Dir, "rev-parse", revision) }
	for _, c := range []struct {
		ref, commit string
		want        bool
	}{
		{"main", "main", true}, {"main", "main~1", true}, {"main", "main~2599", true}, {"main", "main~2001", true}, {"main", "main~100^2", true},
		{"side", "main", false}, {"main~1", "main", false}, {"main~100^2", "main~100^1", false}, {"unrelated", "main~2599", false}, {"main", "unrelated", false},
	} {
		if got, err := gitstore.Contains(t.Context(), repo, sha(c.ref), sha(c.commit)); err != nil || got != c.want {
			t.Errorf("%s contains %s = %t, %v, want %t", c.ref, c.commit, got, err, c.want)
		}
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := gitstore.Contains(ended, repo, "main", sha("main~2000")); !errors.Is(err, context.Canceled) {
		t.Errorf("Contains with an ended context = %v", err)
	}
}
