package platform_test

import (
	"context"
	"errors"
	"fmt"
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
