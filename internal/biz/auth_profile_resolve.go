package biz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"
)

// AuthToken is a decrypted Auth Profile token. Printing or logging it gives
// a placeholder and encoding it fails; only Reveal returns the value. Call
// Reveal where the token enters the agent process environment, nowhere else.
type AuthToken struct {
	// reveal is a function because formatting packages print the contents of
	// unexported fields, but only the address of a function.
	reveal func() string
}

func newAuthToken(value string) AuthToken {
	return AuthToken{reveal: func() string { return value }}
}

// Reveal returns the token in clear text, empty for the zero AuthToken.
func (t AuthToken) Reveal() string {
	if t.reveal == nil {
		return ""
	}
	return t.reveal()
}

func (t AuthToken) String() string { return "[REDACTED]" }

// LogValue implements slog.LogValuer.
func (t AuthToken) LogValue() slog.Value { return slog.StringValue(t.String()) }

// MarshalText always fails, so JSON and other encoders report an error
// instead of writing the token or silently dropping it.
func (t AuthToken) MarshalText() ([]byte, error) {
	return nil, errors.New("an auth token cannot be encoded")
}

// ResolvedAuthProfile is what one agent turn needs to call its LLM gateway.
type ResolvedAuthProfile struct {
	ProfileID string
	BaseURL   string
	Model     string
	Token     AuthToken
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
	return ResolvedAuthProfile{ProfileID: profile.ID, BaseURL: profile.BaseURL, Model: model, Token: newAuthToken(string(token))}, nil
}

// usableBy reports whether user may run the agent with a profile of scope s:
// a shared one, or a personal one they own, given the permission to read it.
func (s AuthProfileScope) usableBy(user Profile) bool {
	if s.Shared {
		return slices.Contains(user.Permissions, "shared_auth_profiles:read")
	}
	return s.OwnerID == user.ID && slices.Contains(user.Permissions, "personal_auth_profiles:read")
}
