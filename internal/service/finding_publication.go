package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"

	"strconv"
	"strings"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

type findingDraftRepo interface {
	FindingPublicationDraft(context.Context, string, string, string) (biz.FindingPublicationDraft, error)
	SaveFindingPublicationDraft(context.Context, biz.FindingPublicationDraft) error
	ReviewFindingPublicationDraft(context.Context, string, string, string, string, string, string) (bool, error)
}

func (s *QAFindingService) findingDraftAllowed(ctx context.Context, projectID, id string) error {
	e, err := s.GetQaFindingSharingEligibility(ctx, &v1.GetQaFindingRequest{ProjectId: projectID, Id: id})
	if err != nil {
		return err
	}
	if !e.Eligible {
		return biz.Forbidden
	}
	return nil
}
func (s *QAFindingService) findingDraftIssues(ctx context.Context, projectID string, d biz.FindingPublicationDraft) ([]biz.PublicationTextIssue, error) {
	fields := d.PublicationFields()
	projects, err := s.Projects.Projects(ctx, projectID)
	if err != nil || len(projects) != 1 {
		return nil, biz.NotFound
	}
	projects[0].ReportBranding.AddPublicationFields(fields)
	return (biz.PublicationTextChecker{Environments: s.Environments, Secrets: s.Secrets}).CheckFields(ctx, projectID, fields)
}
func findingDraftView(d biz.FindingPublicationDraft, issues []biz.PublicationTextIssue) *v1.FindingPublicationDraft {
	v := &v1.FindingPublicationDraft{Evidence: previousEvidence(d.WorkingEvidence), InternalName: d.InternalName, Title: d.Title, Description: d.Description, Steps: append([]string(nil), d.Steps...), Environment: d.Environment, Expected: d.Expected, Actual: d.Actual, RelatedRunId: d.RelatedRunID, Revision: d.Revision, Reviewed: d.Reviewed}
	for _, issue := range issues {
		v.TextIssues = append(v.TextIssues, &v1.PublicationTextIssue{Section: issue.Section, Blocked: issue.Blocked})
		if !issue.Blocked {
			continue
		}
		v.Reviewed = false
		switch issue.Section {
		case "title":
			v.Title = ""
		case "description":
			v.Description = ""
		case "environment":
			v.Environment = ""
		case "expected":
			v.Expected = ""
		case "actual":
			v.Actual = ""
		default:
			if strings.HasPrefix(issue.Section, "step.") {
				i, err := strconv.Atoi(strings.TrimPrefix(issue.Section, "step."))
				if err == nil && i >= 0 && i < len(v.Steps) {
					v.Steps[i] = ""
				}
			}
		}
	}
	return v
}
func (s *QAFindingService) GetFindingPublicationDraft(ctx context.Context, in *v1.GetQaFindingRequest) (*v1.FindingPublicationDraft, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if err := s.findingDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	d, err := s.Drafts.FindingPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	if d.Revision == "" {
		finding, err := s.Findings.Find(ctx, in.ProjectId, in.Id)
		if err != nil {
			return nil, err
		}
		d.Title, d.Description, d.Steps = finding.Title, finding.Description, append([]string(nil), finding.Steps...)
		if _, access := CurrentProject(ctx); finding.Environment.ID != "" && access.May("target_environments:read") {
			d.Environment = finding.Environment.Name
		}
	}
	issues, err := s.findingDraftIssues(ctx, in.ProjectId, d)
	if err != nil {
		return nil, err
	}
	return findingDraftView(d, issues), nil
}
func (s *QAFindingService) SaveFindingPublicationDraft(ctx context.Context, in *v1.SaveFindingPublicationDraftRequest) (*v1.FindingPublicationDraft, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if err := s.findingDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	d := biz.FindingPublicationDraft{WorkingEvidence: workingEvidence(in.Evidence), ProjectID: in.ProjectId, FindingID: in.Id, PublisherID: Current(ctx).Profile.ID, InternalName: in.InternalName, Title: in.Title, Description: in.Description, Steps: in.Steps, Environment: in.Environment, Expected: in.Expected, Actual: in.Actual, RelatedRunID: in.RelatedRunId}
	if err := s.Drafts.SaveFindingPublicationDraft(ctx, d); err != nil {
		return nil, err
	}
	return s.GetFindingPublicationDraft(ctx, &v1.GetQaFindingRequest{ProjectId: in.ProjectId, Id: in.Id, ReplaceId: in.ReplaceId})
}
func (s *QAFindingService) ReviewFindingPublicationDraft(ctx context.Context, in *v1.ReviewFindingPublicationDraftRequest) (*v1.FindingPublicationDraft, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if err := s.findingDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	d, err := s.Drafts.FindingPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	if d.Revision == "" || d.Revision != in.Revision {
		return nil, biz.DraftChanged
	}
	matches, err := reviewedBrandingMatches(ctx, s.Projects, in.ProjectId, in.Branding)
	if err != nil {
		return nil, err
	}
	if !matches {
		return nil, biz.DraftChanged
	}
	issues, err := s.findingDraftIssues(ctx, in.ProjectId, d)
	if err != nil {
		return nil, err
	}
	for _, issue := range issues {
		if issue.Blocked || !in.AcknowledgePersonalInformation {
			d.Reviewed = false
			return findingDraftView(d, issues), nil
		}
	}
	evidence, err := evidenceReview(in.Evidence, in.Branding)
	if err != nil {
		return nil, err
	}
	ok, err := s.Drafts.ReviewFindingPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID, in.Revision, biz.PublicationWarnings(issues), evidence)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, biz.DraftChanged
	}
	return s.GetFindingPublicationDraft(ctx, &v1.GetQaFindingRequest{ProjectId: in.ProjectId, Id: in.Id, ReplaceId: in.ReplaceId})
}

