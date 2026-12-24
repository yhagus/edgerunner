// Package qaindex_test covers what the platform reads from QA Asset files
// without running them.
package qaindex_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"edgerunner/internal/qaindex"
)

func TestScenarioOfANewProject(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile("../../internal/gitstore/template/scenarios/availability.md")
	if err != nil {
		t.Fatal(err)
	}
	want := qaindex.Scenario{Title: "Availability",
		Cases:     []qaindex.Case{{Title: "The web application opens", Class: qaindex.Positive, Line: 12}, {Title: "The API answers", Class: qaindex.Positive, Line: 17}},
		TestSpecs: []string{"tests/browser/availability.spec.ts", "tests/api/availability.spec.ts"}}
	if got := qaindex.ParseScenario(string(content)); !reflect.DeepEqual(got, want) {
		t.Errorf("ParseScenario() = %+v, want %+v", got, want)
	}
}

func TestParseScenario(t *testing.T) {
	t.Parallel()
	type cases = []qaindex.Case
	for _, tt := range []struct {
		name, content string
		want          qaindex.Scenario
	}{
		{"every classification in any case", "# Login\n## Cases\n### A (Positive)\n### B (NEGATIVE)\n### C (edge)\n### D ( security )\n",
			qaindex.Scenario{Title: "Login", Cases: cases{{Title: "A", Class: qaindex.Positive, Line: 3}, {Title: "B", Class: qaindex.Negative, Line: 4},
				{Title: "C", Class: qaindex.Edge, Line: 5}, {Title: "D", Class: qaindex.Security, Line: 6}}}},
		{"cases outside the section, and other brackets", "# Login\n## Locks the account (negative)\n## Notes (draft)\n",
			qaindex.Scenario{Title: "Login", Cases: cases{{Title: "Locks the account", Class: qaindex.Negative, Line: 2}}}},
		{"cases without a known classification", "# Login\n## Cases\n### A\n### B (happy)\n## Notes\n### Not a case\n",
			qaindex.Scenario{Title: "Login", Cases: cases{{Title: "A", Line: 3}, {Title: "B (happy)", Line: 4}}, Problems: []qaindex.Problem{qaindex.UnclassifiedCases}}},
		{"a file that is one case", "# Rejects a wrong password (negative)\n",
			qaindex.Scenario{Title: "Rejects a wrong password", Cases: cases{{Title: "Rejects a wrong password", Class: qaindex.Negative, Line: 1}}}},
		{"front matter and code are no headings", "---\n# comment\ntitle: x\n---\n# Login #\n```sh\n# not (edge)\n```\n~~~\n## no (edge)\n",
			qaindex.Scenario{Title: "Login"}},
		{"no heading, Windows line ends", "Just text\r\nabout ../tests/api/a.spec.ts and tests/api/a.spec.ts\r\n",
			qaindex.Scenario{TestSpecs: []string{"tests/api/a.spec.ts"}, Problems: []qaindex.Problem{qaindex.NoTitle}}},
		{"empty", "", qaindex.Scenario{Problems: []qaindex.Problem{qaindex.NoTitle}}},
		{"bytes that are not UTF-8", "# Lo\xffgin\n", qaindex.Scenario{Title: "Lo\uFFFDgin"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := qaindex.ParseScenario(tt.content); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseScenario() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestScenarioIsBounded(t *testing.T) {
	t.Parallel()
	got := qaindex.ParseScenario("# " + strings.Repeat("ä", 1000) + "\n" + strings.Repeat("## A (edge)\n", 1000))
	if len([]rune(got.Title)) != 300 || len(got.Cases) != 200 || !reflect.DeepEqual(got.Problems, []qaindex.Problem{qaindex.Truncated}) {
		t.Errorf("title of %d characters, %d cases, %v", len([]rune(got.Title)), len(got.Cases), got.Problems)
	}
}
