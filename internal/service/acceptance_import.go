package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// AcceptanceImportService serves the suggestions that the agent proposed for
// User Acceptance to the user who asked for them.
type AcceptanceImportService struct {
	v1.UnimplementedAcceptanceImportServiceServer
	Imports biz.AcceptanceImportUsecase
}

func (s *AcceptanceImportService) ListAcceptanceImports(ctx context.Context, in *v1.ListAcceptanceImportsRequest) (*v1.ListAcceptanceImportsResponse, error) {
	imports, total, err := s.Imports.List(ctx, in.ProjectId, Current(ctx).Profile.ID, in.ChatThreadId, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListAcceptanceImportsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, i := range imports {
		item := &v1.AcceptanceImportSummary{Id: i.ID, ProjectId: i.ProjectID, ChatThreadId: i.ChatThreadID, ChatTurnId: i.ChatTurnID,
			CreatedAt: timestamppb.New(i.CreatedAt), UpdatedAt: timestamppb.New(i.UpdatedAt)}
		for _, suggestion := range i.Suggestions {
			switch suggestion.Status {
			case biz.SuggestionPending:
				item.PendingCount++
			case biz.SuggestionApplied:
				item.AppliedCount++
			case biz.SuggestionRejected:
				item.RejectedCount++
			}
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *AcceptanceImportService) GetAcceptanceImport(ctx context.Context, in *v1.GetAcceptanceImportRequest) (*v1.AcceptanceImport, error) {
	i, err := s.Imports.Get(ctx, in.ProjectId, Current(ctx).Profile.ID, in.Id)
	if err != nil {
		return nil, err
	}
	return acceptanceImportView(i), nil
}

func (s *AcceptanceImportService) ApplyAcceptanceImport(ctx context.Context, in *v1.ApplyAcceptanceImportRequest) (*v1.AcceptanceImport, error) {
	// Applying changes a draft too, which the access policy does not cover.
	if !Current(ctx).Profile.May("user_acceptance:update") {
		return nil, biz.Forbidden
	}
	selection := biz.ImportSelection{ReviewID: in.ReviewId, DraftVersion: int(in.DraftVersion)}
	for _, r := range in.Requirements {
		selection.Requirements = append(selection.Requirements, biz.SelectedRequirement{SuggestionID: r.SuggestionId, AreaName: r.BusinessArea,
			Reference: r.Reference, Title: r.Title, Description: r.Description, Priority: biz.BusinessPriority(r.Priority),
			Criteria: acceptanceCriteria(r.Criteria)})
	}
	for _, e := range in.Exclusions {
		selection.Exclusions = append(selection.Exclusions, biz.SelectedExclusion{SuggestionID: e.SuggestionId, Description: e.Description})
	}
	i, err := s.Imports.Apply(ctx, in.ProjectId, Current(ctx).Profile.ID, in.Id, selection)
	if err != nil {
		return nil, err
	}
	return acceptanceImportView(i), nil
}

func (s *AcceptanceImportService) RejectAcceptanceSuggestions(ctx context.Context, in *v1.RejectAcceptanceSuggestionsRequest) (*v1.AcceptanceImport, error) {
	i, err := s.Imports.Reject(ctx, in.ProjectId, Current(ctx).Profile.ID, in.Id, in.SuggestionIds)
	if err != nil {
		return nil, err
	}
	return acceptanceImportView(i), nil
}

func acceptanceImportView(i biz.AcceptanceImport) *v1.AcceptanceImport {
	out := &v1.AcceptanceImport{Id: i.ID, ProjectId: i.ProjectID, ChatThreadId: i.ChatThreadID, ChatTurnId: i.ChatTurnID,
		CreatedAt: timestamppb.New(i.CreatedAt), UpdatedAt: timestamppb.New(i.UpdatedAt)}
	for _, s := range i.Suggestions {
		var criteria []*v1.AcceptanceCriterion
		for _, c := range s.Criteria {
			criteria = append(criteria, &v1.AcceptanceCriterion{Text: c.Text, Mandatory: c.Mandatory})
		}
		out.Suggestions = append(out.Suggestions, &v1.AcceptanceSuggestion{Id: s.ID, Kind: string(s.Kind), Basis: string(s.Basis),
			Source: s.Source, BusinessArea: s.AreaName, Reference: s.Reference, Title: s.Title, Description: s.Description,
			Priority: string(s.Priority), Criteria: criteria, Status: string(s.Status), RequirementId: s.RequirementID,
			MissingFields: s.MissingFields, DuplicateReference: string(s.DuplicateReference)})
	}
	return out
}
