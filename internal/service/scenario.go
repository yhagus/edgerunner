package service

import (
	"context"
	"maps"
	"slices"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
	"edgerunner/internal/qaindex"
)

// ScenarioService shows the Scenarios and Test Specs of Projects.
type ScenarioService struct {
	v1.UnimplementedScenarioServiceServer
	Index *biz.AssetIndex
}

func (s *ScenarioService) ListScenarios(ctx context.Context, in *v1.ListScenariosRequest) (*v1.ListScenariosResponse, error) {
	index, err := s.Index.Project(ctx, in.ProjectId)
	if err != nil {
		return nil, err
	}
	found := index.FindScenarios(biz.ScenarioFilter{Class: qaindex.Class(in.Classification), Tags: in.Tags, Search: in.Search})
	out := &v1.ListScenariosResponse{Total: int32(len(found)), Page: in.GetPage(), Limit: in.GetLimit(), CommitSha: index.Commit}
	for _, scenario := range pageOf(found, in) {
		out.Items = append(out.Items, scenarioView(scenario))
	}
	return out, nil
}

func (s *ScenarioService) ListTestSpecs(ctx context.Context, in *v1.ListTestSpecsRequest) (*v1.ListTestSpecsResponse, error) {
	index, err := s.Index.Project(ctx, in.ProjectId)
	if err != nil {
		return nil, err
	}
	found := index.FindTestSpecs(biz.TestSpecFilter{Kind: in.Kind, Tags: in.Tags, Search: in.Search})
	out := &v1.ListTestSpecsResponse{Total: int32(len(found)), Page: in.GetPage(), Limit: in.GetLimit(), CommitSha: index.Commit}
	for _, spec := range pageOf(found, in) {
		out.Items = append(out.Items, testSpecView(spec))
	}
	return out, nil
}

func (s *ScenarioService) ListTestTags(ctx context.Context, in *v1.ListTestTagsRequest) (*v1.ListTestTagsResponse, error) {
	index, err := s.Index.Project(ctx, in.ProjectId)
	if err != nil {
		return nil, err
	}
	out := &v1.ListTestTagsResponse{}
	for _, tag := range index.TestTags() {
		out.Items = append(out.Items, &v1.TestTagView{Tag: tag.Name, Platform: tag.Platform, TestSpecCount: int32(tag.Specs), TestCount: int32(tag.Tests)})
	}
	return out, nil
}

// pageOf returns the page of items that in asks for.
func pageOf[T any](items []T, in interface {
	GetPage() int32
	GetLimit() int32
}) []T {
	start := min(offset(in), len(items))
	return items[start:min(start+int(in.GetLimit()), len(items))]
}

func scenarioView(s biz.Scenario) *v1.ScenarioView {
	view := &v1.ScenarioView{Path: s.Path, Title: s.Title, Classifications: texts(s.Classes()), TestSpecs: linkedAssetViews(s.TestSpecs), Problems: texts(s.Problems)}
	for _, c := range s.Cases {
		view.Cases = append(view.Cases, &v1.ScenarioCase{Title: c.Title, Classification: string(c.Class), Line: int32(c.Line)})
	}
	return view
}

func testSpecView(s biz.TestSpec) *v1.TestSpecView {
	view := &v1.TestSpecView{Path: s.Path, Kind: s.Kind(), Tags: slices.Sorted(maps.Keys(s.Tags)), TestCount: int32(s.Count),
		Scenarios: linkedAssetViews(s.Scenarios), Problems: texts(s.Problems)}
	for _, t := range s.Tests {
		view.Tests = append(view.Tests, &v1.TestDeclaration{Title: t.Title, Line: int32(t.Line), Tags: t.Tags, Computed: t.Computed})
	}
	return view
}

func linkedAssetViews(links []biz.LinkedAsset) []*v1.LinkedAsset {
	views := make([]*v1.LinkedAsset, len(links))
	for i, link := range links {
		views[i] = &v1.LinkedAsset{Path: link.Path, Exists: link.Exists}
	}
	return views
}

// texts returns values of a text type as strings.
func texts[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = string(value)
	}
	return out
}
