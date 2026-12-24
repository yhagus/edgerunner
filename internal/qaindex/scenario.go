// Package qaindex reads what QA Assets say about themselves: the cases of
// Scenarios and the tags of Test Specs. Both are untrusted text that a user or
// an agent wrote. Nothing is executed, malformed files give what can be read,
// and the size of every result is limited.
package qaindex

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// maxTitle cuts titles, in characters.
	maxTitle = 300
	// maxEntries is how many cases or tests of a file are listed.
	maxEntries = 200
	// maxLinks is how many files a file can link to.
	maxLinks = 50
)

// Class classifies a case of a Scenario.
type Class string

// The classifications.
const (
	Positive Class = "positive"
	Negative Class = "negative"
	Edge     Class = "edge"
	Security Class = "security"
)

// Problem says why the index of a file may be incomplete.
type Problem string

// The problems.
const (
	// NoTitle means that a Scenario has no heading for its title.
	NoTitle Problem = "no_title"
	// UnclassifiedCases means that a case names no known classification.
	UnclassifiedCases Problem = "unclassified_cases"
	// NoTests means that no test was found in a Test Spec.
	NoTests Problem = "no_tests"
	// ComputedTitles means that titles are known only when the tests run, and
	// so are the tags in them.
	ComputedTitles Problem = "computed_titles"
	// ComputedTags means that tags are not written as plain text.
	ComputedTags Problem = "computed_tags"
	// UnusableTags means that a tag has characters that no selection accepts.
	UnusableTags Problem = "unusable_tags"
	// Truncated means that the file has more cases or tests than are listed.
	Truncated Problem = "truncated"
	// Unreadable means that the file is binary, too large, or beyond what is
	// read of one Project.
	Unreadable Problem = "unreadable"
)

// Scenario is what a Scenario file says. The format is that of the files a new
// Project gets: a title as the first heading, and one heading for each case
// that ends with its classification in parentheses.
type Scenario struct {
	// Title is empty when the file has none.
	Title string
	Cases []Case
	// TestSpecs are the paths of Test Specs that the text names.
	TestSpecs []string
	Problems  []Problem
}

// Case is one case of a Scenario.
type Case struct {
	Title string
	// Class is empty when the heading has no known classification.
	Class Class
	Line  int
}

var (
	heading        = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	codeFence      = regexp.MustCompile("^ {0,3}(```+|~~~+)")
	classification = regexp.MustCompile(`(?i)^(.*?)[ \t]*\([ \t]*(positive|negative|edge|security)[ \t]*\)$`)
	specPath       = regexp.MustCompile(`(?:[\w.@-]+/)*[\w.@-]+\.(?:spec|test)\.[cm]?[jt]sx?\b`)
	scenarioPath   = regexp.MustCompile(`scenarios/(?:[\w.@-]+/)*[\w.@-]+\.md\b`)
)

// ParseScenario reads the Markdown of a Scenario.
func ParseScenario(content string) Scenario {
	content = strings.ReplaceAll(strings.ToValidUTF8(content, "\uFFFD"), "\r\n", "\n")
	out := Scenario{TestSpecs: links(specPath, content)}
	// titleClass is the classification in the title, for a file that is one case.
	var titleClass Class
	titleLine := 0
	inCases, unclassified, truncated := false, false, false
	for _, h := range headings(content) {
		title, class := classify(h.text)
		if out.Title == "" && h.level == 1 {
			out.Title, titleClass, titleLine = title, class, h.line
			continue
		}
		if class == "" && h.level <= 2 {
			inCases = h.level == 2 && strings.EqualFold(title, "cases")
			continue
		}
		if class == "" && (!inCases || h.level != 3) {
			continue
		}
		if len(out.Cases) == maxEntries {
			truncated = true
			break
		}
		unclassified = unclassified || class == ""
		out.Cases = append(out.Cases, Case{Title: title, Class: class, Line: h.line})
	}
	if titleClass != "" && len(out.Cases) == 0 {
		out.Cases = []Case{{Title: out.Title, Class: titleClass, Line: titleLine}}
	}
	out.Problems = problems(map[Problem]bool{NoTitle: out.Title == "", UnclassifiedCases: unclassified, Truncated: truncated})
	return out
}

type headingLine struct {
	level, line int
	text        string
}

// headings returns the headings of Markdown. Front matter and code have none.
func headings(content string) []headingLine {
	var found []headingLine
	fence := ""
	frontMatter := strings.HasPrefix(content, "---\n")
	number := 0
	for line := range strings.SplitSeq(content, "\n") {
		number++
		if frontMatter {
			frontMatter = number == 1 || line != "---"
			continue
		}
		if mark := codeFence.FindStringSubmatch(line); mark != nil {
			switch {
			case fence == "":
				fence = mark[1]
			case strings.HasPrefix(mark[1], fence):
				fence = ""
			}
			continue
		}
		if match := heading.FindStringSubmatch(line); fence == "" && match != nil && match[2] != "" {
			found = append(found, headingLine{level: len(match[1]), line: number, text: match[2]})
		}
	}
	return found
}

// classify splits a heading into its text and its classification.
func classify(text string) (string, Class) {
	if match := classification.FindStringSubmatch(text); match != nil && match[1] != "" {
		return cut(match[1]), Class(strings.ToLower(match[2]))
	}
	return cut(text), ""
}

// cut shortens text to maxTitle characters.
func cut(text string) string {
	if utf8.RuneCountInString(text) <= maxTitle {
		return text
	}
	return string([]rune(text)[:maxTitle])
}

// links returns the paths in text that pattern finds, from the root of the QA
// Assets and each once.
func links(pattern *regexp.Regexp, text string) []string {
	var found []string
	for _, name := range pattern.FindAllString(text, 4*maxLinks) {
		// This drops the way from a file in a folder to the root.
		name = strings.TrimPrefix(path.Clean("/"+name), "/")
		if !slices.Contains(found, name) && len(found) < maxLinks {
			found = append(found, name)
		}
	}
	return found
}

// problems lists those that are present, in a stable order.
func problems(present map[Problem]bool) []Problem {
	var list []Problem
	for problem, yes := range present {
		if yes {
			list = append(list, problem)
		}
	}
	slices.Sort(list)
	return list
}
