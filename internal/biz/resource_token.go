package biz

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ResourceTokenTTL is how long a resource token opens its resource. It covers
// watching a video or reading a report; clients ask for a new one after that.
const ResourceTokenTTL = 10 * time.Minute

// resourceClaims let their bearer act as one Login Session on one resource.
type resourceClaims struct {
	accessClaims
	// Resource is a URL path; the token covers it and everything below it.
	Resource string `json:"res"`
}

// resourceKey signs resource tokens. It differs from the key of access
// tokens, so neither kind of token is ever accepted as the other.
func (uc *AuthUsecase) resourceKey() ([]byte, error) {
	if len(uc.Secret) < 32 {
		return nil, Unavailable
	}
	return hkdf.Key(sha256.New, uc.Secret, nil, "edgerunner resource token", sha256.Size)
}

// IssueResourceToken returns a token with which a browser reads resource, a
// URL path, and everything below it where it cannot send an Authorization
// header. It grants what id may do at the time of each use, and ends with
// ResourceTokenTTL or id's Login Session, whichever comes first.
func (uc *AuthUsecase) IssueResourceToken(id Identity, resource string) (token string, expiresAt time.Time, err error) {
	key, err := uc.resourceKey()
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now().UTC()
	expiresAt = now.Add(ResourceTokenTTL).Truncate(time.Second)
	claims := resourceClaims{Resource: resource, accessClaims: accessClaims{SessionID: id.SessionID,
		RegisteredClaims: jwt.RegisteredClaims{Subject: id.Profile.ID, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expiresAt)}}}
	token, err = jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
	return token, expiresAt, err
}

// AuthenticateResource returns the user behind a token of IssueResourceToken
// that covers path. It returns Unauthenticated when the token is invalid,
// expired or for something else, or its Login Session ended.
func (uc *AuthUsecase) AuthenticateResource(ctx context.Context, raw, path string) (Identity, error) {
	key, err := uc.resourceKey()
	if err != nil {
		return Identity{}, err
	}
	var claims resourceClaims
	if err := parseClaims(raw, &claims, key); err != nil || claims.Resource == "" ||
		(path != claims.Resource && !strings.HasPrefix(path, claims.Resource+"/")) {
		return Identity{}, Unauthenticated
	}
	return uc.sessionIdentity(ctx, claims.Subject, claims.SessionID)
}

// StillAllowed checks again, for a connection that stays open, that id's
// Login Session is active and that the user still holds permission, in the
// Project with projectID unless that is empty. It returns Unauthenticated or
// Forbidden when not, and NotFound when the Project is gone.
func (uc *AuthUsecase) StillAllowed(ctx context.Context, id Identity, projectID, permission string) error {
	current, err := uc.CurrentProfile(ctx, id, projectID)
	if err != nil {
		return err
	}
	if !current.May(permission) {
		return Forbidden
	}
	return nil
}

// CurrentProfile returns the user of id with the permissions that they hold now,
// in the Project with projectID unless that is empty: none if they lost access
// to it. It returns Unauthenticated when id's Login Session has ended, and
// NotFound when the Project is gone.
func (uc *AuthUsecase) CurrentProfile(ctx context.Context, id Identity, projectID string) (Profile, error) {
	current, err := uc.sessionIdentity(ctx, id.Profile.ID, id.SessionID)
	if err != nil || projectID == "" {
		return current.Profile, err
	}
	stored, err := uc.Repo.ProjectRelationship(ctx, projectID, current.Profile.ID)
	if err != nil {
		return Profile{}, err
	}
	current.Profile.Permissions = NewProjectAccess(current.Profile, stored).Permissions
	return current.Profile, nil
}

// parseClaims verifies an HS256 token that must expire into claims.
func parseClaims(raw string, claims jwt.Claims, key []byte) error {
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
	return err
}

// sessionIdentity returns the user of an active Login Session, or
// Unauthenticated when it ended.
func (uc *AuthUsecase) sessionIdentity(ctx context.Context, userID, sessionID string) (Identity, error) {
	if uuid.Validate(userID) != nil || uuid.Validate(sessionID) != nil {
		return Identity{}, Unauthenticated
	}
	_, revoked, err := uc.Cache.Get(ctx, revokedPrefix+sessionID)
	if err != nil {
		return Identity{}, Unavailable
	}
	if revoked {
		return Identity{}, Unauthenticated
	}
	active, err := uc.Repo.ActiveSession(ctx, userID, sessionID)
	if err != nil {
		return Identity{}, Unavailable
	}
	if !active {
		return Identity{}, Unauthenticated
	}
	profile, err := uc.Repo.Profile(ctx, userID)
	if err != nil {
		return Identity{}, Unavailable
	}
	return Identity{SessionID: sessionID, Profile: profile}, nil
}
