package biz

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"edgerunner/internal/redact"
)

const (
	// maxExcerptLines and maxExcerpt (in bytes) bound the copy of the code that
	// a reference keeps.
	maxExcerptLines = 40
	maxExcerpt      = 4000
	// branchCheckTimeout is how long the code references of one finding may take
	// to look for their commits on their branches.
	branchCheckTimeout = 3 * time.Second
)

var tooManyReferences = invalidFinding("codeReferences", fmt.Sprintf("Must have at most %d code references", maxFindingReferences))

// CodeLocation names lines of a file in a Tracked Repository.
type CodeLocation struct {
	RepositoryID string
	// Branch is where the code was found, or empty. That of a CodeReference had
	// Commit in its history when the reference was made. Commit is a SHA. A
	// CodeReference has the full one; asked for without one, the location is on
	// the tip of the branch, and without both on that of the default branch.
	Branch, Commit string
	Path           string
	// StartLine and EndLine count from 1 and belong to the location.
	StartLine, EndLine int
}

// CodeReference is a CodeLocation at a fixed commit, with a copy of the code
// for the time when the commit or the repository is gone.
type CodeReference struct {
	CodeLocation
	// RepositoryName is the name when the reference was made.
	RepositoryName string
	// Excerpt holds the lines, without a final line feed. ExcerptTruncated
	// tells that some are missing.
	Excerpt          string
	ExcerptTruncated bool
	// Available reports whether the Tracked Repository still exists.
	Available bool
}

// linkCode makes the locations the code references of f. One that f already
// has stays as it is, whatever became of the code.
func (uc QAFindingUsecase) linkCode(ctx context.Context, by Profile, f *QAFinding, locations []CodeLocation, hide *redact.Redactor) error {
	if len(locations) > maxFindingReferences {
		return tooManyReferences
	}
	branchCtx, stop := context.WithTimeout(ctx, branchCheckTimeout)
	defer stop()
	branches := branchCheck{ctx: branchCtx, known: map[[3]string]bool{}}
	references := make([]CodeReference, 0, len(locations))
	var repositories []TrackedRepository
	for i, location := range locations {
		location.EndLine = cmp.Or(location.EndLine, location.StartLine)
		if kept := slices.IndexFunc(f.CodeReferences, func(r CodeReference) bool { return r.CodeLocation == location }); kept >= 0 {
			references = append(references, f.CodeReferences[kept])
			continue
		}
		if !may(by, "tracked_repositories:read") {
			return Forbidden
		}
		if repositories == nil {
			var err error
			if repositories, err = uc.Repo.TrackedRepositories(ctx, f.ProjectID, ""); err != nil {
				return err
			}
		}
		reference, err := uc.pin(ctx, repositories, location, branches, hide)
		if invalid, ok := errors.AsType[*InvalidField](err); ok {
			return invalidFinding("codeReferences."+strconv.Itoa(i)+"."+invalid.Field, invalid.Reason)
		}
		if err != nil {
			return err
		}
		references = append(references, reference)
	}
	f.CodeReferences = references
	return nil
}

