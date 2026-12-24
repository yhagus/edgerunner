package biz

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	// platformToolTimeout bounds one call of a reading tool.
	platformToolTimeout = 30 * time.Second
	// defaultLogLimit and maxLogLimit bound a page of git_log.
	defaultLogLimit = 20
	maxLogLimit     = 100
	// maxLogMessage is how much of a commit message git_log shows.
	maxLogMessage = 1000
	// maxDiffText is where git_diff stops, which leaves room for its note
	// below what the agent reads of one answer.
	maxDiffText = 38_000
)

// RepositoryOpener opens the Tracked Repositories of a Project, as
// RepositoryExplorerUsecase does.
type RepositoryOpener interface {
	Open(ctx context.Context, projectID, id string) (GitReader, error)
}

// SecretNamer lists the names of Environment Secrets, as
// EnvironmentSecretUsecase does.
type SecretNamer interface {
	Names(ctx context.Context, projectID, environmentID string) ([]string, error)
}

// PlatformTools makes the tools of the Platform MCP server that read what
// only the control plane has: the mirrors and the names of Environment
// Secrets. Tools that run something are added to the turn next to these, by
// the use case that owns the run.
type PlatformTools struct {
	Repositories RepositoryOpener
	Secrets      SecretNamer
}

// ForTurn returns the tools for one turn. They see the Project, the Target
// Environment and the repositories given here and nothing else, whatever
// input the agent sends.
func (p PlatformTools) ForTurn(projectID, environmentID string, repositories []WorkspaceRepository) []AgentTool {
	g := gitTools{open: p.Repositories, projectID: projectID, repositories: repositories}
	names := AgentTool{
		Name:        "list_env_secret_names",
		Description: "List the names of the environment variables that hold the test credentials of the Target Environment. Test Specs read them from process.env. The values cannot be read here.",
		InputSchema: objectSchema(nil),
		Run: readingTool(func(ctx context.Context, _ struct{}) (string, error) {
			names, err := p.Secrets.Names(ctx, projectID, environmentID)
			if err != nil {
				return "", err
			}
			return cmp.Or(strings.Join(names, "\n"), "The Target Environment has no Environment Secrets."), nil
		}),
	}
	if len(repositories) == 0 {
		return []AgentTool{names}
	}
	return append(g.tools(), names)
}

// gitTools reads the Tracked Repositories of one turn.
type gitTools struct {
	open         RepositoryOpener
	projectID    string
	repositories []WorkspaceRepository
}

// toolProperty describes a field of a tool's input in JSON Schema.
type toolProperty map[string]any

func textProperty(description string) toolProperty {
	return toolProperty{"type": "string", "description": description}
}

func (g gitTools) tools() []AgentTool {
	repository := toolProperty{"type": "string", "enum": g.names(), "description": "Folder of the repository below /repos."}
	const refs = " A branch, a tag or a commit SHA."
	return []AgentTool{
		{
			Name:        "git_list_branches",
			Description: "List the branches of a Tracked Repository with their latest commit.",
			InputSchema: objectSchema(map[string]toolProperty{"repository": repository, "search": textProperty("Only branches whose name contains this text.")}, "repository"),
			Run:         readingTool(g.branches),
		},
		{
			Name:        "git_log",
			Description: "Show the commit history of a Tracked Repository, newest first.",
			InputSchema: objectSchema(map[string]toolProperty{
				"repository": repository,
				"ref":        textProperty("Where to start." + refs + " Default: the commit in /repos."),
				"path":       textProperty("Only commits that changed this file or directory, relative to the repository."),
				"limit":      {"type": "integer", "minimum": 1, "maximum": maxLogLimit, "description": fmt.Sprintf("Commits per page. Default: %d.", defaultLogLimit)},
				"cursor":     textProperty("Continues a previous answer, which names the cursor."),
			}, "repository"),
			Run: readingTool(g.log),
		},
		{
			Name: "git_diff",
			Description: "Show changes in a Tracked Repository: either what one commit changed (commit), or what head changed since it branched off from base (base and head). " +
				"Large diffs are cut; pass path to see one file or directory.",
			InputSchema: objectSchema(map[string]toolProperty{
				"repository": repository,
				"commit":     textProperty("The commit to show." + refs),
				"base":       textProperty("What to compare with." + refs),
				"head":       textProperty("What to compare." + refs + " Default: the commit in /repos."),
				"path":       textProperty("Only this file or directory, relative to the repository."),
			}, "repository"),
			Run: readingTool(g.diff),
		},
	}
}

