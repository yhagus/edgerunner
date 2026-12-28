package biz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// maxTurnFindings is how many findings the agent can draft in one turn.
const maxTurnFindings = 20

// ForTurn is a TurnTools: it makes create_qa_finding_draft, which records a
// finding that waits for the review of a user. The user who sent the prompt
// needs the permissions that the same request to the API needs.
func (uc QAFindingUsecase) ForTurn(scope TurnScope) []AgentTool {
	properties := map[string]toolProperty{
		"title":       textProperty("One line that names the defect."),
		"severity":    {"type": "string", "enum": findingSeverities},
		"description": textProperty("What is wrong, and what you expected instead. Plain text."),
		"steps": {"type": "array", "maxItems": maxFindingSteps, "items": map[string]any{"type": "string"},
			"description": "The steps to reproduce it, in order, without numbers. Plain text."},
		"testRunId": textProperty("The Test Run that shows it, as the tools that run Playwright name it."),
	}
	if names := (gitTools{repositories: scope.Workspace.Repositories}).names(); len(names) > 0 {
		properties["codeReferences"] = toolProperty{"type": "array", "maxItems": maxFindingReferences,
			"description": "The code behind it. The lines are copied into the finding.",
			"items": map[string]any{
				"type": "object", "additionalProperties": false, "required": []string{"repository", "path", "startLine"},
				"properties": map[string]toolProperty{
					"repository": {"type": "string", "enum": names, "description": "Folder of the repository below /repos."},
					"path":       textProperty("The file, relative to the repository."),
					"startLine":  {"type": "integer", "minimum": 1},
					"endLine":    {"type": "integer", "minimum": 1, "description": "The last line that belongs to it. Default: startLine."},
					"commit":     textProperty("The SHA of another commit than the one in /repos."),
				},
			}}
	}
	return []AgentTool{{
		Name: "create_qa_finding_draft",
		Description: "Record a defect or edge case as a draft QA Finding, which a user reviews in the dashboard. Call it once per defect, after you confirmed it. " +
			"Environment Secrets in the texts are replaced by [REDACTED].",
		InputSchema: objectSchema(properties, "title", "severity"),
		Run: readingTool(func(ctx context.Context, in findingDraftInput) (string, error) {
			return uc.draftForAgent(ctx, scope, in)
		}),
	}}
}

type findingDraftInput struct {
	Title          string          `json:"title"`
	Severity       FindingSeverity `json:"severity"`
	Description    string          `json:"description"`
	Steps          []string        `json:"steps"`
	TestRunID      string          `json:"testRunId"`
	CodeReferences []struct {
		Repository string `json:"repository"`
		Path       string `json:"path"`
		StartLine  int    `json:"startLine"`
		EndLine    int    `json:"endLine"`
		Commit     string `json:"commit"`
	} `json:"codeReferences"`
}

// draftForAgent records a draft and answers the agent.
func (uc QAFindingUsecase) draftForAgent(ctx context.Context, scope TurnScope, in findingDraftInput) (string, error) {
	f, err := uc.draft(ctx, scope, in)
	switch {
	case errors.Is(err, Forbidden):
		return "", &ToolError{Message: "The user who sent the prompt may not create QA Findings, or may not read the code or Test Run that this one names."}
	case errors.Is(err, NotFound):
		return "", &ToolError{Message: "The Chat Thread no longer exists."}
	case errors.Is(err, QAFindingLimitReached):
		return "", &ToolError{Message: fmt.Sprintf("This turn has %d draft QA Findings, which is the most it can have. Describe the others in your answer.", maxTurnFindings)}
	case err != nil:
		return "", err
	}
	var answer strings.Builder
	fmt.Fprintf(&answer, "Recorded the draft QA Finding %s. A user reviews it in the dashboard.\n", f.ID)
	for _, r := range f.CodeReferences {
		fmt.Fprintf(&answer, "%s@%s %s:%d-%d\n", r.RepositoryName, r.Commit, r.Path, r.StartLine, r.EndLine)
	}
	return answer.String(), nil
}

