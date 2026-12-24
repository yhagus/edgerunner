package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// QAFindingService serves the QA Findings of a Project.
type QAFindingService struct {
	v1.UnimplementedQaFindingServiceServer
	Findings biz.QAFindingUsecase
}

func (s *QAFindingService) ListQaFindings(ctx context.Context, in *v1.ListQaFindingsRequest) (*v1.ListQaFindingsResponse, error) {
	filter := biz.QAFindingFilter{Severity: biz.FindingSeverity(in.Severity), Status: biz.FindingStatus(in.Status), Search: in.Search}
	findings, total, err := s.Findings.Repo.QAFindings(ctx, in.ProjectId, filter, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListQaFindingsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, f := range findings {
		out.Items = append(out.Items, &v1.QaFindingSummary{Id: f.ID, ProjectId: f.ProjectID, Title: f.Title, Severity: string(f.Severity),
			Status: string(f.Status), Origin: string(f.Origin), TargetEnvironmentName: f.EnvironmentName, TestRunId: f.TestRunID,
			ArtifactCount: int32(f.Artifacts), CodeReferenceCount: int32(f.References), CreatedBy: &v1.QaFindingUser{Id: f.CreatedBy.ID, Name: f.CreatedBy.Name},
			CreatedAt: timestamppb.New(f.CreatedAt), UpdatedAt: timestamppb.New(f.UpdatedAt)})
	}
	return out, nil
}

func (s *QAFindingService) GetQaFinding(ctx context.Context, in *v1.GetQaFindingRequest) (*v1.QaFindingView, error) {
	return qaFindingView(s.Findings.Find(ctx, in.ProjectId, in.Id))
}

func (s *QAFindingService) CreateQaFinding(ctx context.Context, in *v1.CreateQaFindingRequest) (*v1.QaFindingView, error) {
	locations := codeLocations(in.CodeReferences)
	content := biz.QAFindingPatch{Title: &in.Title, Description: &in.Description, Severity: new(biz.FindingSeverity(in.Severity)),
		Steps: &in.Steps, ArtifactIDs: &in.ArtifactIds, CodeReferences: &locations}
	if in.Status != "" {
		content.Status = new(biz.FindingStatus(in.Status))
	}
	if in.TargetEnvironmentId != "" {
		content.EnvironmentID = &in.TargetEnvironmentId
	}
	if in.TestRunId != "" {
		content.TestRunID = &in.TestRunId
	}
	return qaFindingView(s.Findings.Create(ctx, Current(ctx).Profile, in.ProjectId, content))
}

func (s *QAFindingService) UpdateQaFinding(ctx context.Context, in *v1.UpdateQaFindingRequest) (*v1.QaFindingView, error) {
	patch := biz.QAFindingPatch{Title: in.Title, Description: in.Description, EnvironmentID: in.TargetEnvironmentId, TestRunID: in.TestRunId}
	if in.Severity != nil {
		patch.Severity = new(biz.FindingSeverity(*in.Severity))
	}
	if in.Status != nil {
		patch.Status = new(biz.FindingStatus(*in.Status))
	}
	if in.Steps != nil {
		patch.Steps = &in.Steps.Values
	}
	if in.ArtifactIds != nil {
		patch.ArtifactIDs = &in.ArtifactIds.Values
	}
	if in.CodeReferences != nil {
		patch.CodeReferences = new(codeLocations(in.CodeReferences.Values))
	}
	return qaFindingView(s.Findings.Update(ctx, Current(ctx).Profile, in.ProjectId, in.Id, patch))
}

func (s *QAFindingService) DeleteQaFinding(ctx context.Context, in *v1.DeleteQaFindingRequest) (*v1.DeleteQaFindingResponse, error) {
	if err := s.Findings.Delete(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteQaFindingResponse{}, nil
}

func (s *QAFindingService) ExportQaFinding(ctx context.Context, in *v1.ExportQaFindingRequest) (*v1.ExportQaFindingResponse, error) {
	filename, markdown, err := s.Findings.Export(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	return &v1.ExportQaFindingResponse{Filename: filename, Markdown: markdown}, nil
}

func codeLocations(references []*v1.QaFindingCodeReferenceInput) []biz.CodeLocation {
	locations := make([]biz.CodeLocation, len(references))
	for i, r := range references {
		locations[i] = biz.CodeLocation{RepositoryID: r.RepositoryId, Branch: r.Branch, Commit: r.Commit, Path: r.Path,
			StartLine: int(r.StartLine), EndLine: int(r.EndLine)}
	}
	return locations
}

// qaFindingView converts the result of a use case.
func qaFindingView(f biz.QAFinding, err error) (*v1.QaFindingView, error) {
	if err != nil {
		return nil, err
	}
	view := &v1.QaFindingView{Id: f.ID, ProjectId: f.ProjectID, Title: f.Title, Severity: string(f.Severity), Status: string(f.Status),
		Description: f.Description, Steps: f.Steps, Origin: string(f.Origin), ChatThreadId: f.ChatThreadID, ChatTurnId: f.ChatTurnID,
		CreatedBy: &v1.QaFindingUser{Id: f.CreatedBy.ID, Name: f.CreatedBy.Name},
		CreatedAt: timestamppb.New(f.CreatedAt), UpdatedAt: timestamppb.New(f.UpdatedAt)}
	if e := f.Environment; e.Name != "" {
		view.Environment = &v1.QaFindingEnvironment{Id: e.ID, Name: e.Name, WebBaseUrl: e.WebBaseURL, ApiBaseUrl: e.APIBaseURL}
	}
	if run := f.TestRun; run.ID != "" {
		view.TestRun = &v1.QaFindingTestRun{Id: run.ID, Mode: string(run.Mode), Status: string(run.Status),
			CreatedAt: timestamppb.New(run.CreatedAt), Available: run.Available}
	}
	for _, a := range f.Artifacts {
		view.Artifacts = append(view.Artifacts, &v1.QaFindingArtifact{Id: a.ID, Kind: string(a.Kind), Name: a.Name, Available: a.Available})
	}
	for _, r := range f.CodeReferences {
		view.CodeReferences = append(view.CodeReferences, &v1.QaFindingCodeReference{RepositoryId: r.RepositoryID, RepositoryName: r.RepositoryName,
			Branch: r.Branch, Commit: r.Commit, Path: r.Path, StartLine: int32(r.StartLine), EndLine: int32(r.EndLine),
			Excerpt: r.Excerpt, ExcerptTruncated: r.ExcerptTruncated, Available: r.Available})
	}
	return view, nil
}
