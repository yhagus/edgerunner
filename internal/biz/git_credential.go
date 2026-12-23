package biz

import (
	"context"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)

// GitCredentialKind says how a Git Credential authenticates.
type GitCredentialKind string

// The kinds of Git Credential: an access token for https remotes and a
// private key for SSH remotes.
const (
	HTTPSToken GitCredentialKind = "https_token"
	SSHKey     GitCredentialKind = "ssh_key"
)

// defaultGitUsername accompanies an https token without a user. The common
// Git hosts accept any user there.
const defaultGitUsername = "git"

var (
	errInvalidGitToken       = &InvalidField{Code: InvalidGitToken, Field: "secret", Reason: "Expected an access token without spaces"}
	errInvalidSSHKey         = &InvalidField{Code: InvalidSSHKey, Field: "secret", Reason: "Expected a private key in PEM format without a passphrase"}
	errInvalidGitHost        = &InvalidField{Code: InvalidGitHost, Field: "host", Reason: "An https token needs the host it is for, such as github.com, and an SSH key takes none"}
	errUnexpectedGitUsername = &InvalidField{Code: UnexpectedGitUsername, Field: "username", Reason: "An SSH key takes its user from the remote URL"}
)

// GitCredential is a stored secret that Tracked Repositories are fetched
// with.
type GitCredential struct {
	CreatedAt, UpdatedAt time.Time
	ID                   string
	Name                 string
	Kind                 GitCredentialKind
	// Host is the only host[:port] an https token is sent to; empty for an SSH
	// key. Whoever may register a remote could otherwise read any token by
	// pointing one at a server of their own.
	Host string
	// Username accompanies an https token; empty for an SSH key.
	Username string
	// SealedSecret is encrypted by SecretCipher for the credential's ID.
	SealedSecret []byte
	// CreatedByID is empty once the creator's account is deleted.
	CreatedByID string
}

// GitCredentialPatch lists the changes to a Git Credential; nil fields stay
// as they are.
type GitCredentialPatch struct {
	Name, Username *string
	SealedSecret   []byte
}

// GitCredentialRepo stores Git Credentials.
type GitCredentialRepo interface {
	// GitCredentials returns the credential with the given ID, or every
	// credential ordered by name when id is empty.
	GitCredentials(ctx context.Context, id string) ([]GitCredential, error)
	InsertGitCredential(ctx context.Context, c GitCredential) (GitCredential, error)
	UpdateGitCredential(ctx context.Context, id string, patch GitCredentialPatch) (GitCredential, error)
	// DeleteGitCredential fails with GitCredentialInUse while a Tracked
	// Repository references the credential.
	DeleteGitCredential(ctx context.Context, id string) error
}

// GitCredentialUsecase manages Git Credentials. Secrets go in and never come
// out: only a sync decrypts them.
type GitCredentialUsecase struct {
	Repo   GitCredentialRepo
	Cipher *SecretCipher
	Audit  *Auditor
}

// Create validates and encrypts secret and stores it as c.
func (uc GitCredentialUsecase) Create(ctx context.Context, c GitCredential, secret string) (_ GitCredential, err error) {
	event := AuditEvent{Action: AuditGitCredentialCreate, TargetType: TargetGitCredential, Details: map[string]any{"name": c.Name, "kind": string(c.Kind)}}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	secret, err = checkGitSecret(c.Kind, secret)
	if err != nil {
		return GitCredential{}, err
	}
	if c.Username, err = gitUsername(c.Kind, c.Username); err != nil {
		return GitCredential{}, err
	}
	if c.Host, err = gitHost(c.Kind, c.Host); err != nil {
		return GitCredential{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return GitCredential{}, err
	}
	c.ID, event.TargetID = id.String(), id.String()
	c.SealedSecret = uc.Cipher.Seal(c.ID, []byte(secret))
	return uc.Repo.InsertGitCredential(ctx, c)
}

// Update changes the name, user or secret of the credential with the given
// ID; nil keeps the stored value. Its kind and host are permanent.
func (uc GitCredentialUsecase) Update(ctx context.Context, id string, name, username, secret *string) (_ GitCredential, err error) {
	event := AuditEvent{Action: AuditGitCredentialUpdate, TargetType: TargetGitCredential, TargetID: id, Details: map[string]any{"rotated": secret != nil}}
	if name != nil {
		event.Details["name"] = *name
	}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	stored, err := uc.Repo.GitCredentials(ctx, id)
	if err != nil {
		return GitCredential{}, err
	}
	kind, patch := stored[0].Kind, GitCredentialPatch{Name: name}
	if username != nil {
		user, err := gitUsername(kind, *username)
		if err != nil {
			return GitCredential{}, err
		}
		patch.Username = &user
	}
	if secret != nil {
		value, err := checkGitSecret(kind, *secret)
		if err != nil {
			return GitCredential{}, err
		}
		patch.SealedSecret = uc.Cipher.Seal(id, []byte(value))
	}
	return uc.Repo.UpdateGitCredential(ctx, id, patch)
}

// Delete removes the credential with the given ID unless a Tracked
// Repository uses it.
func (uc GitCredentialUsecase) Delete(ctx context.Context, id string) (err error) {
	event := AuditEvent{Action: AuditGitCredentialDelete, TargetType: TargetGitCredential, TargetID: id}
	defer func() { uc.Audit.Result(ctx, event, err) }()
	return uc.Repo.DeleteGitCredential(ctx, id)
}

// checkGitSecret returns secret in the form to store. A private key must be
// usable without a passphrase, because nobody is there to type one.
func checkGitSecret(kind GitCredentialKind, secret string) (string, error) {
	secret = strings.TrimSpace(secret)
	if kind == SSHKey {
		secret = strings.ReplaceAll(secret, "\r\n", "\n") + "\n"
		if _, err := ssh.ParsePrivateKey([]byte(secret)); err != nil {
			return "", errInvalidSSHKey
		}
		return secret, nil
	}
	if secret == "" || strings.ContainsFunc(secret, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return "", errInvalidGitToken
	}
	return secret, nil
}

// gitUsername returns the user to store with a credential of the given kind.
func gitUsername(kind GitCredentialKind, username string) (string, error) {
	switch {
	case kind == SSHKey && username != "":
		return "", errUnexpectedGitUsername
	case kind == HTTPSToken && username == "":
		return defaultGitUsername, nil
	default:
		return username, nil
	}
}

// gitHost returns the host to store with a credential of the given kind, in
// the spelling of remoteHostPort.
func gitHost(kind GitCredentialKind, host string) (string, error) {
	if kind == SSHKey {
		if host != "" {
			return "", errInvalidGitHost
		}
		return "", nil
	}
	u, err := url.Parse("https://" + host)
	if err != nil || u.Host != host || !remoteHost.MatchString(u.Hostname()) || !validPort(u) {
		return "", errInvalidGitHost
	}
	return remoteHostPort(u), nil
}
