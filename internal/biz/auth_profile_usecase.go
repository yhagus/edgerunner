package biz

import "context"

// AuthProfileUsecase manages Auth Profiles. The caller has already checked
// the permission for the scope it passes.
type AuthProfileUsecase struct {
	Repo    AuthProfileRepo
	Secrets *SecretCipher
}

// Create adds a profile to scope. It returns AuthProfileNameTaken or a
// failure naming the invalid value.
func (uc AuthProfileUsecase) Create(ctx context.Context, scope AuthProfileScope, in NewAuthProfile) (AuthProfile, error) {
	profile, err := newAuthProfile(uc.Secrets, scope, in)
	if err != nil {
		return AuthProfile{}, err
	}
	return uc.Repo.InsertAuthProfile(ctx, profile)
}

// Update applies patch to the profile in scope. It fails like Create, or
// with NotFound.
func (uc AuthProfileUsecase) Update(ctx context.Context, scope AuthProfileScope, id string, patch AuthProfilePatch) (AuthProfile, error) {
	return uc.Repo.UpdateAuthProfile(ctx, scope, id, func(p *AuthProfile) error { return patch.apply(uc.Secrets, p) })
}

// Delete removes the profile in scope together with its token.
func (uc AuthProfileUsecase) Delete(ctx context.Context, scope AuthProfileScope, id string) error {
	return uc.Repo.DeleteAuthProfile(ctx, scope, id)
}
