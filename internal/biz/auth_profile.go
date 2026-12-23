package biz

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

// AuthProfileScope says whose Auth Profiles an operation reaches: the shared
// ones, or the personal ones of a single owner. The zero value reaches none.
type AuthProfileScope struct {
	Shared bool
	// OwnerID is the user a personal profile belongs to, empty when Shared.
	OwnerID string
}

// SharedAuthProfiles is the scope of the profiles the whole team uses.
func SharedAuthProfiles() AuthProfileScope { return AuthProfileScope{Shared: true} }

// PersonalAuthProfiles is the scope of the profiles only userID can see.
func PersonalAuthProfiles(userID string) AuthProfileScope { return AuthProfileScope{OwnerID: userID} }

// AuthProfile is an LLM gateway preset.
type AuthProfile struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	Scope                AuthProfileScope
	Name                 string
	// BaseURL is a normalized endpoint, see normalizeEndpoint.
	BaseURL string
	// SealedToken is the auth token encrypted for the row ID.
	SealedToken   []byte
	AllowedModels []string
	// DefaultModel is one of AllowedModels.
	DefaultModel string
}

// AuthProfileRepo stores Auth Profiles. A profile outside the given scope is
// NotFound, the same as one that does not exist.
type AuthProfileRepo interface {
	AuthProfiles(ctx context.Context, scope AuthProfileScope) ([]AuthProfile, error)
	// InsertAuthProfile returns AuthProfileNameTaken when the scope already
	// has a profile with that name, as UpdateAuthProfile does.
	InsertAuthProfile(ctx context.Context, p AuthProfile) (AuthProfile, error)
	// UpdateAuthProfile locks the profile, lets change edit it and saves the
	// result, or nothing when change fails.
	UpdateAuthProfile(ctx context.Context, scope AuthProfileScope, id string, change func(*AuthProfile) error) (AuthProfile, error)
	DeleteAuthProfile(ctx context.Context, scope AuthProfileScope, id string) error

	// AuthProfile returns the profile whatever its scope. The caller decides
	// whether the user may know about it.
	AuthProfile(ctx context.Context, id string) (AuthProfile, error)
	// Profile returns the user with their current permissions.
	Profile(ctx context.Context, userID string) (Profile, error)
}

// NewAuthProfile holds the values of an Auth Profile to create.
type NewAuthProfile struct {
	Name, BaseURL, AuthToken string
	AllowedModels            []string
	DefaultModel             string
}

// AuthProfilePatch lists the changes to an Auth Profile; nil keeps a value.
type AuthProfilePatch struct {
	Name, BaseURL, AuthToken *string
	AllowedModels            *[]string
	DefaultModel             *string
}

// newAuthProfile validates in, gives the profile a new UUIDv7 and encrypts
// its token.
func newAuthProfile(secrets *SecretCipher, scope AuthProfileScope, in NewAuthProfile) (AuthProfile, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return AuthProfile{}, err
	}
	baseURL, err := normalizeEndpoint(in.BaseURL)
	if err != nil {
		return AuthProfile{}, err
	}
	p := AuthProfile{ID: id.String(), Scope: scope, Name: in.Name, BaseURL: baseURL,
		AllowedModels: in.AllowedModels, DefaultModel: in.DefaultModel}
	p.SealedToken = secrets.Seal(p.ID, []byte(in.AuthToken))
	return p, checkDefaultModel(p)
}

// fields names the values patch sets, for the audit trail.
func (patch AuthProfilePatch) fields() []string {
	fields := []string{}
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"name", patch.Name != nil}, {"base_url", patch.BaseURL != nil}, {"auth_token", patch.AuthToken != nil},
		{"allowed_models", patch.AllowedModels != nil}, {"default_model", patch.DefaultModel != nil},
	} {
		if f.set {
			fields = append(fields, f.name)
		}
	}
	return fields
}

// apply edits p as patch asks.
func (patch AuthProfilePatch) apply(secrets *SecretCipher, p *AuthProfile) error {
	if patch.Name != nil {
		p.Name = *patch.Name
	}
	if patch.BaseURL != nil {
		baseURL, err := normalizeEndpoint(*patch.BaseURL)
		if err != nil {
			return err
		}
		// Whoever may edit a profile must not be able to send its stored
		// token to a server of their own. The path counts too: gateways
		// tell tenants apart by it.
		if baseURL != p.BaseURL && patch.AuthToken == nil {
			return AuthTokenRequired
		}
		p.BaseURL = baseURL
	}
	if patch.AuthToken != nil {
		p.SealedToken = secrets.Seal(p.ID, []byte(*patch.AuthToken))
	}
	if patch.AllowedModels != nil {
		p.AllowedModels = *patch.AllowedModels
	}
	if patch.DefaultModel != nil {
		p.DefaultModel = *patch.DefaultModel
	}
	return checkDefaultModel(*p)
}

func checkDefaultModel(p AuthProfile) error {
	if !slices.Contains(p.AllowedModels, p.DefaultModel) {
		return DefaultModelNotAllowed
	}
	return nil
}
