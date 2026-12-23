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
	out := &v1.AgentProfileView{Instructions: profile.Instructions}
	for _, k := range profile.Skills {
		out.Skills = append(out.Skills, &v1.SkillSummary{Id: k.ID, Name: k.Name, Enabled: k.Enabled,
			CreatedAt: timestamppb.New(k.CreatedAt), UpdatedAt: timestamppb.New(k.UpdatedAt)})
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

func currentUserID(ctx context.Context) string { return Current(ctx).Profile.ID }

func skillView(k biz.Skill, err error) (*v1.SkillView, error) {
	if err != nil {
		return nil, err
	}
	return &v1.SkillView{Id: k.ID, Name: k.Name, Content: k.Content, Enabled: k.Enabled,
		CreatedAt: timestamppb.New(k.CreatedAt), UpdatedAt: timestamppb.New(k.UpdatedAt)}, nil
}
