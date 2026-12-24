package qaindex_test

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"edgerunner/internal/qaindex"
)

func TestTestSpecOfANewProject(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile("../../internal/gitstore/template/tests/api/availability.spec.ts")
	if err != nil {
		t.Fatal(err)
	}
	want := qaindex.TestSpec{Scenarios: []string{"scenarios/availability.md"}, Tags: map[string]int{"@smoke": 1}, Count: 1,
		Tests: []qaindex.Test{{Title: "the API answers", Line: 4, Tags: []string{"@smoke"}}}}
	if got := qaindex.ParseTestSpec(string(content)); !reflect.DeepEqual(got, want) {
		t.Errorf("ParseTestSpec() = %+v, want %+v", got, want)
	}
}

func TestParseTestSpec(t *testing.T) {
	t.Parallel()
	type tests = []qaindex.Test
	for _, tt := range []struct {
		name, content string
		want          tests
		problems      []qaindex.Problem
	}{
		{"tags in titles and details", "test('pays @uat by card @a.b', { tag: ['@smoke', \"@edge\"], annotation: { type: '@no' } }, async () => {});",
			tests{{Title: "pays @uat by card @a.b", Line: 1, Tags: []string{"@uat", "@a.b", "@smoke", "@edge"}}}, nil},
		{"the same tag twice", "test('pays @uat', { 'tag': '@uat' }, f);", tests{{Title: "pays @uat", Line: 1, Tags: []string{"@uat"}}}, nil},
		{"tags of describe blocks", `
test.describe('cart', { tag: '@regression' }, () => {
  test.describe.serial('full @edge', () => {
    test('buys', () => {});
  });
  test('empties', () => {});
});
test('outside', () => {});`,
			tests{{Title: "cart › full @edge › buys", Line: 4, Tags: []string{"@regression", "@edge"}},
				{Title: "cart › empties", Line: 6, Tags: []string{"@regression"}}, {Title: "outside", Line: 8}}, nil},
		{"describe blocks without a title", "test.describe(() => { test('a', f); }); test.describe(function () { test('b', f); });",
			tests{{Title: "a", Line: 1}, {Title: "b", Line: 1}}, nil},
		{"modifiers", "test.only('a @x', f); test.skip('b', f); test.fixme('c', f); test.fail('d', f); test.skip(isMobile, 'not on phones'); test.skip(); " +
			"test.slow(); test.step('no @y', f); test.describe.configure({ mode: 'serial' });",
			tests{{Title: "a @x", Line: 1, Tags: []string{"@x"}}, {Title: "b", Line: 1}, {Title: "c", Line: 1}, {Title: "d", Line: 1}}, nil},
		{"code that only looks like tests", "// test('a @x', f)\n/* test('b @x', f) */\nconst s = \"test('c @x', f)\"; const t = `test('d @x', f)`; " +
			"/test('e @x')/.test('f @x'); my.test('g @x', f); const n = 4 / 2; test('h', f); // /",
			tests{{Title: "h", Line: 3}}, nil},
		{"another name for test", "import { test as it, expect } from '@playwright/test';\nit('works @x', f);",
			tests{{Title: "works @x", Line: 2, Tags: []string{"@x"}}}, nil},
		{"escapes and plain templates", "test('it\\'s \\u0040ok \\x41\\n@x', f); test(`plain @y`, f);",
			tests{{Title: "it's @ok A @x", Line: 1, Tags: []string{"@ok", "@x"}}, {Title: "plain @y", Line: 1, Tags: []string{"@y"}}}, nil},
		{"computed titles", "for (const x of all) test(`${x.name({ a: `}` })} is sold @smoke`, f);\ntest(title, f);\ntest('a' + b, f);",
			tests{{Title: "… is sold @smoke", Line: 1, Tags: []string{"@smoke"}, Computed: true}, {Line: 2, Computed: true}, {Title: "a…", Line: 3, Computed: true}},
			[]qaindex.Problem{qaindex.ComputedTitles}},
		{"computed tags", "test('a', { tag: SMOKE }, f); test('b', { tag: ['@x', ...more] }, f); test('c', details, f); test('d', { tag }, f); " +
			"test('e', { ...details }, f); test('f', body); test('g', page => {}); test('h', { tag: on ? '@x' : '@y' }, f);",
			tests{{Title: "a", Line: 1, Computed: true}, {Title: "b", Line: 1, Tags: []string{"@x"}, Computed: true}, {Title: "c", Line: 1, Computed: true},
				{Title: "d", Line: 1, Computed: true}, {Title: "e", Line: 1, Computed: true}, {Title: "f", Line: 1}, {Title: "g", Line: 1}, {Title: "h", Line: 1, Computed: true}},
			[]qaindex.Problem{qaindex.ComputedTags}},
		{"tags that no run can select", "test('a @größe', { tag: '@with space' }, f);", tests{{Title: "a @größe", Line: 1}}, []qaindex.Problem{qaindex.UnusableTags}},
		{"no tests", "export const x = 1;", nil, []qaindex.Problem{qaindex.NoTests}},
		{"cut off", "test.describe('a', () => { test('b @x', async ({ page }) => { await page.goto('", tests{{Title: "a › b @x", Line: 1, Tags: []string{"@x"}}}, nil},
		{"stray brackets", ")]}{ test('a', f) } ) test('b', f)", tests{{Title: "a", Line: 1}, {Title: "b", Line: 1}}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := qaindex.ParseTestSpec(tt.content)
			if !reflect.DeepEqual(got.Tests, tt.want) || !reflect.DeepEqual(got.Problems, tt.problems) || got.Count != len(tt.want) {
				t.Errorf("ParseTestSpec() = %+v\nwant %+v %v", got, tt.want, tt.problems)
			}
		})
	}
}

