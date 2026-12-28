package biz

import (
	"context"
	"log/slog"
)

// ProjectMembership is one user who takes part in a Project.
type ProjectMembership struct {
	User  UserRef
	Email string
	// Owner marks the owner, who is a member without an invitation.
	Owner bool
}

// ProjectMemberRepo stores whom Projects are shared with. Its changes return
// Forbidden unless ownerID owns the Project while they are made, and NotFound
// when the Project is gone.
type ProjectMemberRepo interface {
	// ProjectMembers returns the owner, if any, and then the others by name.
	ProjectMembers(ctx context.Context, projectID string) ([]ProjectMembership, error)
	// AddProjectMember returns UnknownUser unless the user is active, and
	// ProjectMemberExists for the owner and those who are members.
	AddProjectMember(ctx context.Context, projectID, ownerID, userID string) (ProjectMembership, error)
	// RemoveProjectMember returns ProjectOwnerNotRemovable for the owner and
	// NotFound for others who are no member. It keeps all that the user made, and
	// suspends their Scheduled Runs in the same step.
	RemoveProjectMember(ctx context.Context, projectID, ownerID, userID string) error
	// InvitableUsers returns up to limit active users by name whose name or
	// email address contains search in any case, without the members and the
	// owner of the Project.
	InvitableUsers(ctx context.Context, projectID, search string, limit int) ([]User, error)
}

// maxInvitableUsers bounds one search for whom to invite, so that it finds
// people but does not list the accounts.
const maxInvitableUsers = 10

// ProjectMemberUsecase lets the owner of a Project decide who else takes part.
type ProjectMemberUsecase struct {
	Repo   ProjectMemberRepo
	Lost   LostAccess
	Audit  *Auditor
	Logger *slog.Logger
}

// Invite makes the user a member of the Project for its owner.
func (uc ProjectMemberUsecase) Invite(ctx context.Context, projectID, ownerID, userID string) (_ ProjectMembership, err error) {
	event := projectEvent(AuditProjectMemberInvite, TargetUser, projectID, userID)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.AddProjectMember(ctx, projectID, ownerID, userID)
}

// Revoke ends the membership of the user for the owner of the Project, and what
// the user has going on in it: see LostAccess. Every check of access sees that at
// once.
func (uc ProjectMemberUsecase) Revoke(ctx context.Context, projectID, ownerID, userID string) (err error) {
	event := projectEvent(AuditProjectMemberRevoke, TargetUser, projectID, userID)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if err := uc.Repo.RemoveProjectMember(ctx, projectID, ownerID, userID); err != nil {
		return err
	}
	uc.afterRevoke(ctx, projectID, userID)
	return nil
}

// afterRevoke runs once a revocation is stored, also when the client has gone
// away. The revocation holds without it: work checks access before it starts, and
// LostAccess.StopJob ends what this leaves.
func (uc ProjectMemberUsecase) afterRevoke(ctx context.Context, projectID, userID string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), afterRevokeTimeout)
	defer cancel()
	if err := uc.Lost.StopWork(ctx, projectID, userID); err != nil {
		uc.Logger.WarnContext(ctx, "work of a removed member not stopped yet", "project_id", projectID, "user_id", userID, "error", err)
	}
}

// Invitable returns users whom the owner of the Project may mean by search.
func (uc ProjectMemberUsecase) Invitable(ctx context.Context, projectID, search string) ([]User, error) {
	return uc.Repo.InvitableUsers(ctx, projectID, search, maxInvitableUsers)
}
