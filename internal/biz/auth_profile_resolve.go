package biz

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// ResolvedAuthProfile is what one agent turn needs to call its LLM gateway.
type ResolvedAuthProfile struct {
	ProfileID string
	BaseURL   string
	Model     string
	// Token enters the environment of the agent process, nothing else.
	Token Secret
}

// Resolve returns the credential userID gets for a turn with the given
// profile and model; an empty model selects the profile's default. It reads
// the user's current permissions, so the result is right even when time has
// passed since the turn was requested.
//
// It returns NotFound when the user may not use the profile, as when it does
// not exist, ModelNotAllowed when the profile does not offer model, and
// AccountDeactivated.
func (uc AuthProfileUsecase) Resolve(ctx context.Context, userID, profileID, model string) (ResolvedAuthProfile, error) {
	user, err := uc.Repo.Profile(ctx, userID)
	if err != nil {
		return ResolvedAuthProfile{}, err
	}
	if !user.Active() {
		return ResolvedAuthProfile{}, AccountDeactivated
	}
	if uuid.Validate(profileID) != nil {
		return ResolvedAuthProfile{}, NotFound
	}
	profile, err := uc.Repo.AuthProfile(ctx, profileID)
	if err != nil {
		return ResolvedAuthProfile{}, err
	}
	if !profile.Scope.usableBy(user) {
		return ResolvedAuthProfile{}, NotFound
	}
	if model == "" {
		model = profile.DefaultModel
	}
	if !slices.Contains(profile.AllowedModels, model) {
		return ResolvedAuthProfile{}, ModelNotAllowed
	}
	token, err := uc.Secrets.Open(profile.ID, profile.SealedToken)
	if err != nil {
		return ResolvedAuthProfile{}, fmt.Errorf("auth profile %s: %w", profile.ID, err)
	}
	return ResolvedAuthProfile{ProfileID: profile.ID, BaseURL: profile.BaseURL, Model: model, Token: NewSecret(string(token))}, nil
}

// usableBy reports whether user may run the agent with a profile of scope s:
// a shared one, or a personal one they own, given the permission to read it.
func (s AuthProfileScope) usableBy(user Profile) bool {
	if s.Shared {
		return slices.Contains(user.Permissions, "shared_auth_profiles:read")
	}
	return s.OwnerID == user.ID && slices.Contains(user.Permissions, "personal_auth_profiles:read")
}
