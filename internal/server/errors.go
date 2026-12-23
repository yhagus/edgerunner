package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"edgerunner/internal/biz"
)

type problem struct {
	Details []detail `json:"details,omitempty"`
	Status  int      `json:"statusCode"`
	Code    string   `json:"errorCode"`
	Message string   `json:"message"`
}

// fieldFailures are the failures that blame one request field, so clients
// receive them as validation errors.
var fieldFailures = map[biz.Failure]violations{
	biz.UnknownRole:           {"roleIds": {"Unknown role"}},
	biz.UnknownPermission:     {"permissions": {"Unknown permission"}},
	biz.InvalidGitToken:       {"secret": {"Expected an access token without spaces"}},
	biz.InvalidSSHKey:         {"secret": {"Expected a private key in PEM format without a passphrase"}},
	biz.InvalidRemoteURL:      {"remoteUrl": {"Expected https://host/path, ssh://user@host/path or user@host:path without a password"}},
	biz.UnknownGitCredential:  {"gitCredentialId": {"Unknown Git Credential"}},
	biz.GitCredentialMismatch: {"gitCredentialId": {"An https remote takes an https_token and an SSH remote needs an ssh_key"}},
	biz.UnexpectedGitUsername: {"username": {"An SSH key takes its user from the remote URL"}},
}

func describe(err error) problem {
	if failure, ok := errors.AsType[biz.Failure](err); ok {
		if v := fieldFailures[failure]; v != nil {
			err = v
		}
	}
	var fields violations
	if errors.As(err, &fields) {
		return problem{fields.details(), 400, "VALIDATION_FAILED", fields.Error()}
	}
	var failure biz.Failure
	errors.As(err, &failure)
	p := problem{Code: string(failure)}
	switch failure {
	case badRequest, biz.InvalidToken, biz.InvalidCurrentPassword:
		p.Status, p.Message = 400, "Bad request"
	case biz.Unauthenticated, biz.InvalidCredentials, biz.InvalidRefresh:
		p.Status, p.Message = 401, "Unauthorized"
	case biz.Forbidden, biz.EmailNotVerified, biz.RegistrationDisabled, biz.AccountDeactivated:
		p.Status, p.Message = 403, "Forbidden"
	case biz.NotFound:
		p.Status, p.Message = 404, "Not found"
	case biz.EmailTaken, biz.RoleNameTaken, biz.CannotDeleteSelf, biz.CannotDeactivateSelf, biz.RoleProtected, biz.ProjectSlugTaken, biz.GitCredentialNameTaken, biz.GitCredentialInUse, biz.TrackedRepositoryNameTaken:
		p.Status, p.Message = 409, "Conflict"
	case biz.RateLimited:
		p.Status, p.Message = 429, "Too many requests"
	case biz.Unavailable:
		p.Status, p.Message = 503, "Service unavailable"
	default:
		p.Status, p.Code, p.Message = 500, "INTERNAL_ERROR", "Internal server error"
	}
	return p
}

// respond describes err for a response and logs an internal error, the one
// kind whose cause the response hides, so operators can find it by the
// request's correlation fields.
func respond(ctx context.Context, err error) problem {
	p := describe(err)
	if p.Status == http.StatusInternalServerError {
		slog.ErrorContext(ctx, "internal error", "error", err)
	}
	return p
}

func encodeError(w http.ResponseWriter, r *http.Request, err error) {
	p := respond(r.Context(), err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p) // the status is sent; the client went away
}
