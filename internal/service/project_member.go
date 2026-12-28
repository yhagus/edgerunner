package service

import (
	"context"

	"google.golang.org/protobuf/types/known/wrapperspb"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// ProjectMemberService serves the members of Projects.
type ProjectMemberService struct {
	v1.UnimplementedProjectMemberServiceServer
	Members biz.ProjectMemberUsecase
}

func (s *ProjectMemberService) ListProjectMembers(ctx context.Context, in *v1.ListProjectMembersRequest) (*v1.ListProjectMembersResponse, error) {
	members, err := s.Members.Repo.ProjectMembers(ctx, in.ProjectId)
	if err != nil {
		return nil, err
	}
	out := &v1.ListProjectMembersResponse{}
	for _, m := range members {
		out.Items = append(out.Items, projectMemberView(ctx, m))
	}
	return out, nil
}

func (s *ProjectMemberService) InviteProjectMember(ctx context.Context, in *v1.InviteProjectMemberRequest) (*v1.ProjectMemberView, error) {
	member, err := s.Members.Invite(ctx, in.ProjectId, Current(ctx).Profile.ID, in.UserId)
	if err != nil {
		return nil, err
	}
	return projectMemberView(ctx, member), nil
}

// projectMemberView returns m, with the email address only for the owner of the
// Project, who needs it to tell people apart.
func projectMemberView(ctx context.Context, m biz.ProjectMembership) *v1.ProjectMemberView {
	view := &v1.ProjectMemberView{User: userRef(m.User), Owner: m.Owner}
	if _, access := CurrentProject(ctx); access.Owner() {
		view.Email = wrapperspb.String(m.Email)
	}
	return view
}

func (s *ProjectMemberService) RevokeProjectMember(ctx context.Context, in *v1.RevokeProjectMemberRequest) (*v1.RevokeProjectMemberResponse, error) {
	if err := s.Members.Revoke(ctx, in.ProjectId, Current(ctx).Profile.ID, in.UserId); err != nil {
		return nil, err
	}
	return &v1.RevokeProjectMemberResponse{}, nil
}

func (s *ProjectMemberService) ListInvitableUsers(ctx context.Context, in *v1.ListInvitableUsersRequest) (*v1.ListInvitableUsersResponse, error) {
	users, err := s.Members.Invitable(ctx, in.ProjectId, in.Search)
	if err != nil {
		return nil, err
	}
	return &v1.ListInvitableUsersResponse{Items: foundUsers(users)}, nil
}

func foundUsers(users []biz.User) []*v1.InvitableUser {
	found := make([]*v1.InvitableUser, len(users))
	for i, u := range users {
		found[i] = &v1.InvitableUser{Id: u.ID, Name: u.Name, Email: u.Email}
	}
	return found
}

func (s *ProjectMemberService) TransferProject(ctx context.Context, in *v1.TransferProjectRequest) (*v1.TransferProjectResponse, error) {
	if err := s.Members.Transfer(ctx, in.ProjectId, Current(ctx).Profile.ID, in.UserId); err != nil {
		return nil, err
	}
	return &v1.TransferProjectResponse{}, nil
}

func (s *ProjectMemberService) ListTransferRecipients(ctx context.Context, in *v1.ListTransferRecipientsRequest) (*v1.ListTransferRecipientsResponse, error) {
	users, err := s.Members.TransferRecipients(ctx, in.ProjectId, in.Search)
	if err != nil {
		return nil, err
	}
	return &v1.ListTransferRecipientsResponse{Items: foundUsers(users)}, nil
}

func (s *ProjectMemberService) RecoverProject(ctx context.Context, in *v1.RecoverProjectRequest) (*v1.RecoverProjectResponse, error) {
	if err := s.Members.Recover(ctx, in.ProjectId, in.UserId); err != nil {
		return nil, err
	}
	return &v1.RecoverProjectResponse{}, nil
}

func (s *ProjectMemberService) ListRecoveryRecipients(ctx context.Context, in *v1.ListRecoveryRecipientsRequest) (*v1.ListRecoveryRecipientsResponse, error) {
	users, err := s.Members.RecoveryRecipients(ctx, in.Search)
	if err != nil {
		return nil, err
	}
	return &v1.ListRecoveryRecipientsResponse{Items: foundUsers(users)}, nil
}
