package biz

import (
	"cmp"
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"edgerunner/internal/qaindex"
)

const (
	// maxIndexedProjects is how many Projects an AssetIndex keeps in memory.
	maxIndexedProjects = 50
	// maxIndexRead is how many bytes of new files one index reads.
	maxIndexRead = 64 << 20
	// maxIndexEntries is how many cases and tests of a Project are listed.
	maxIndexEntries = 10_000
)

// PlatformTags are the tags that Test Specs use by convention. Others work the
// same way.
var PlatformTags = []string{"@smoke", "@regression", "@uat", "@edge", "@api", "@ui"}

// testSpecName matches the names of Test Specs, as Playwright does by default.
var testSpecName = regexp.MustCompile(`\.(spec|test)\.[cm]?[jt]sx?$`)

// Scenario is a Scenario file of a Project.
type Scenario struct {
	Path string
	qaindex.Scenario
	// TestSpecs are those that either side names.
	TestSpecs []LinkedAsset
}

// Classes returns the classifications of the cases, each once.
func (s Scenario) Classes() []qaindex.Class {
	var classes []qaindex.Class
	for _, c := range s.Cases {
		if c.Class != "" && !slices.Contains(classes, c.Class) {
			classes = append(classes, c.Class)
		}
	}
	return classes
}

// TestSpec is a Test Spec file of a Project.
type TestSpec struct {
	Path string
	qaindex.TestSpec
	// Scenarios are those that either side names.
	Scenarios []LinkedAsset
}

// Folders of the Test Specs of each kind, as in the QA Assets of a new Project.
const (
	browserSpecs = "tests/browser/"
	apiSpecs     = "tests/api/"
)

// Kind is "browser" or "api", or empty for a Test Spec in another folder.
func (s TestSpec) Kind() string {
	switch {
	case strings.HasPrefix(s.Path, browserSpecs):
		return "browser"
	case strings.HasPrefix(s.Path, apiSpecs):
		return "api"
	default:
		return ""
	}
}

// LinkedAsset is a file that another one names. It may be missing.
type LinkedAsset struct {
	Path   string
	Exists bool
}

// TestTag is a tag with how often the Test Specs of a Project use it.
type TestTag struct {
	Name         string
	Platform     bool
	Specs, Tests int
}

// ProjectIndex is what the QA Assets of a Project test at one commit. It is
// shared: don't change it.
type ProjectIndex struct {
	// Commit is empty when there is none yet.
	Commit string
	// Scenarios and TestSpecs are ordered by path.
	Scenarios []Scenario
	TestSpecs []TestSpec
	// versions holds the version of each file, so that the next index only
	// reads what changed.
	versions map[string]string
}

// ScenarioFilter selects Scenarios. Empty fields match every one.
type ScenarioFilter struct {
	Class qaindex.Class
	// Tags match a Scenario when one of its Test Specs has one of them.
	Tags   []string
	Search string
}

// TestSpecFilter selects Test Specs. Empty fields match every one.
type TestSpecFilter struct {
	Kind   string
	Tags   []string
	Search string
}

// AssetFile is a file of the QA Assets.
type AssetFile struct {
	Path string
	// Version identifies the content.
	Version string
	// Read returns the content, or ok false when it is binary or too large.
	Read func() (content []byte, ok bool, err error)
}

// AssetWalker reads all QA Assets of a Project at once.
type AssetWalker interface {
	// LatestCommit returns the ID of the latest commit, or empty when there is
	// none. It returns NotFound for an unknown Project.
	LatestCommit(ctx context.Context, projectID string) (string, error)
	// WalkLatest calls visit for each file of the latest commit in the order of
	// the paths, and returns the ID of that commit.
	WalkLatest(ctx context.Context, projectID string, visit func(AssetFile) error) (string, error)
}

// AssetIndex finds the Scenarios and Test Specs of Projects. The QA Assets are
// its only source: each call checks the latest commit, so every kind of change
// shows at once, in every process. It is safe for concurrent use.
type AssetIndex struct {
	Assets AssetWalker

	mu       sync.Mutex
	projects map[string]*ProjectIndex
	// recent lists the Projects in projects, the latest used last.
	recent []string
}

// Project returns the index of the Project's latest commit, or NotFound.
func (x *AssetIndex) Project(ctx context.Context, projectID string) (*ProjectIndex, error) {
	commit, err := x.Assets.LatestCommit(ctx, projectID)
	if err != nil {
		return nil, err
	}
	known := x.known(projectID)
	if known != nil && known.Commit == commit {
		return known, nil
	}
	index, err := x.build(ctx, projectID, known)
	if err != nil {
		return nil, err
	}
	x.keep(projectID, index)
	return index, nil
}