// pin resolves a location to a commit and copies the code. It returns an
// *InvalidField, named after a field of the location, when there is no such
// code in repositories.
func (uc QAFindingUsecase) pin(ctx context.Context, repositories []TrackedRepository, at CodeLocation, branches branchCheck, hide *redact.Redactor) (CodeReference, error) {
	found := slices.IndexFunc(repositories, func(r TrackedRepository) bool { return r.ID == at.RepositoryID })
	if found < 0 {
		return CodeReference{}, invalidFinding("repositoryId", "Must be a Tracked Repository of the Project")
	}
	repository := repositories[found]
	if at.StartLine < 1 {
		return CodeReference{}, invalidFinding("startLine", "Must be at least 1")
	}
	if at.EndLine < at.StartLine {
		return CodeReference{}, invalidFinding("endLine", "Must not be before startLine")
	}
	reader, err := uc.Code.Open(ctx, repository.ProjectID, repository.ID)
	if errors.Is(err, TrackedRepositoryNotSynced) {
		return CodeReference{}, invalidFinding("repositoryId", "Is not synced yet")
	}
	if err != nil {
		return CodeReference{}, err
	}
	asked, tip := at.Commit, ""
	if at.Branch == "" && at.Commit == "" {
		at.Branch = repository.DefaultBranch
	}
	if at.Branch != "" {
		var exists bool
		if tip, exists, err = branchTip(ctx, reader, at.Branch); err != nil {
			return CodeReference{}, err
		}
		if !exists {
			return CodeReference{}, invalidFinding("branch", "Must be a branch of the repository, as of its last sync")
		}
		at.Commit = cmp.Or(at.Commit, tip)
	}
	file, err := reader.File(ctx, at.Commit, at.Path)
	switch {
	case errors.Is(err, GitRefNotFound), errors.Is(err, InvalidGitRef), err == nil && !strings.HasPrefix(file.Commit, asked):
		return CodeReference{}, invalidFinding("commit", "Must be the SHA of a commit in the repository, as of its last sync")
	case errors.Is(err, GitPathNotFound), errors.Is(err, GitPathNotFile), errors.Is(err, InvalidGitPath):
		return CodeReference{}, invalidFinding("path", "Must be a file in the repository at that commit")
	case err != nil:
		return CodeReference{}, err
	}
	at.Commit = file.Commit
	if at.Branch != "" && at.Commit != tip {
		// The branch may have been rewritten since the user or the agent saw the
		// code there. The commit still says exactly what they saw.
		if on, err := branches.contains(reader, at); err != nil {
			return CodeReference{}, err
		} else if !on {
			at.Branch = ""
		}
	}
	reference := CodeReference{CodeLocation: at, RepositoryName: repository.Name}
	reference.Excerpt, reference.ExcerptTruncated, err = excerptOf(file, at, hide)
	return reference, err
}

// branchCheck looks for commits on branches until ctx, which covers all code
// references of one finding, ends.
type branchCheck struct {
	ctx context.Context
	// known holds the answers by repository, branch and commit.
	known map[[3]string]bool
}

// contains reports whether the branch of a location has its commit. The answer
// is no when that takes too long to find out.
func (c branchCheck) contains(reader GitReader, at CodeLocation) (bool, error) {
	key := [3]string{at.RepositoryID, at.Branch, at.Commit}
	if on, ok := c.known[key]; ok {
		return on, nil
	}
	on, err := reader.Contains(c.ctx, "refs/heads/"+at.Branch, at.Commit)
	if errors.Is(err, GitReadTimedOut) || errors.Is(err, GitRefNotFound) { // Or the branch was deleted just now.
		on, err = false, nil
	}
	c.known[key] = on
	return on, err
}

// branchTip returns the commit that a branch names.
func branchTip(ctx context.Context, reader GitReader, branch string) (commit string, exists bool, err error) {
	page, err := reader.Commits(ctx, CommitQuery{Ref: "refs/heads/" + branch, Limit: 1})
	if errors.Is(err, GitRefNotFound) || errors.Is(err, InvalidGitRef) {
		return "", false, nil
	}
	return page.Head, err == nil, err
}

// excerptOf copies the lines of a location from its file.
func excerptOf(file GitFile, at CodeLocation, hide *redact.Redactor) (excerpt string, truncated bool, err error) {
	if file.Binary {
		return "", false, invalidFinding("path", "Must be a text file")
	}
	lines := strings.Split(strings.TrimSuffix(string(file.Content), "\n"), "\n")
	if len(file.Content) == 0 {
		lines = nil
	}
	if !file.Truncated && at.EndLine > len(lines) {
		field := "endLine"
		if at.StartLine > len(lines) {
			field = "startLine"
		}
		return "", false, invalidFinding(field, fmt.Sprintf("Is after the last line, %d", len(lines)))
	}
	end := min(at.EndLine, len(lines), at.StartLine+maxExcerptLines-1)
	start := min(at.StartLine-1, end)
	text := hide.String(cleanText(strings.Join(lines[start:end], "\n")))
	excerpt = shorten(text, maxExcerpt)
	return excerpt, end < at.EndLine || len(excerpt) < len(text), nil
}
