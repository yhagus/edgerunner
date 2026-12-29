package service

import (
	"context"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ProjectService serves Projects.
type ProjectService struct {
	v1.UnimplementedProjectServiceServer
	Projects  biz.ProjectUsecase
	WebAppURL string
}

func (s *ProjectService) ListProjects(ctx context.Context, in *v1.ListProjectsRequest) (*v1.ListProjectsResponse, error) {
	user := Current(ctx).Profile
	filter := biz.ProjectFilter{Scope: biz.ProjectScope(in.Scope), Search: in.Search}
	projects, total, err := s.Projects.List(ctx, user, filter, offset(in), int(in.GetLimit()))
	if err != nil {
		return nil, err
	}
	out := &v1.ListProjectsResponse{Total: int32(total), Page: in.GetPage(), Limit: in.GetLimit()}
	for _, p := range projects {
		out.Items = append(out.Items, projectView(p.Project, biz.NewProjectAccess(user, p.Relationship)))
	}
	return out, nil
}

func (s *ProjectService) GetProject(ctx context.Context, in *v1.GetProjectRequest) (*v1.ProjectView, error) {
	projects, err := s.Projects.Repo.Projects(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	_, access := CurrentProject(ctx)
	return projectView(projects[0], access), nil
}

func (s *ProjectService) CreateProject(ctx context.Context, in *v1.CreateProjectRequest) (*v1.ProjectView, error) {
	p, err := s.Projects.Create(ctx, biz.Project{Slug: in.Slug, Name: in.Name, Description: in.Description}, currentAuthor(ctx))
	if err != nil {
		return nil, err
	}
	return projectView(p, biz.NewProjectAccess(Current(ctx).Profile, biz.ProjectOwner)), nil
}

func (s *ProjectService) UpdateProject(ctx context.Context, in *v1.UpdateProjectRequest) (*v1.ProjectView, error) {
	patch := biz.ProjectPatch{Slug: in.Slug, Name: in.Name, Description: in.Description}
	if v := in.SharingSettings; v != nil {
		settings := biz.SharingSettings{Enabled: v.Enabled, QAEngineersMayPublish: v.QaEngineersMayPublish, RequirePasswords: v.RequirePasswords, DefaultExpiryDays: v.DefaultExpiryDays, MaxExpiryDays: v.MaxExpiryDays, AllowPermanent: v.AllowPermanent, AllowEvidence: v.AllowEvidence, AllowDownloads: v.AllowDownloads}
		if !settings.Valid() {
			return nil, &biz.InvalidField{Field: "sharingSettings", Reason: "Choose expiry values of 1, 7, 30 or 90 days with the default at or below the maximum"}
		}
		patch.SharingSettings = &settings
	}
	if v := in.ReportBranding; v != nil {
		logo, ok := biz.NormalizeReportLogo(v.LogoDataUrl)
		if !ok {
			return nil, &biz.InvalidField{Field: "reportBranding.logoDataUrl", Reason: "Choose a PNG or JPEG image up to 256 KB and 2048 pixels per side"}
		}
		v.LogoDataUrl = logo

		patch.ReportBranding = &biz.ReportBranding{OrganizationName: v.OrganizationName, AccentColor: v.AccentColor, Footer: v.Footer, ConfidentialityNotice: v.ConfidentialityNotice, LogoDataURL: v.LogoDataUrl}
	}
	p, err := s.Projects.Update(ctx, in.Id, Current(ctx).Profile.ID, patch)
	if err != nil {
		return nil, err
	}
	_, access := CurrentProject(ctx)
	return projectView(p, access), nil
}

func (s *ProjectService) DeleteProject(ctx context.Context, in *v1.DeleteProjectRequest) (*v1.DeleteProjectResponse, error) {
	if err := s.Projects.Delete(ctx, in.Id, Current(ctx).Profile.ID); err != nil {
		return nil, err
	}
	return &v1.DeleteProjectResponse{}, nil
}

// projectView returns p for a caller with access to it.
func projectView(p biz.Project, access biz.ProjectAccess) *v1.ProjectView {
	view := &v1.ProjectView{Id: p.ID, Slug: p.Slug, Name: p.Name, Description: p.Description,
		CreatedAt: timestamppb.New(p.CreatedAt), UpdatedAt: timestamppb.New(p.UpdatedAt),
		OwnershipUnresolved: p.OwnershipUnresolved(),
		Access:              &v1.ProjectAccess{Relationship: string(access.Relationship), Permissions: access.Permissions}}
	b := p.ReportBranding
	view.ReportBranding = brandingView(b)
	v := p.SharingSettings
	view.SharingSettings = &v1.SharingSettings{Enabled: v.Enabled, QaEngineersMayPublish: v.QAEngineersMayPublish, RequirePasswords: v.RequirePasswords, DefaultExpiryDays: v.DefaultExpiryDays, MaxExpiryDays: v.MaxExpiryDays, AllowPermanent: v.AllowPermanent, AllowEvidence: v.AllowEvidence, AllowDownloads: v.AllowDownloads}
	if p.Owner.ID != "" {
		view.Owner = userRef(p.Owner)
	}
	return view
}

func brandingView(b biz.ReportBranding) *v1.ReportBranding {
	return &v1.ReportBranding{OrganizationName: b.OrganizationName, AccentColor: b.AccentColor, Footer: b.Footer, ConfidentialityNotice: b.ConfidentialityNotice, LogoDataUrl: b.LogoDataURL}
}

// reviewedBrandingMatches ensures the review covers exactly the branding shown.
func reviewedBrandingMatches(ctx context.Context, projects biz.ProjectRepo, projectID string, displayed *v1.ReportBranding) (bool, error) {
	rows, err := projects.Projects(ctx, projectID)
	if err != nil {
		return false, err
	}
	if len(rows) != 1 {
		return false, biz.NotFound
	}
	b := biz.ReportBranding{OrganizationName: displayed.GetOrganizationName(), AccentColor: displayed.GetAccentColor(), Footer: displayed.GetFooter(), ConfidentialityNotice: displayed.GetConfidentialityNotice(), LogoDataURL: displayed.GetLogoDataUrl()}
	return rows[0].ReportBranding == b, nil
}

func (s *ProjectService) ListSharedReports(ctx context.Context, in *v1.ListSharedReportsRequest) (*v1.ListSharedReportsResponse, error) {
	actor := Current(ctx).Profile.ID
	shares, err := s.Projects.Repo.ListManagedShares(ctx, in.Id, actor)
	if err != nil {
		return nil, err
	}
	out := &v1.ListSharedReportsResponse{}
	now := time.Now()
	for _, share := range shares {
		status := "active"
		if share.Revoked {
			status = "revoked"
		} else if share.ExpiresAt != nil && !share.ExpiresAt.After(now) {
			status = "expired"
		}
		item := &v1.SharedReport{Id: share.ID, SourceType: share.SourceType, SourceId: share.SourceID, Title: share.Title, InternalName: share.InternalName, Publisher: share.Publisher, Status: status, ExpiresAt: optionalTime(share.ExpiresAt), ViewCount: share.ViewCount, FirstViewedAt: optionalTime(share.FirstViewedAt), LastViewedAt: optionalTime(share.LastViewedAt), Owned: share.PublisherID == actor}
		item.DownloadCount = share.DownloadCount
		for _, event := range share.History {
			item.History = append(item.History, &v1.ShareEvent{Action: event.Action, Actor: event.Actor, OccurredAt: optionalTime(&event.OccurredAt), Cause: event.Cause})
		}
		if share.Token != "" {
			item.Url = strings.TrimRight(s.WebAppURL, "/") + "/shared/" + share.Token
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *ProjectService) RevokeSharedReport(ctx context.Context, in *v1.RevokeSharedReportRequest) (*v1.RevokeSharedReportResponse, error) {
	err := s.Projects.Repo.RevokeManagedShare(ctx, in.Id, in.ShareId, Current(ctx).Profile.ID)
	s.Projects.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditShareLinkRevoke, TargetType: "share_link", TargetID: in.ShareId, Details: map[string]any{"project_id": in.Id}}, err)
	if err != nil {
		return nil, err
	}
	return &v1.RevokeSharedReportResponse{}, nil
}
