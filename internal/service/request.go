package service

import (
	"context"
	"net"

	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc/peer"

	"edgerunner/internal/biz"
)

type clientIPKey struct{}

// WithClientIP records the client IP the transport layer resolved for the request.
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

// ClientIP returns the IP recorded by WithClientIP, or the connected peer's IP.
func ClientIP(ctx context.Context) string {
	if ip, ok := ctx.Value(clientIPKey{}).(string); ok {
		return ip
	}
	return RemoteIP(ctx)
}

// RemoteIP returns the IP of the connected peer, ignoring forwarding headers.
func RemoteIP(ctx context.Context) string {
	var addr string
	if r, ok := khttp.RequestFromServerContext(ctx); ok {
		addr = r.RemoteAddr
	} else if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		addr = p.Addr.String()
	}
	ip, _, _ := net.SplitHostPort(addr)
	return ip
}

type identityKey struct{}

// WithIdentity records the signed-in user.
func WithIdentity(ctx context.Context, id biz.Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// Current returns the signed-in user. In a request about a Project, the
// permissions are those that the user has there.
func Current(ctx context.Context) biz.Identity {
	return ctx.Value(identityKey{}).(biz.Identity)
}

type projectKey struct{}

type currentProject struct {
	id     string
	access biz.ProjectAccess
}

// WithProject records the Project of the request with what the user of ctx may
// do in it, and leaves them no other permissions.
func WithProject(ctx context.Context, projectID string, access biz.ProjectAccess) context.Context {
	id := Current(ctx)
	id.Profile.Permissions = access.Permissions
	return context.WithValue(WithIdentity(ctx, id), projectKey{}, currentProject{projectID, access})
}

// CurrentProject returns what WithProject recorded, or an empty ID for a request
// that is not about one Project.
func CurrentProject(ctx context.Context) (projectID string, access biz.ProjectAccess) {
	p, _ := ctx.Value(projectKey{}).(currentProject)
	return p.id, p.access
}