type findingShareRepo interface {
	CreateFindingShareLink(context.Context, biz.StoredFindingShareLink, *biz.SecretCipher) error
	shareActivityStore
	RecipientFindingShareLink(context.Context, string, time.Time, bool) (biz.PublishedFindingReport, error)
	ChangeFindingShareLinkExpiry(context.Context, string, string, string, string, *int32, *string, time.Time) (*time.Time, error)
}

func (s *QAFindingService) PublishFindingReport(ctx context.Context, in *v1.PublishFindingReportRequest) (*v1.PublishTestRunReportResponse, error) {
	ctx = biz.WithAudience(ctx, in.ReplaceId)
	if !s.PublicReportsEnabled {
		return nil, biz.Forbidden
	}
	if err := s.findingDraftAllowed(ctx, in.ProjectId, in.Id); err != nil {
		return nil, err
	}
	finding, err := s.Findings.Find(ctx, in.ProjectId, in.Id)
	if err != nil {
		return nil, err
	}
	draft, err := s.Drafts.FindingPublicationDraft(ctx, in.ProjectId, in.Id, Current(ctx).Profile.ID)
	if err != nil {
		return nil, err
	}
	issues, err := s.findingDraftIssues(ctx, in.ProjectId, draft)
	if err != nil {
		return nil, err
	}
	if draft.Revision != in.Revision || !draft.ReviewMatches(issues) {
		return nil, biz.DraftChanged
	}
	projects, err := s.Projects.Projects(ctx, in.ProjectId)
	if err != nil {
		return nil, err
	}
	if len(projects) != 1 {
		return nil, biz.NotFound
	}
	_, access := CurrentProject(ctx)
	now := time.Now().UTC()
	expiry, ok := biz.ShareExpiry(projects[0].SharingSettings, in.ExpiryDays, access.Relationship == biz.ProjectOwner, now)
	if !ok && (in.ReplaceId == "" || in.Renew) {
		return nil, biz.Forbidden
	}
	report, ok := biz.NewPublishedFindingReport(finding, draft, in.Revision, now)
	report.Branding = projects[0].ReportBranding
	if !ok {
		return nil, biz.DraftChanged
	}
	if draft.RelatedRunID != "" {
		_, access := CurrentProject(ctx)
		if !access.May("test_runs:read") {
			return nil, biz.Forbidden
		}
		run, err := s.Runs.Find(ctx, in.ProjectId, draft.RelatedRunID)
		if err != nil {
			return nil, biz.DraftChanged
		}
		if !biz.AddFindingRelatedRun(&report, finding, draft, run, true) {
			return nil, biz.DraftChanged
		}
	}
	digest, err := sharePasswordDigest(in.Password)
	if err != nil {
		return nil, err
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	id := base64.RawURLEncoding.EncodeToString(token[:])
	link := biz.StoredFindingShareLink{Replacement: &biz.ShareReplacement{Renew: in.Renew}, ID: id, SnapshotID: uuid.NewString(), ProjectID: in.ProjectId, FindingID: in.Id, PublisherID: draft.PublisherID, InternalName: draft.InternalName, Revision: draft.Revision, PasswordDigest: digest, ReviewedWarnings: draft.ReviewedWarnings, Report: report, ExpiresAt: expiry}
	link.Prepared, err = prepareGallery(ctx, s.Runs.Artifacts, finding.TestRun.ID, link.SnapshotID, in.Evidence, projects[0])
	if err != nil {
		discardGallery(ctx, s.Runs.Artifacts, link.Prepared)
		return nil, err
	}
	if err := s.Shares.CreateFindingShareLink(ctx, link, s.Secrets.Cipher); err != nil {
		discardGallery(ctx, s.Runs.Artifacts, link.Prepared)
		return nil, err
	}
	auditDownloadPermission(ctx, s.Auth, link.Replacement.PreviousDownloads, link.Prepared.Permissions(), link.ProjectID, link.SnapshotID, in.ReplaceId)
	if in.ReplaceId != "" {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: "share_link.republish", TargetType: "share_link", TargetID: in.ReplaceId, Details: map[string]any{"project_id": in.ProjectId}}, nil)
		return &v1.PublishTestRunReportResponse{Url: strings.TrimRight(s.WebAppURL, "/") + "/shared/" + link.Replacement.Token, Id: in.ReplaceId, ExpiresAt: optionalTime(link.Replacement.ExpiresAt)}, nil
	}
	s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkCreate, TargetType: "share_link", TargetID: link.SnapshotID, Details: map[string]any{"project_id": in.ProjectId}}, nil)
	s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkPublish, TargetType: "share_link", TargetID: link.SnapshotID, Details: map[string]any{"project_id": in.ProjectId}}, nil)
	if digest != "" {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkPasswordChange, TargetType: "share_link", TargetID: link.SnapshotID, Details: map[string]any{"project_id": in.ProjectId, "protected": true}}, nil)
	}
	return &v1.PublishTestRunReportResponse{Url: strings.TrimRight(s.WebAppURL, "/") + "/shared/" + id, Id: link.SnapshotID, ExpiresAt: optionalTime(expiry)}, nil
}