func (g gitTools) names() []string {
	names := make([]string, len(g.repositories))
	for i, r := range g.repositories {
		names[i] = r.Name
	}
	return names
}

// reader opens the repository with the given folder name.
func (g gitTools) reader(ctx context.Context, name string) (GitReader, WorkspaceRepository, error) {
	i := slices.IndexFunc(g.repositories, func(r WorkspaceRepository) bool { return r.Name == name })
	if i < 0 {
		return nil, WorkspaceRepository{}, &ToolError{Message: fmt.Sprintf("Unknown repository %q. Use one of: %s.", name, strings.Join(g.names(), ", "))}
	}
	reader, err := g.open.Open(ctx, g.projectID, g.repositories[i].RepositoryID)
	return reader, g.repositories[i], err
}

type branchesInput struct {
	Repository string `json:"repository"`
	Search     string `json:"search"`
}

func (g gitTools) branches(ctx context.Context, in branchesInput) (string, error) {
	reader, _, err := g.reader(ctx, in.Repository)
	if err != nil {
		return "", err
	}
	refs, err := reader.Branches(ctx, in.Search)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, ref := range refs.Items {
		b.WriteString(ref.Name + " " + ref.Commit)
		if ref.Default {
			b.WriteString(" (default)")
		}
		b.WriteString("\n")
	}
	if refs.Truncated {
		b.WriteString("There are more branches. Pass search to find them.\n")
	}
	return cmp.Or(b.String(), "No branch matches."), nil
}

type logInput struct {
	Repository string `json:"repository"`
	Ref        string `json:"ref"`
	Path       string `json:"path"`
	Limit      int    `json:"limit"`
	Cursor     string `json:"cursor"`
}

func (g gitTools) log(ctx context.Context, in logInput) (string, error) {
	reader, repository, err := g.reader(ctx, in.Repository)
	if err != nil {
		return "", err
	}
	page, err := reader.Commits(ctx, CommitQuery{Ref: cmp.Or(in.Ref, repository.Commit), Path: in.Path, Cursor: in.Cursor,
		Limit: min(max(cmp.Or(in.Limit, defaultLogLimit), 1), maxLogLimit)})
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, commit := range page.Commits {
		writeCommit(&b, commit)
	}
	if page.Next != "" {
		fmt.Fprintf(&b, "There is more history. Continue with cursor %q.\n", page.Next)
	}
	return cmp.Or(b.String(), "No commit matches."), nil
}

// writeCommit describes a commit the way git log does. It leaves out the
// email address, which the agent has no use for.
func writeCommit(b *strings.Builder, commit GitCommit) {
	message := commit.Message
	if len(message) > maxLogMessage {
		message = strings.ToValidUTF8(message[:maxLogMessage], "") + "..."
	}
	fmt.Fprintf(b, "commit %s\nAuthor: %s\nDate: %s\n\n    %s\n\n", commit.SHA, commit.Author.Name,
		commit.Author.Time.Format(time.RFC3339), strings.ReplaceAll(message, "\n", "\n    "))
}

type diffInput struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	Base       string `json:"base"`
	Head       string `json:"head"`
	Path       string `json:"path"`
}

func (g gitTools) diff(ctx context.Context, in diffInput) (string, error) {
	if (in.Commit == "") == (in.Base == "") || in.Commit != "" && in.Head != "" {
		return "", &ToolError{Message: "Pass either commit, or base and head."}
	}
	reader, repository, err := g.reader(ctx, in.Repository)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if in.Commit != "" {
		shown, err := reader.CommitDiff(ctx, in.Commit, in.Path)
		if err != nil {
			return "", err
		}
		writeCommit(&b, shown.Commit)
		writeDiff(&b, shown.Diff)
		return b.String(), nil
	}
	compared, err := reader.Compare(ctx, in.Base, cmp.Or(in.Head, repository.Commit), in.Path)
	if err != nil {
		return "", err
	}
	fmt.Fprintf(&b, "%s..%s\n\n", cmp.Or(compared.MergeBase, compared.Base), compared.Head)
	writeDiff(&b, compared.Diff)
	return b.String(), nil
}

