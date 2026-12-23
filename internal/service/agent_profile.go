package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/agentprofile/v1"
	"edgerunner/internal/biz"
)

// AgentProfileService serves the signed-in user's own Agent Profile.
type AgentProfileService struct {
	v1.UnimplementedAgentProfileServiceServer
	Profiles biz.AgentProfileUsecase
}

func (s *AgentProfileService) GetAgentProfile(ctx context.Context, _ *v1.GetAgentProfileRequest) (*v1.AgentProfileView, error) {
	profile, err := s.Profiles.Repo.AgentProfile(ctx, currentUserID(ctx))
	if err != nil {
		return nil, err
	}
	catalog, err := s.Profiles.CatalogServers(profile)
	if err != nil {
		return nil, err
	}
	out := &v1.AgentProfileView{Instructions: profile.Instructions}
	for _, k := range profile.Skills {
		out.Skills = append(out.Skills, &v1.SkillSummary{Id: k.ID, Name: k.Name, Enabled: k.Enabled,
			CreatedAt: timestamppb.New(k.CreatedAt), UpdatedAt: timestamppb.New(k.UpdatedAt)})
	}
	for _, r := range profile.RemoteServers {
		out.RemoteMcpServers = append(out.RemoteMcpServers, remoteMCPServerView(r))
	}
	for _, c := range catalog {
		out.CatalogServers = append(out.CatalogServers, catalogServerView(c))
	}
	return out, nil
}

func (s *AgentProfileService) UpdateAgentProfile(ctx context.Context, in *v1.UpdateAgentProfileRequest) (*v1.AgentProfileView, error) {
	if in.Instructions != nil {
		if err := s.Profiles.SetInstructions(ctx, currentUserID(ctx), *in.Instructions); err != nil {
			return nil, err
		}
	}
	return s.GetAgentProfile(ctx, nil)
}

func (s *AgentProfileService) GetSkill(ctx context.Context, in *v1.GetSkillRequest) (*v1.SkillView, error) {
	return skillView(s.Profiles.Skill(ctx, currentUserID(ctx), in.Id))
}

func (s *AgentProfileService) CreateSkill(ctx context.Context, in *v1.CreateSkillRequest) (*v1.SkillView, error) {
	return skillView(s.Profiles.CreateSkill(ctx, currentUserID(ctx),
		biz.Skill{Name: in.Name, Content: in.Content, Enabled: enabledByDefault(in.Enabled)}))
}

func (s *AgentProfileService) UpdateSkill(ctx context.Context, in *v1.UpdateSkillRequest) (*v1.SkillView, error) {
	return skillView(s.Profiles.UpdateSkill(ctx, currentUserID(ctx), in.Id,
		biz.SkillPatch{Name: in.Name, Content: in.Content, Enabled: in.Enabled}))
}

func (s *AgentProfileService) DeleteSkill(ctx context.Context, in *v1.DeleteSkillRequest) (*v1.DeleteSkillResponse, error) {
	if err := s.Profiles.DeleteSkill(ctx, currentUserID(ctx), in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteSkillResponse{}, nil
}

func (s *AgentProfileService) CreateRemoteMcpServer(ctx context.Context, in *v1.CreateRemoteMcpServerRequest) (*v1.RemoteMcpServerView, error) {
	server, err := s.Profiles.CreateRemoteServer(ctx, currentUserID(ctx), biz.NewRemoteMCPServer{Name: in.Name,
		Transport: biz.MCPTransport(in.Transport), URL: in.Url, Headers: remoteMCPHeaders(in.Headers), Enabled: enabledByDefault(in.Enabled)})
	if err != nil {
		return nil, err
	}
	return remoteMCPServerView(server), nil
}

func (s *AgentProfileService) UpdateRemoteMcpServer(ctx context.Context, in *v1.UpdateRemoteMcpServerRequest) (*v1.RemoteMcpServerView, error) {
	patch := biz.RemoteMCPServerPatch{Name: in.Name, Transport: (*biz.MCPTransport)(in.Transport), URL: in.Url, Enabled: in.Enabled}
	if in.Headers != nil {
		headers := remoteMCPHeaders(in.Headers)
		patch.Headers = &headers
	}
	server, err := s.Profiles.UpdateRemoteServer(ctx, currentUserID(ctx), in.Id, patch)
	if err != nil {
		return nil, err
	}
	return remoteMCPServerView(server), nil
}

func (s *AgentProfileService) DeleteRemoteMcpServer(ctx context.Context, in *v1.DeleteRemoteMcpServerRequest) (*v1.DeleteRemoteMcpServerResponse, error) {
	if err := s.Profiles.DeleteRemoteServer(ctx, currentUserID(ctx), in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteRemoteMcpServerResponse{}, nil
}

func (s *AgentProfileService) UpdateCatalogSelection(ctx context.Context, in *v1.UpdateCatalogSelectionRequest) (*v1.CatalogServerView, error) {
	patch := biz.CatalogSelectionPatch{Enabled: in.Enabled}
	for _, p := range in.Parameters {
		patch.Values = append(patch.Values, biz.CatalogValuePatch{Name: p.Name, Value: p.Value})
	}
	server, err := s.Profiles.UpdateSelection(ctx, currentUserID(ctx), in.Id, patch)
	if err != nil {
		return nil, err
	}
	return catalogServerView(server), nil
}

func (s *AgentProfileService) DeleteCatalogSelection(ctx context.Context, in *v1.DeleteCatalogSelectionRequest) (*v1.DeleteCatalogSelectionResponse, error) {
	if err := s.Profiles.DeleteSelection(ctx, currentUserID(ctx), in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteCatalogSelectionResponse{}, nil
}

func currentUserID(ctx context.Context) string { return Current(ctx).Profile.ID }

func skillView(k biz.Skill, err error) (*v1.SkillView, error) {
	if err != nil {
		return nil, err
	}
	return &v1.SkillView{Id: k.ID, Name: k.Name, Content: k.Content, Enabled: k.Enabled,
		CreatedAt: timestamppb.New(k.CreatedAt), UpdatedAt: timestamppb.New(k.UpdatedAt)}, nil
}

func remoteMCPHeaders(in *v1.RemoteMcpHeaders) []biz.RemoteMCPHeader {
	headers := make([]biz.RemoteMCPHeader, len(in.GetValues()))
	for i, h := range in.GetValues() {
		headers[i] = biz.RemoteMCPHeader{Name: h.Name, Value: h.Value}
	}
	return headers
}

func remoteMCPServerView(r biz.RemoteMCPServer) *v1.RemoteMcpServerView {
	return &v1.RemoteMcpServerView{Id: r.ID, Name: r.Name, Transport: string(r.Transport), Url: r.URL, HeaderNames: r.HeaderNames,
		Enabled: r.Enabled, CreatedAt: timestamppb.New(r.CreatedAt), UpdatedAt: timestamppb.New(r.UpdatedAt)}
}

func catalogServerView(c biz.CatalogServer) *v1.CatalogServerView {
	view := &v1.CatalogServerView{Id: c.Entry.ID, Name: c.Entry.Name, Description: c.Entry.Description,
		Available: c.Entry.Enabled, Enabled: c.Enabled, MissingParameters: c.MissingParameters()}
	for _, p := range c.Parameters {
		view.Parameters = append(view.Parameters, &v1.CatalogParameterView{Name: p.Name, Description: p.Description, Secret: p.Secret,
			Required: p.Required, DefaultValue: p.DefaultValue, HasValue: p.HasValue, Value: p.VisibleValue})
	}
	return view
}
