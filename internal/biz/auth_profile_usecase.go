package biz

import "context"

// AuthProfileUsecase manages Auth Profiles. The caller has already checked
// the permission for the scope it passes.
type AuthProfileUsecase struct {
	Repo    AuthProfileRepo
	Secrets *SecretCipher
	Audit   *Auditor
}

// Create adds a profile to scope. It returns AuthProfileNameTaken,
// InvalidEndpoint or DefaultModelNotAllowed.
func (uc AuthProfileUsecase) Create(ctx context.Context, scope AuthProfileScope, in NewAuthProfile) (_ AuthProfile, err error) {
	event := authProfileEvent(AuditAuthProfileCreate, scope, "")
	defer func() { uc.Audit.Result(ctx, event, err) }()
	profile, err := newAuthProfile(uc.Secrets, scope, in)
	if err != nil {
		return AuthProfile{}, err
	}
	event.TargetID, event.Details["base_url"] = profile.ID, profile.BaseURL
	return uc.Repo.InsertAuthProfile(ctx, profile)
}

// Update applies patch to the profile in scope. Besides the failures of
// Create it returns NotFound, and AuthTokenRequired when patch moves the
// profile to another endpoint without a token for it.
func (uc AuthProfileUsecase) Update(ctx context.Context, scope AuthProfileScope, id string, patch AuthProfilePatch) (_ AuthProfile, err error) {
	event := authProfileEvent(AuditAuthProfileUpdate, scope, id)
	event.Details["changed"] = patch.fields()
	defer func() { uc.Audit.Result(ctx, event, err) }()
	saved, err := uc.Repo.UpdateAuthProfile(ctx, scope, id, func(p *AuthProfile) error { return patch.apply(uc.Secrets, p) })
	if err != nil {
		return AuthProfile{}, err
	}
	if patch.BaseURL != nil {
		event.Details["base_url"] = saved.BaseURL
	}
	return saved, nil
}

// Delete removes the profile in scope together with its token.
func (uc AuthProfileUsecase) Delete(ctx context.Context, scope AuthProfileScope, id string) (err error) {
	event := authProfileEvent(AuditAuthProfileDelete, scope, id)
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.DeleteAuthProfile(ctx, scope, id)
}

// authProfileEvent starts the audit event of an operation in scope. Add a
// base URL to its details only once validated: before that it may contain
// credentials.
func authProfileEvent(action AuditAction, scope AuthProfileScope, id string) AuditEvent {
	name := "personal"
	if scope.Shared {
		name = "shared"
	}
	return AuditEvent{Action: action, TargetType: TargetAuthProfile, TargetID: id, Details: map[string]any{"scope": name}}
}
