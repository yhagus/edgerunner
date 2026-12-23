package service

import (
	"context"
	"net/url"
	"strings"
	"time"

	"edgerunner/internal/biz"
)

const (
	// APIPrefix starts the path of every API route.
	APIPrefix = "/api/v1/"
	// SignedPrefix starts a path whose next segment is a resource token.
	SignedPrefix = APIPrefix + "signed/"
)

// SignedURL returns a URL, relative to the API's origin, that opens path for
// biz.ResourceTokenTTL without an Authorization header. The token in it
// covers resource, a path at or above path, for GET requests to raw routes
// (server.RawRoute) and acts as the current user of ctx. Keep resource as
// narrow as the page behind the URL allows.
func SignedURL(ctx context.Context, auth *biz.AuthUsecase, resource, path string) (string, time.Time, error) {
	token, expiresAt, err := auth.IssueResourceToken(Current(ctx), resource)
	if err != nil {
		return "", time.Time{}, err
	}
	escaped := (&url.URL{Path: path}).EscapedPath()
	return SignedPrefix + token + "/" + strings.TrimPrefix(escaped, APIPrefix), expiresAt, nil
}
