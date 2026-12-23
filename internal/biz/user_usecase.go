package biz

import (
	"context"
	"strings"
)

type UserUsecase struct {
	Repo  UserRepo
	Auth  SessionDenier
	Audit *Auditor
}

func (uc UserUsecase) Create(ctx context.Context, u User, password string, roles []string) (_ Profile, err error) {
	event := AuditEvent{Action: AuditUserCreate, TargetType: TargetUser, Details: map[string]any{"role_ids": roles, "email_verified": u.EmailVerified}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	u, err = newUser(u, password)
	event.TargetID = u.ID
	if err != nil {
		return Profile{}, err
	}
	return uc.Repo.CreateUser(ctx, u, roles)
}

func (uc UserUsecase) Update(ctx context.Context, id string, patch UserPatch, password *string) (_ Profile, err error) {
	event := AuditEvent{Action: AuditUserUpdate, TargetType: TargetUser, TargetID: id, Details: userPatchDetails(patch, password != nil)}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if err := hashPatchPassword(&patch, password); err != nil {
		return Profile{}, err
	}
	p, ids, err := uc.Repo.UpdateUser(ctx, id, patch)
	if err != nil {
		return Profile{}, err
	}
	return p, denySessions(ctx, uc.Auth, ids)
}

// Deactivate ends every session of the user and refuses new ones until
// Reactivate. It returns CannotDeactivateSelf when actor names the same user.
func (uc UserUsecase) Deactivate(ctx context.Context, actor, id string) (_ Profile, err error) {
	event := AuditEvent{Action: AuditUserDeactivate, TargetType: TargetUser, TargetID: id}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if strings.EqualFold(actor, id) {
		return Profile{}, CannotDeactivateSelf
	}
	p, ids, err := uc.Repo.SetUserActive(ctx, id, false)
	if err != nil {
		return Profile{}, err
	}
	event.Details = map[string]any{"revoked_sessions": len(ids)}
	return p, denySessions(ctx, uc.Auth, ids)
}

// Reactivate lets a deactivated user sign in again.
func (uc UserUsecase) Reactivate(ctx context.Context, id string) (_ Profile, err error) {
	event := AuditEvent{Action: AuditUserReactivate, TargetType: TargetUser, TargetID: id}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	p, _, err := uc.Repo.SetUserActive(ctx, id, true)
	return p, err
}

func (uc UserUsecase) Delete(ctx context.Context, actor, id string) (err error) {
	event := AuditEvent{Action: AuditUserDelete, TargetType: TargetUser, TargetID: id}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	if strings.EqualFold(actor, id) {
		return CannotDeleteSelf
	}
	ids, err := uc.Repo.DeleteUser(ctx, id)
	if err != nil {
		return err
	}
	return denySessions(ctx, uc.Auth, ids)
}
