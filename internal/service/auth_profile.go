package service

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "edgerunner/api/authprofile/v1"
	"edgerunner/internal/biz"
)

// SharedAuthProfileService serves the Auth Profiles of the whole team.
type SharedAuthProfileService struct {
	v1.UnimplementedSharedAuthProfileServiceServer
	Profiles biz.AuthProfileUsecase
}

func (s *SharedAuthProfileService) ListAuthProfiles(ctx context.Context, _ *v1.ListAuthProfilesRequest) (*v1.ListAuthProfilesResponse, error) {
	return listAuthProfiles(ctx, s.Profiles, biz.SharedAuthProfiles())
}

func (s *SharedAuthProfileService) CreateAuthProfile(ctx context.Context, in *v1.CreateAuthProfileRequest) (*v1.AuthProfileView, error) {
	return createAuthProfile(ctx, s.Profiles, biz.SharedAuthProfiles(), in)
}

func (s *SharedAuthProfileService) UpdateAuthProfile(ctx context.Context, in *v1.UpdateAuthProfileRequest) (*v1.AuthProfileView, error) {
	return updateAuthProfile(ctx, s.Profiles, biz.SharedAuthProfiles(), in)
}

func (s *SharedAuthProfileService) DeleteAuthProfile(ctx context.Context, in *v1.DeleteAuthProfileRequest) (*v1.DeleteAuthProfileResponse, error) {
	return deleteAuthProfile(ctx, s.Profiles, biz.SharedAuthProfiles(), in)
}

// PersonalAuthProfileService serves the signed-in user's own Auth Profiles.
type PersonalAuthProfileService struct {
	v1.UnimplementedPersonalAuthProfileServiceServer
	Profiles biz.AuthProfileUsecase
}

func (s *PersonalAuthProfileService) ListAuthProfiles(ctx context.Context, _ *v1.ListAuthProfilesRequest) (*v1.ListAuthProfilesResponse, error) {
	return listAuthProfiles(ctx, s.Profiles, ownAuthProfiles(ctx))
}

func (s *PersonalAuthProfileService) CreateAuthProfile(ctx context.Context, in *v1.CreateAuthProfileRequest) (*v1.AuthProfileView, error) {
	return createAuthProfile(ctx, s.Profiles, ownAuthProfiles(ctx), in)
}

func (s *PersonalAuthProfileService) UpdateAuthProfile(ctx context.Context, in *v1.UpdateAuthProfileRequest) (*v1.AuthProfileView, error) {
	return updateAuthProfile(ctx, s.Profiles, ownAuthProfiles(ctx), in)
}

func (s *PersonalAuthProfileService) DeleteAuthProfile(ctx context.Context, in *v1.DeleteAuthProfileRequest) (*v1.DeleteAuthProfileResponse, error) {
	return deleteAuthProfile(ctx, s.Profiles, ownAuthProfiles(ctx), in)
}

// ownAuthProfiles is the scope of the signed-in user's personal profiles.
func ownAuthProfiles(ctx context.Context) biz.AuthProfileScope {
	return biz.PersonalAuthProfiles(Current(ctx).Profile.ID)
}

func listAuthProfiles(ctx context.Context, uc biz.AuthProfileUsecase, scope biz.AuthProfileScope) (*v1.ListAuthProfilesResponse, error) {
	profiles, err := uc.Repo.AuthProfiles(ctx, scope)
	if err != nil {
		return nil, err
	}
	out := &v1.ListAuthProfilesResponse{}
	for _, p := range profiles {
		out.Items = append(out.Items, authProfileView(p))
	}
	return out, nil
}

func createAuthProfile(ctx context.Context, uc biz.AuthProfileUsecase, scope biz.AuthProfileScope, in *v1.CreateAuthProfileRequest) (*v1.AuthProfileView, error) {
	profile, err := uc.Create(ctx, scope, biz.NewAuthProfile{Name: in.Name, BaseURL: in.BaseUrl, AuthToken: in.AuthToken,
		AllowedModels: in.AllowedModels.GetValues(), DefaultModel: in.DefaultModel})
	if err != nil {
		return nil, err
	}
	return authProfileView(profile), nil
}

func updateAuthProfile(ctx context.Context, uc biz.AuthProfileUsecase, scope biz.AuthProfileScope, in *v1.UpdateAuthProfileRequest) (*v1.AuthProfileView, error) {
	patch := biz.AuthProfilePatch{Name: in.Name, BaseURL: in.BaseUrl, AuthToken: in.AuthToken, DefaultModel: in.DefaultModel}
	if in.AllowedModels != nil {
		patch.AllowedModels = &in.AllowedModels.Values
	}
	profile, err := uc.Update(ctx, scope, in.Id, patch)
	if err != nil {
		return nil, err
	}
	return authProfileView(profile), nil
}

func deleteAuthProfile(ctx context.Context, uc biz.AuthProfileUsecase, scope biz.AuthProfileScope, in *v1.DeleteAuthProfileRequest) (*v1.DeleteAuthProfileResponse, error) {
	if err := uc.Delete(ctx, scope, in.Id); err != nil {
		return nil, err
	}
	return &v1.DeleteAuthProfileResponse{}, nil
}

func authProfileView(p biz.AuthProfile) *v1.AuthProfileView {
	return &v1.AuthProfileView{Id: p.ID, Name: p.Name, BaseUrl: p.BaseURL, AllowedModels: p.AllowedModels, DefaultModel: p.DefaultModel,
		CreatedAt: timestamppb.New(p.CreatedAt), UpdatedAt: timestamppb.New(p.UpdatedAt)}
}