func (x *AssetIndex) known(projectID string) *ProjectIndex {
	x.mu.Lock()
	defer x.mu.Unlock()
	index := x.projects[projectID]
	if index != nil {
		x.use(projectID)
	}
	return index
}

func (x *AssetIndex) keep(projectID string, index *ProjectIndex) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.projects == nil {
		x.projects = map[string]*ProjectIndex{}
	}
	x.projects[projectID] = index
	x.use(projectID)
	if len(x.recent) > maxIndexedProjects {
		delete(x.projects, x.recent[0])
		x.recent = slices.Delete(x.recent, 0, 1)
	}
}

// use makes the Project the latest used. The caller holds mu.
func (x *AssetIndex) use(projectID string) {
	x.recent = append(slices.DeleteFunc(x.recent, func(id string) bool { return id == projectID }), projectID)
}

// build reads the Project's latest commit. It takes files that did not change
// from known, which may be nil.
func (x *AssetIndex) build(ctx context.Context, projectID string, known *ProjectIndex) (*ProjectIndex, error) {
	if known == nil {
		known = &ProjectIndex{}
	}
	index := &ProjectIndex{versions: map[string]string{}}
	read := 0
	// parse calls use with the content of file, or readable false.
	parse := func(file AssetFile, use func(content string, readable bool)) error {
		if read >= maxIndexRead {
			delete(index.versions, file.Path) // To be read when others stay the same.
			use("", false)
			return nil
		}
		content, ok, err := file.Read()
		if err != nil {
			return err
		}
		read += len(content)
		use(string(content), ok)
		return nil
	}
	commit, err := x.Assets.WalkLatest(ctx, projectID, func(file AssetFile) error {
		unchanged := known.versions[file.Path] == file.Version
		switch {
		case strings.HasPrefix(file.Path, "scenarios/") && path.Ext(file.Path) == ".md":
			index.versions[file.Path] = file.Version
			if i, ok := findPath(known.Scenarios, file.Path, scenarioPath); ok && unchanged {
				index.Scenarios = append(index.Scenarios, known.Scenarios[i])
				return nil
			}
			return parse(file, func(content string, readable bool) {
				parsed := qaindex.Scenario{Problems: []qaindex.Problem{qaindex.Unreadable}}
				if readable {
					parsed = qaindex.ParseScenario(content)
				}
				parsed.Title = cmp.Or(parsed.Title, path.Base(file.Path))
				index.Scenarios = append(index.Scenarios, Scenario{Path: file.Path, Scenario: parsed})
			})
		case testSpecName.MatchString(file.Path) && !strings.HasPrefix(file.Path, conflictsFolder):
			index.versions[file.Path] = file.Version
			if i, ok := findPath(known.TestSpecs, file.Path, testSpecPath); ok && unchanged {
				index.TestSpecs = append(index.TestSpecs, known.TestSpecs[i])
				return nil
			}
			return parse(file, func(content string, readable bool) {
				parsed := qaindex.TestSpec{Problems: []qaindex.Problem{qaindex.Unreadable}}
				if readable {
					parsed = qaindex.ParseTestSpec(content)
				}
				index.TestSpecs = append(index.TestSpecs, TestSpec{Path: file.Path, TestSpec: parsed})
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	index.Commit = commit
	index.limitEntries()
	index.link()
	return index, nil
}

// conflictsFolder holds copies that agent turns could not commit in place. No
// Test Run executes them.
const conflictsFolder = "conflicts/"

func scenarioPath(s Scenario) string { return s.Path }
func testSpecPath(s TestSpec) string { return s.Path }

// findPath finds the file with the path in files, which are ordered by it.
func findPath[T any](files []T, path string, pathOf func(T) string) (int, bool) {
	return slices.BinarySearchFunc(files, path, func(file T, path string) int { return strings.Compare(pathOf(file), path) })
}

// limitEntries empties the lists of cases and tests beyond maxIndexEntries.
// The counts and tags stay.
func (x *ProjectIndex) limitEntries() {
	left := maxIndexEntries
	truncated := func(problems []qaindex.Problem) []qaindex.Problem {
		if slices.Contains(problems, qaindex.Truncated) {
			return problems
		}
		return append(slices.Clone(problems), qaindex.Truncated)
	}
	for i := range x.Scenarios {
		s := &x.Scenarios[i]
		if left -= len(s.Cases); left < 0 && len(s.Cases) > 0 {
			s.Cases, s.Problems = nil, truncated(s.Problems)
			delete(x.versions, s.Path) // To be read again when there is room.
		}
	}
	for i := range x.TestSpecs {
		s := &x.TestSpecs[i]
		if left -= len(s.Tests); left < 0 && len(s.Tests) > 0 {
			s.Tests, s.Problems = nil, truncated(s.Problems)
			delete(x.versions, s.Path)
		}
	}
}

// link connects Scenarios and Test Specs in both directions.
func (x *ProjectIndex) link() {
	scenarios, specs := map[string][]string{}, map[string][]string{}
	add := func(links map[string][]string, from, to string) {
		if !slices.Contains(links[from], to) {
			links[from] = append(links[from], to)
		}
	}
	for _, s := range x.Scenarios {
		for _, spec := range s.Scenario.TestSpecs {
			add(specs, s.Path, spec)
			add(scenarios, spec, s.Path)
		}
	}
	for _, s := range x.TestSpecs {
		for _, scenario := range s.TestSpec.Scenarios {
			add(scenarios, s.Path, scenario)
			add(specs, scenario, s.Path)
		}
	}
	for i := range x.Scenarios {
		x.Scenarios[i].TestSpecs = linkedAssets(specs[x.Scenarios[i].Path], func(path string) bool {
			_, ok := findPath(x.TestSpecs, path, testSpecPath)
			return ok
		})
	}
	for i := range x.TestSpecs {
		x.TestSpecs[i].Scenarios = linkedAssets(scenarios[x.TestSpecs[i].Path], func(path string) bool {
			_, ok := findPath(x.Scenarios, path, scenarioPath)
			return ok
		})
	}
}

// maxLinkedAssets is how many links of a file are listed.
const maxLinkedAssets = 100

func linkedAssets(paths []string, exists func(string) bool) []LinkedAsset {
	slices.Sort(paths)
	paths = paths[:min(len(paths), maxLinkedAssets)]
	linked := make([]LinkedAsset, len(paths))
	for i, path := range paths {
		linked[i] = LinkedAsset{Path: path, Exists: exists(path)}
	}
	return linked
}

// FindScenarios returns the Scenarios that filter selects.
func (x *ProjectIndex) FindScenarios(filter ScenarioFilter) []Scenario {
	var found []Scenario
	for _, s := range x.Scenarios {
		texts := []string{s.Path, s.Title}
		for _, c := range s.Cases {
			texts = append(texts, c.Title)
		}
		tagged := len(filter.Tags) == 0 || slices.ContainsFunc(s.TestSpecs, func(link LinkedAsset) bool {
			i, ok := findPath(x.TestSpecs, link.Path, testSpecPath)
			return ok && x.TestSpecs[i].hasTag(filter.Tags)
		})
		if tagged && (filter.Class == "" || slices.Contains(s.Classes(), filter.Class)) && containsText(texts, filter.Search) {
			found = append(found, s)
		}
	}
	return found
}

// FindTestSpecs returns the Test Specs that filter selects.
func (x *ProjectIndex) FindTestSpecs(filter TestSpecFilter) []TestSpec {
	var found []TestSpec
	for _, s := range x.TestSpecs {
		texts := []string{s.Path}
		for _, t := range s.Tests {
			texts = append(texts, t.Title)
		}
		if (len(filter.Tags) == 0 || s.hasTag(filter.Tags)) && (filter.Kind == "" || s.Kind() == filter.Kind) && containsText(texts, filter.Search) {
			found = append(found, s)
		}
	}
	return found
}

// hasTag reports whether a test of s has one of tags.
func (s TestSpec) hasTag(tags []string) bool {
	return slices.ContainsFunc(tags, func(tag string) bool { return s.Tags[tag] > 0 })
}

// containsText reports whether one of texts contains search in any case.
func containsText(texts []string, search string) bool {
	search = strings.ToLower(search)
	return slices.ContainsFunc(texts, func(text string) bool { return strings.Contains(strings.ToLower(text), search) })
}

// TestTags returns the platform's tags and then the others by name.
func (x *ProjectIndex) TestTags() []TestTag {
	tags := make([]TestTag, len(PlatformTags))
	position := map[string]int{}
	for i, name := range PlatformTags {
		tags[i], position[name] = TestTag{Name: name, Platform: true}, i
	}
	for _, s := range x.TestSpecs {
		for name, tests := range s.Tags {
			i, ok := position[name]
			if !ok {
				i = len(tags)
				tags, position[name] = append(tags, TestTag{Name: name}), i
			}
			tags[i].Specs++
			tags[i].Tests += tests
		}
	}
	slices.SortFunc(tags[len(PlatformTags):], func(a, b TestTag) int { return strings.Compare(a.Name, b.Name) })
	return tags
}
