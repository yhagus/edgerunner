package service

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// VerificationService serves delivery and evidence of Acceptance Reviews.
type VerificationService struct {
	v1.UnimplementedVerificationServiceServer
	Verification biz.VerificationUsecase
}

func (s *VerificationService) GetVerification(ctx context.Context, in *v1.GetVerificationRequest) (*v1.Verification, error) {
	v, err := s.Verification.Verification(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	out := &v1.Verification{AgreementRevision: int32(v.Revision)}
	for _, q := range v.Requirements {
		item := &v1.RequirementVerification{RequirementId: q.RequirementID, BusinessAreaId: q.AreaID, BusinessAreaName: q.AreaName,
			Reference: q.Reference, Title: q.Title, Priority: string(q.Priority), DeliveryStatus: string(q.DeliveryStatus), Outcome: string(q.Outcome)}
		for _, c := range q.Criteria {
			item.Criteria = append(item.Criteria, &v1.CriterionVerification{CriterionId: c.ID, Text: c.Text, Mandatory: c.Mandatory,
				WordingRevision: int32(c.WordingRevision), State: string(c.State), CurrentAttemptId: c.CurrentAttemptID,
				ReverificationId: c.ReverificationID})
		}
		out.Requirements = append(out.Requirements, item)
	}
	for _, u := range v.DeliveryUpdates {
		out.DeliveryUpdates = append(out.DeliveryUpdates, deliveryUpdateView(u))
	}
	for _, a := range v.Attempts {
		out.Attempts = append(out.Attempts, attemptView(a))
	}
	for _, r := range v.Reverifications {
		out.Reverifications = append(out.Reverifications, reverificationView(r))
	}
	for _, e := range v.PriorEvidence {
		out.PriorEvidence = append(out.PriorEvidence, &v1.PriorEvidence{Attempt: attemptView(e.Attempt), ReviewName: e.ReviewName,
			Reusable: e.Reusable})
	}
	out.Failures = failureViews(v.Failures)
	return out, nil
}

func (s *VerificationService) RecordDeliveryUpdate(ctx context.Context, in *v1.RecordDeliveryUpdateRequest) (*v1.DeliveryUpdate, error) {
	u, err := s.Verification.RecordDelivery(ctx, biz.DeliveryUpdate{ProjectID: in.ProjectId, ReviewID: in.Id,
		RequirementID: in.RequirementId, Status: biz.RequirementDeliveryStatus(in.Status), Representative: in.Representative, Note: in.Note,
		RecordedBy: Current(ctx).Profile.Ref()}, in.ReportedOn)
	if err != nil {
		return nil, err
	}
	return deliveryUpdateView(u), nil
}

func (s *VerificationService) RecordVerificationAttempt(ctx context.Context, in *v1.RecordVerificationAttemptRequest) (*v1.VerificationAttempt, error) {
	files := make([]biz.EvidenceFile, len(in.Files))
	for i, f := range in.Files {
		files[i] = biz.EvidenceFile{ChatAttachment: biz.ChatAttachment{Name: f.Name, Data: f.Data}}
	}
	a, err := s.Verification.Record(ctx, Current(ctx).Profile, biz.VerificationAttempt{ProjectID: in.ProjectId, ReviewID: in.Id,
		RequirementID: in.RequirementId, CriterionID: in.CriterionId, AgreementRevision: int(in.AgreementRevision),
		Result: biz.VerificationResult(in.Result), Observer: in.Observer, Observation: in.Observation, Files: files,
		CorrectsID: in.CorrectsAttemptId, BusinessImpact: in.BusinessImpact,
		References: biz.References(in.TestRunIds, in.ArtifactIds, in.FindingIds)}, in.ObservedOn)
	if err != nil {
		return nil, err
	}
	return attemptView(a), nil
}

func (s *VerificationService) ConfirmVerificationAttempts(ctx context.Context, in *v1.ConfirmVerificationAttemptsRequest) (*v1.ConfirmVerificationAttemptsResponse, error) {
	attempts, err := s.Verification.Confirm(ctx, in.ProjectId, in.Id, int(in.AgreementRevision), in.AttemptIds, Current(ctx).Profile.Ref())
	if err != nil {
		return nil, err
	}
	out := &v1.ConfirmVerificationAttemptsResponse{}
	for _, a := range attempts {
		out.Items = append(out.Items, attemptView(a))
	}
	return out, nil
}

func (s *VerificationService) RejectVerificationAttempts(ctx context.Context, in *v1.RejectVerificationAttemptsRequest) (*v1.RejectVerificationAttemptsResponse, error) {
	attempts, err := s.Verification.Reject(ctx, in.ProjectId, in.Id, in.AttemptIds, in.Reason, Current(ctx).Profile.Ref())
	if err != nil {
		return nil, err
	}
	out := &v1.RejectVerificationAttemptsResponse{}
	for _, a := range attempts {
		out.Items = append(out.Items, attemptView(a))
	}
	return out, nil
}

func (s *VerificationService) ReconfirmEvidence(ctx context.Context, in *v1.ReconfirmEvidenceRequest) (*v1.VerificationAttempt, error) {
	a, err := s.Verification.Reconfirm(ctx, biz.VerificationAttempt{ProjectID: in.ProjectId, ReviewID: in.Id,
		RequirementID: in.RequirementId, CriterionID: in.CriterionId, AgreementRevision: int(in.AgreementRevision),
		SourceID: in.SourceAttemptId, Observation: in.Observation, RecordedBy: Current(ctx).Profile.Ref()})
	if err != nil {
		return nil, err
	}
	return attemptView(a), nil
}

func (s *VerificationService) RequireReverification(ctx context.Context, in *v1.RequireReverificationRequest) (*v1.Reverification, error) {
	r, err := s.Verification.RequireReverification(ctx, biz.Reverification{ProjectID: in.ProjectId, ReviewID: in.Id,
		RequirementID: in.RequirementId, CriterionID: in.CriterionId, AgreementRevision: int(in.AgreementRevision),
		Reason: in.Reason, RecordedBy: Current(ctx).Profile.Ref()})
	if err != nil {
		return nil, err
	}
	return reverificationView(r), nil
}

func (s *VerificationService) GetVerificationFile(ctx context.Context, in *v1.GetVerificationFileRequest) (*v1.VerificationFile, error) {
	f, err := s.Verification.Repo.EvidenceFile(ctx, in.ProjectId, in.Id, in.AttemptId, in.FileId)
	if err != nil {
		return nil, err
	}
	return &v1.VerificationFile{Name: f.Name, MediaType: f.MediaType, Data: f.Data}, nil
}

func deliveryUpdateView(u biz.DeliveryUpdate) *v1.DeliveryUpdate {
	return &v1.DeliveryUpdate{Id: u.ID, ReviewId: u.ReviewID, RequirementId: u.RequirementID, Status: string(u.Status),
		Representative: u.Representative, ReportedOn: u.ReportedOn.Format(time.DateOnly), Note: u.Note,
		RecordedBy: userRef(u.RecordedBy), RecordedAt: timestamppb.New(u.RecordedAt)}
}

func reverificationView(r biz.Reverification) *v1.Reverification {
	return &v1.Reverification{Id: r.ID, ReviewId: r.ReviewID, RequirementId: r.RequirementID, CriterionId: r.CriterionID,
		CriterionText: r.CriterionText, WordingRevision: int32(r.WordingRevision), AgreementRevision: int32(r.AgreementRevision),
		Reason: r.Reason, RecordedBy: userRef(r.RecordedBy), RecordedAt: timestamppb.New(r.RecordedAt)}
}

func attemptView(a biz.VerificationAttempt) *v1.VerificationAttempt {
	out := &v1.VerificationAttempt{Id: a.ID, ReviewId: a.ReviewID, RequirementId: a.RequirementID, CriterionId: a.CriterionID,
		CriterionText: a.CriterionText, WordingRevision: int32(a.WordingRevision), AgreementRevision: int32(a.AgreementRevision),
		DeliveryStatus: string(a.DeliveryStatus), Result: string(a.Result), Observer: a.Observer,
		ObservedOn: a.ObservedOn.Format(time.DateOnly), Observation: a.Observation, CorrectsAttemptId: a.CorrectsID,
		SourceAttemptId: a.SourceID, BusinessImpact: a.BusinessImpact, RecordedBy: userRef(a.RecordedBy), RecordedAt: timestamppb.New(a.RecordedAt),
		Origin: string(a.Origin), State: string(a.State())}
	if r := a.Rejection; r != nil {
		out.Rejection = &v1.VerificationRejection{RejectedBy: userRef(r.By), RejectedAt: timestamppb.New(r.At), Reason: r.Reason}
	}
	for _, r := range a.References {
		out.References = append(out.References, &v1.EvidenceReference{Kind: string(r.Kind), Id: r.ID, Name: r.Name, Status: r.Status,
			TestRunId: r.TestRunID, Available: r.Available})
	}
	for _, f := range a.Files {
		out.Files = append(out.Files, &v1.VerificationFileInfo{Id: f.ID, Name: f.Name, MediaType: f.MediaType,
			Size: int32(f.Size)})
	}
	if c := a.Confirmation; c != nil {
		out.Confirmation = &v1.VerificationConfirmation{ConfirmedBy: userRef(c.By), ConfirmedAt: timestamppb.New(c.At)}
	}
	return out
}

func failureViews(histories []biz.FailureHistory) []*v1.FailureHistory {
	record := func(a *biz.ConfirmedAttempt) *v1.EvidenceRecord {
		if a == nil {
			return nil
		}
		return &v1.EvidenceRecord{Attempt: attemptView(a.VerificationAttempt), ReviewName: a.ReviewName}
	}
	var out []*v1.FailureHistory
	for _, h := range histories {
		item := &v1.FailureHistory{RequirementId: h.RequirementID, Reference: h.Reference, Title: h.Title, Priority: string(h.Priority),
			CriterionId: h.CriterionID, CriterionText: h.CriterionText, Mandatory: h.Mandatory, Status: string(h.Status)}
		for _, f := range h.Failures {
			failure := &v1.FailureEpisode{Kind: string(f.Kind), PriorSuccess: record(f.PriorSuccess), Recovery: record(f.Recovery)}
			for _, a := range f.Failed {
				failure.Failed = append(failure.Failed, record(&a))
			}
			item.Failures = append(item.Failures, failure)
		}
		out = append(out, item)
	}
	return out
}