// writeDiff lists the changed files and then shows the changes, as far as
// they fit.
func writeDiff(b *strings.Builder, diff GitDiff) {
	fmt.Fprintf(b, "%d changed files\n", diff.Total)
	cut := diff.Truncated
	for _, file := range diff.Files {
		if b.Len() > maxDiffText/2 {
			cut = true
			break
		}
		fmt.Fprintf(b, "%s %s +%d -%d", file.Change, file.Path, file.Additions, file.Deletions)
		if file.OldPath != "" {
			fmt.Fprintf(b, " (was %s)", file.OldPath)
		}
		if file.Binary {
			b.WriteString(" (binary)")
		}
		b.WriteString("\n")
	}
	for _, file := range diff.Files {
		cut = cut || file.Truncated
		if len(file.Hunks) > 0 && !writeHunks(b, file) {
			cut = true
			break
		}
	}
	if cut {
		b.WriteString("\nThe diff is cut. Pass path to see the rest of a file.\n")
	}
}

// writeHunks writes the changes of a file as a unified diff. It returns
// false when it stopped early.
func writeHunks(b *strings.Builder, file GitFileDiff) bool {
	before, after := "a/"+cmp.Or(file.OldPath, file.Path), "b/"+file.Path
	if file.Change == GitAdded {
		before = "/dev/null"
	}
	if file.Change == GitDeleted {
		after = "/dev/null"
	}
	fmt.Fprintf(b, "\n--- %s\n+++ %s\n", before, after)
	for _, hunk := range file.Hunks {
		fmt.Fprintf(b, "@@ -%d,%d +%d,%d @@\n", hunk.OldStart, hunk.OldLines, hunk.NewStart, hunk.NewLines)
		for _, line := range hunk.Lines {
			if b.Len()+len(line.Text) > maxDiffText {
				return false
			}
			mark := map[GitLineKind]string{GitLineContext: " ", GitLineAdded: "+", GitLineDeleted: "-"}[line.Kind]
			b.WriteString(mark + line.Text + "\n")
			if line.NoNewline {
				b.WriteString("\\ No newline at end of file\n")
			}
		}
	}
	return true
}

// objectSchema returns the JSON Schema of an object.
func objectSchema(properties map[string]toolProperty, required ...string) json.RawMessage {
	if properties == nil {
		properties = map[string]toolProperty{}
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	encoded, err := json.Marshal(schema)
	if err != nil {
		panic(err) // Only constant values and folder names go in.
	}
	return encoded
}

// readingTool adapts run to AgentTool.Run: it decodes the input, bounds the
// time and explains failures to the agent.
func readingTool[In any](run func(context.Context, In) (string, error)) func(context.Context, json.RawMessage) (string, error) {
	return func(ctx context.Context, input json.RawMessage) (string, error) {
		var in In
		if err := decodeToolInput(input, &in); err != nil {
			return "", err
		}
		ctx, cancel := context.WithTimeout(ctx, platformToolTimeout)
		defer cancel()
		answer, err := run(ctx, in)
		return answer, explain(err)
	}
}

// decodeToolInput reads the input of a tool into in.
func decodeToolInput(input json.RawMessage, in any) error {
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(in); err != nil {
		return &ToolError{Message: "Invalid input: " + err.Error()}
	}
	return nil
}

// explain turns the failures that the agent can do something about into a
// ToolError.
func explain(err error) error {
	if invalid, ok := errors.AsType[*InvalidField](err); ok {
		return &ToolError{Message: invalid.Field + ": " + invalid.Reason}
	}
	for failure, message := range map[Failure]string{
		GitRefNotFound:             "There is no such branch, tag or commit.",
		GitPathNotFound:            "There is no such file or directory at that commit.",
		GitReadTimedOut:            "Reading took too long. Ask for less, for example with path.",
		TrackedRepositoryNotSynced: "The repository is not synced yet.",
	} {
		if errors.Is(err, failure) {
			return &ToolError{Message: message}
		}
	}
	return err
}
