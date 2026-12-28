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
	Findings     biz.QAFindingUsecase
	Chats        biz.ChatThreadOwners
	Projects     biz.ProjectRepo
	Drafts       findingDraftRepo
	Environments biz.TargetEnvironmentRepo
	Secrets      biz.EnvironmentSecretUsecase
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
			ArtifactCount: int32(f.Artifacts), CodeReferenceCount: int32(f.References), CreatedBy: userRef(f.CreatedBy),
			CreatedAt: timestamppb.New(f.CreatedAt), UpdatedAt: timestamppb.New(f.UpdatedAt)})
	}
	return out, nil
}

func (s *QAFindingService) GetQaFinding(ctx context.Context, in *v1.GetQaFindingRequest) (*v1.QaFindingView, error) {
	return s.view(ctx)(s.Findings.Find(ctx, in.ProjectId, in.Id))
}

func (s *QAFindingService) GetQaFindingSharingEligibility(ctx context.Context, in *v1.GetQaFindingRequest) (*v1.SharingEligibility, error) {
	finding, err := s.Findings.Find(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	required := []string{"qa_findings:read"}
	if finding.TestRun.ID != "" {
		required = append(required, "test_runs:read")
	}
	if finding.Environment.ID != "" {
		required = append(required, "target_environments:read")
	}
	if len(finding.CodeReferences) > 0 {
		required = append(required, "tracked_repositories:read")
	}
	result, err := sharingEligibility(ctx, s.Projects, in.ProjectId, required...)
	if err != nil || !result.Eligible {
		return result, err
	}
	if finding.Status == biz.FindingDraft {
		return &v1.SharingEligibility{Reason: "finding_draft"}, nil
	}
	return result, nil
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
	return s.view(ctx)(s.Findings.Create(ctx, Current(ctx).Profile, in.ProjectId, content))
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
	return s.view(ctx)(s.Findings.Update(ctx, Current(ctx).Profile, in.ProjectId, in.Id, patch))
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

// view returns a function that converts the result of a use case for the current
// user.
func (s *QAFindingService) view(ctx context.Context) func(biz.QAFinding, error) (*v1.QaFindingView, error) {
	return func(f biz.QAFinding, err error) (*v1.QaFindingView, error) {
		if err != nil {
			return nil, err
		}
		refs, err := biz.FindChatThreadRefs(ctx, s.Chats, Current(ctx).Profile, f.ChatThreadID)
		if err != nil {
			return nil, err
		}
		return qaFindingView(f, refs), nil
	}
}

// qaFindingView returns the finding for a user who may learn of the threads in
// refs.
func qaFindingView(f biz.QAFinding, refs biz.ChatThreadRefs) *v1.QaFindingView {
	view := &v1.QaFindingView{Id: f.ID, ProjectId: f.ProjectID, Title: f.Title, Severity: string(f.Severity), Status: string(f.Status),
		Description: f.Description, Steps: f.Steps, Origin: string(f.Origin),
		CreatedBy: userRef(f.CreatedBy),
		CreatedAt: timestamppb.New(f.CreatedAt), UpdatedAt: timestamppb.New(f.UpdatedAt)}
	if view.ChatThreadId = refs.Visible(f.ChatThreadID); view.ChatThreadId != "" {
		view.ChatTurnId = f.ChatTurnID
	}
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
	return view
}
