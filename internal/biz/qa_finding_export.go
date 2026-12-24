package biz

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var findingStatusLabels = map[FindingStatus]string{
	FindingDraft: "Draft", FindingOpen: "Open", FindingInProgress: "In progress", FindingResolved: "Resolved", FindingDismissed: "Dismissed",
}

var findingSeverityLabels = map[FindingSeverity]string{
	SeverityCritical: "Critical", SeverityHigh: "High", SeverityMedium: "Medium", SeverityLow: "Low",
}

// codeLanguage is a file name extension that can name the language of a code
// block.
var codeLanguage = regexp.MustCompile(`^\.[A-Za-z0-9]{1,10}$`)

// Export returns a finding as a bug report in Markdown, with the name of a
// file for it. The report says everything by itself, and links to the
// dashboard for what still exists there.
func (uc QAFindingUsecase) Export(ctx context.Context, projectID, id string) (filename, markdown string, err error) {
	f, err := uc.Find(ctx, projectID, id)
	if err != nil {
		return "", "", err
	}
	return "qa-finding-" + f.ID + ".md", findingReport(f, uc.Dashboard+"/projects/"+f.ProjectID), nil
}

// findingReport writes the report. dashboard is the address of the Project in
// the web dashboard.
func findingReport(f QAFinding, dashboard string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", markdownLine(f.Title))
	fmt.Fprintf(&b, "- **Severity:** %s\n", findingSeverityLabels[f.Severity])
	b.WriteString("- **Status:** " + findingStatusLabels[f.Status])
	if f.Status == FindingDraft && f.Origin == FindingByAgent {
		b.WriteString(", written by the agent and not reviewed yet")
	}
	b.WriteString("\n")
	if e := f.Environment; e.Name != "" {
		fmt.Fprintf(&b, "- **Environment:** %s (web %s, API %s)\n", markdownLine(e.Name), markdownCode(e.WebBaseURL), markdownCode(e.APIBaseURL))
	}
	fmt.Fprintf(&b, "- **QA Finding:** %s\n", markdownLink(f.ID, dashboard+"/qa-findings/"+f.ID))

	if f.Description != "" {
		b.WriteString("\n## Description\n\n" + markdownText(f.Description, "") + "\n")
	}
	if len(f.Steps) > 0 {
		b.WriteString("\n## Steps to reproduce\n\n")
	}
	for i, step := range f.Steps {
		number := strconv.Itoa(i+1) + ". "
		b.WriteString(number + markdownText(step, strings.Repeat(" ", len(number))) + "\n")
	}
	if len(f.CodeReferences) > 0 {
		b.WriteString("\n## Code\n")
	}
	for _, reference := range f.CodeReferences {
		writeCodeReference(&b, reference, dashboard)
	}
	writeEvidence(&b, f, dashboard)
	return b.String()
}

func writeCodeReference(b *strings.Builder, r CodeReference, dashboard string) {
	lines := strconv.Itoa(r.StartLine)
	if r.EndLine != r.StartLine {
		lines += "-" + strconv.Itoa(r.EndLine)
	}
	target := ""
	if r.Available {
		// The commit, not the branch: the link has to keep showing this code.
		query := url.Values{"repo": {r.RepositoryID}, "ref": {r.Commit}, "path": {r.Path}, "line": {lines}}
		target = dashboard + "/explorer?" + query.Encode()
	}
	b.WriteString("\n" + markdownLink(r.RepositoryName+"@"+r.Commit+" "+r.Path+":"+lines, target))
	if r.Branch != "" {
		b.WriteString(" on branch " + markdownCode(r.Branch))
	}
	if r.ExcerptTruncated {
		b.WriteString(" (shortened)")
	}
	b.WriteString("\n")
	if r.Excerpt != "" {
		language := path.Ext(r.Path)
		if !codeLanguage.MatchString(language) {
			language = ""
		}
		b.WriteString("\n" + markdownCodeBlock(r.Excerpt, strings.TrimPrefix(language, ".")))
	}
}

func writeEvidence(b *strings.Builder, f QAFinding, dashboard string) {
	if f.TestRun.ID == "" {
		return
	}
	target := func(address string, available bool) string {
		if !available {
			return ""
		}
		return address
	}
	words := func(value string) string { return strings.ReplaceAll(value, "_", " ") }
	run := dashboard + "/test-runs/" + f.TestRun.ID
	fmt.Fprintf(b, "\n## Evidence\n\n- Test Run %s: %s, %s, %s\n", markdownLink(f.TestRun.ID, target(run, f.TestRun.Available)),
		words(string(f.TestRun.Status)), words(string(f.TestRun.Mode)), f.TestRun.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"))
	for _, a := range f.Artifacts {
		fmt.Fprintf(b, "- %s %s", words(string(a.Kind)), markdownLink(a.Name, target(run+"/artifacts/"+a.ID, a.Available)))
		if !a.Available {
			b.WriteString(" (no longer stored)")
		}
		b.WriteString("\n")
	}
}

// markdownLink shows text as code that leads to target, if there is one.
// target is an address without spaces and brackets.
func markdownLink(text, target string) string {
	if target == "" {
		return markdownCode(text)
	}
	return "[" + markdownCode(text) + "](" + target + ")"
}