func TestTestSpecIsBounded(t *testing.T) {
	t.Parallel()
	got := qaindex.ParseTestSpec(strings.Repeat("test('"+strings.Repeat("x", 500)+" @x', f);\n", 1000))
	if len(got.Tests) != 200 || got.Count != 1000 || got.Tags["@x"] != 1000 || utf8.RuneCountInString(got.Tests[0].Title) != 300 ||
		!reflect.DeepEqual(got.Problems, []qaindex.Problem{qaindex.Truncated}) {
		t.Errorf("%d of %d tests, tags %v, %v", len(got.Tests), got.Count, got.Tags, got.Problems)
	}
}

// hostileFileTimeout is far more than a file needs, also on a busy machine.
const hostileFileTimeout = time.Minute

// Each of these would take hours if the time grew with the square of the size.
func TestHostileFilesAreParsedInTime(t *testing.T) {
	t.Parallel()
	for _, part := range []string{"(/[", "test.describe('a', () => { test('b', f); ", "test(", "`${", "test('a', [{", "\\", "### a (", "a/"} {
		content := strings.Repeat(part, 1<<20/len(part))
		wantInTime(t, "Test Spec of "+part, func() { qaindex.ParseTestSpec(content) })
		wantInTime(t, "Scenario of "+part, func() { qaindex.ParseScenario(content) })
	}
	tagged := "test.describe('" + strings.Repeat("@a ", 1<<18) + "', () => {" + strings.Repeat("test('b', f);", 20_000)
	wantInTime(t, "Test Spec with many tags", func() { qaindex.ParseTestSpec(tagged) })
}

func wantInTime(t *testing.T, what string, parse func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		parse()
	}()
	select {
	case <-done:
	case <-time.After(hostileFileTimeout):
		t.Fatalf("%s is not parsed within %v", what, hostileFileTimeout)
	}
}

// Test Specs are untrusted. Whatever they hold, parsing ends and returns text
// that the API can carry.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{"test('a @x', { tag: ['@y'] }, async () => {});", "test(`a ${b(`c ${'}'}`)} d`, /x[/]\\//, f)", "test.describe('",
		"`${`${`${", "test\\u{110000}('\\u{110000}\\ud800')", "# A (edge)\n```", "test('a',", "test("} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, content string) {
		spec := qaindex.ParseTestSpec(content)
		if len(spec.Tests) > spec.Count {
			t.Errorf("%d tests of %d", len(spec.Tests), spec.Count)
		}
		for _, test := range spec.Tests {
			if !utf8.ValidString(test.Title) {
				t.Errorf("title %q is not UTF-8", test.Title)
			}
		}
		if scenario := qaindex.ParseScenario(content); !utf8.ValidString(scenario.Title) {
			t.Errorf("title %q is not UTF-8", scenario.Title)
		}
	})
}