func (s *QAFindingService) GetSharedFindingReport(ctx context.Context, in *v1.GetSharedTestRunReportRequest) (*v1.SharedFindingReport, error) {
	if !s.PublicReportsEnabled || (in.Download && in.Image == "" && in.Video == "" && in.Pdf == "") {
		return nil, biz.NotFound
	}
	if request, ok := khttp.RequestFromServerContext(ctx); ok {
		raw, _ := base64.StdEncoding.DecodeString(request.Header.Get("X-Share-Password"))
		ctx = biz.WithSharePassword(ctx, string(raw))
	}
	r, err := s.Shares.RecipientFindingShareLink(ctx, in.Token, time.Now().UTC(), false)
	if err == biz.Unauthenticated {
		return nil, err
	}
	if err != nil {
		return nil, biz.NotFound
	}
	if in.Video != "" || in.Pdf != "" {
		if err := serveDerivative(ctx, s.Runs.Artifacts, r.Gallery, in, func() ([]byte, error) {
			return reportPDF(ctx, s.Runs.Artifacts, r.Gallery, r.Branding, r.Title, r.PublishedAt, findingLines(r))
		}); err != nil {
			return nil, err
		}
		if in.Download || in.Pdf != "" {
			recordShareActivity(ctx, s.Shares, in.Token, true, true)
		}
		return &v1.SharedFindingReport{}, nil
	}
	if in.Image != "" {
		content, err := readScreenshot(ctx, s.Runs.Artifacts, r.Gallery, in)
		if err != nil {
			return nil, err
		}
		if in.Download {
			recordShareActivity(ctx, s.Shares, in.Token, true, true)
		}
		return &v1.SharedFindingReport{Content: content}, nil
	}
	recordShareActivity(ctx, s.Shares, in.Token, false, true)
	out := &v1.SharedFindingReport{Videos: r.Videos, VideoDownloads: r.VideoDownloads, Pdf: r.PDF, Screenshots: r.Screenshots, ScreenshotDownloads: r.ScreenshotDownloads, Branding: brandingView(r.Branding), Title: r.Title, Severity: r.Severity, Status: r.Status, Description: r.Description, Steps: r.Steps, Environment: r.Environment, Expected: r.Expected, Actual: r.Actual, PublishedAt: timestamppb.New(r.PublishedAt)}
	if r.RelatedRun != nil {
		c := r.RelatedRun.Counts
		out.RelatedRun = &v1.SharedFindingRunSummary{Status: r.RelatedRun.Status, DurationMs: float64(r.RelatedRun.DurationMS), Counts: &v1.TestRunCounts{Total: int32(c.Total), Passed: int32(c.Passed), Failed: int32(c.Failed), Flaky: int32(c.Flaky), Skipped: int32(c.Skipped)}}
	}
	return out, nil
}

func (s *QAFindingService) ChangeFindingShareLinkExpiry(ctx context.Context, in *v1.ChangeFindingShareLinkExpiryRequest) (*v1.ChangeShareLinkExpiryResponse, error) {
	var digest *string
	if in.Password != nil {
		value, err := sharePasswordDigest(*in.Password)
		if err != nil {
			return nil, err
		}
		digest = &value
	}

	expiry, err := s.Shares.ChangeFindingShareLinkExpiry(ctx, in.ProjectId, in.Id, in.ShareId, Current(ctx).Profile.ID, in.ExpiryDays, digest, time.Now().UTC())
	if in.ExpiryDays != nil {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkExpiryChange, TargetType: "share_link", TargetID: in.ShareId, Details: map[string]any{"project_id": in.ProjectId}}, err)
	}
	if in.Password != nil {
		s.Auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkPasswordChange, TargetType: "share_link", TargetID: in.ShareId, Details: map[string]any{"project_id": in.ProjectId, "protected": *in.Password != ""}}, err)
	}
	if err != nil {
		return nil, err
	}
	return &v1.ChangeShareLinkExpiryResponse{ExpiresAt: optionalTime(expiry)}, nil
}