// draft returns Forbidden when the user of the turn lacks a permission,
// NotFound when the turn is gone, QAFindingLimitReached, or an *InvalidField.
func (uc QAFindingUsecase) draft(ctx context.Context, scope TurnScope, in findingDraftInput) (f QAFinding, err error) {
	f = QAFinding{ProjectID: scope.ProjectID, Status: FindingDraft, Origin: FindingByAgent, ChatThreadID: scope.ThreadID, ChatTurnID: scope.TurnID,
		CreatedBy: scope.User, Environment: scope.Environment}
	defer func() { uc.auditCreate(ctx, f, err) }()
	user, err := ProjectProfile(ctx, uc.Repo, scope.ProjectID, scope.User.ID)
	if errors.Is(err, NotFound) || err == nil && !user.May("qa_findings:create") {
		return f, Forbidden
	}
	if err != nil {
		return f, err
	}
	// The environment can be deleted while the turn runs.
	if _, err = uc.Repo.TargetEnvironments(ctx, scope.ProjectID, scope.Environment.ID); errors.Is(err, NotFound) {
		f.Environment.ID = ""
	} else if err != nil {
		return f, err
	}
	in.TestRunID = CanonicalID(in.TestRunID)
	locations, err := uc.scannedCode(ctx, scope, in)
	if err != nil {
		return f, err
	}
	err = uc.complete(ctx, user, &f, QAFindingPatch{Title: &in.Title, Description: &in.Description, Severity: &in.Severity, Steps: &in.Steps,
		TestRunID: &in.TestRunID, CodeReferences: &locations}, scope.Hide.Strict())
	if err != nil {
		return f, err
	}
	stored, err := uc.Repo.InsertQAFindingDraft(ctx, f, maxTurnFindings)
	if err == nil && !stored {
		err = QAFindingLimitReached
	}
	return f, err
}

// scannedCode turns the code references of the agent into locations. One
// without a commit is at the commit that the turn sees in /repos.
func (uc QAFindingUsecase) scannedCode(ctx context.Context, scope TurnScope, in findingDraftInput) ([]CodeLocation, error) {
	if len(in.CodeReferences) > maxFindingReferences {
		return nil, tooManyReferences
	}
	locations := make([]CodeLocation, len(in.CodeReferences))
	for i, r := range in.CodeReferences {
		folder := slices.IndexFunc(scope.Workspace.Repositories, func(w WorkspaceRepository) bool { return w.Name == r.Repository })
		if folder < 0 {
			return nil, invalidFinding("codeReferences."+strconv.Itoa(i)+".repository", "Must be the name of a folder in /repos")
		}
		repository := scope.Workspace.Repositories[folder]
		location := CodeLocation{RepositoryID: repository.RepositoryID, Commit: strings.ToLower(r.Commit), Path: r.Path, StartLine: r.StartLine, EndLine: r.EndLine}
		if strings.HasPrefix(repository.Commit, location.Commit) { // Also without a commit.
			branch, err := uc.scannedBranch(ctx, scope.ProjectID, repository.RepositoryRef)
			if err != nil {
				return nil, err
			}
			location.Branch, location.Commit = branch, repository.Commit
		}
		locations[i] = location
	}
	return locations, nil
}

// scannedBranch returns the branch that ref names. It returns none for a tag
// or a commit, and when the branch or the repository was deleted since the
// turn began.
func (uc QAFindingUsecase) scannedBranch(ctx context.Context, projectID string, ref RepositoryRef) (string, error) {
	reader, err := uc.Code.Open(ctx, projectID, ref.RepositoryID)
	if errors.Is(err, NotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	branch := strings.TrimPrefix(ref.Ref, "refs/heads/")
	_, exists, err := branchTip(ctx, reader, branch)
	if err != nil || !exists {
		return "", err
	}
	return branch, nil
}
