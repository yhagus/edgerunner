package server

import (
	"context"
	"errors"
	"strings"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	policy "edgerunner/api/policy/v1"
	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// operationDescriptor returns the declaration of an operation such as
// /api.auth.v1.UserService/GetUser, or nil when it has none.
func operationDescriptor(operation string) protoreflect.Descriptor {
	name := strings.ReplaceAll(strings.TrimPrefix(operation, "/"), "/", ".")
	desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(name))
	if err != nil {
		return nil
	}
	return desc
}

func operationPolicy(operation string) *policy.Access {
	desc := operationDescriptor(operation)
	if desc == nil {
		return nil
	}
	access, _ := proto.GetExtension(desc.Options(), policy.E_Access).(*policy.Access)
	return access
}

func authenticateBearer(ctx context.Context, auth *biz.AuthUsecase, tr transport.Transporter) (biz.Identity, error) {
	scheme, raw, ok := strings.Cut(tr.RequestHeader().Get("authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" {
		return biz.Identity{}, biz.Unauthenticated
	}
	return auth.Authenticate(ctx, raw)
}

// authenticateSigned accepts the token of a signed path for the resource the
// rest of that path names.
func authenticateSigned(ctx context.Context, auth *biz.AuthUsecase, token string) (biz.Identity, error) {
	r, ok := khttp.RequestFromServerContext(ctx)
	if !ok {
		return biz.Identity{}, biz.Unauthenticated
	}
	return auth.AuthenticateResource(ctx, token, r.URL.Path)
}

// requestProject returns the ID of the Project that a request names, or empty
// when it is about none.
func requestProject(ctx context.Context, access *policy.Access, req any) (string, error) {
	if raw, ok := ctx.Value(rawAccessKey{}).(rawAccess); ok {
		id, err := raw.project(ctx)
		if err != nil {
			return "", err
		}
		if id == "" && biz.InProject(raw.permission) {
			return "", biz.Forbidden
		}
		return id, nil
	}
	var name protoreflect.Name
	switch access.GetProject() {
	case policy.ProjectSource_PROJECT_SOURCE_OPERATION:
		return "", nil
	case policy.ProjectSource_PROJECT_SOURCE_ID:
		name = "id"
	default:
		name = "project_id"
	}
	msg, ok := req.(proto.Message)
	if !ok {
		return "", biz.Forbidden
	}
	field := msg.ProtoReflect().Descriptor().Fields().ByName(name)
	if field == nil {
		if biz.InProject(access.GetPermission()) {
			return "", biz.Forbidden
		}
		return "", nil
	}
	id := msg.ProtoReflect().Get(field).String()
	if !validID(id) {
		return "", badRequest
	}
	return biz.CanonicalID(id), nil
}

// authorize admits requests that satisfy the access policy of their operation
// or the permission of their raw route. When the request names a Project, the
// permission has to hold there: to an outsider the Project does not exist.
func authorize(auth *biz.AuthUsecase) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, _ := transport.FromServerContext(ctx)
			access := operationPolicy(tr.Operation())
			raw, isRaw := ctx.Value(rawAccessKey{}).(rawAccess)
			if isRaw {
				access = &policy.Access{Requirement: &policy.Access_Permission{Permission: raw.permission}}
			}
			if access.GetPublic() {
				return next(ctx, req)
			}
			var id biz.Identity
			var err error
			if token, ok := ctx.Value(signedTokenKey{}).(string); ok && isRaw {
				id, err = authenticateSigned(ctx, auth, token)
			} else {
				id, err = authenticateBearer(ctx, auth, tr)
			}
			if err != nil {
				return nil, err
			}
			ctx = service.WithIdentity(ctx, id)
			ctx, err = permit(ctx, auth.Repo, access, req)
			if errors.Is(err, biz.Forbidden) {
				auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditAccessDenied, Details: map[string]any{"operation": tr.Operation()}}, err)
			}
			if err != nil {
				return nil, err
			}
			return next(ctx, req)
		}
	}
}

// permit checks access for the user of ctx, first by their roles alone, so that
// who lacks the permission everywhere learns nothing about the Project. The
// returned context has the Project of the request; it is ctx when that failed.
func permit(ctx context.Context, repo biz.ProjectAccessReader, access *policy.Access, req any) (context.Context, error) {
	user, permission := service.Current(ctx).Profile, access.GetPermission()
	if !access.GetAuthenticated() && (permission == "" || !user.May(permission)) {
		return ctx, biz.Forbidden
	}
	projectID, err := requestProject(ctx, access, req)
	if err != nil {
		return ctx, err
	}
	if projectID == "" {
		if access.GetOwnerOnly() || access.GetRecovery() {
			return ctx, biz.Forbidden
		}
		return ctx, nil
	}
	// An operation that only needs a signed-in user has no permission to check
	// here, so it is refused: it must not name a Project.
	project, err := biz.RequireProjectPermission(ctx, repo, user, projectID, permission)
	if err != nil {
		return ctx, err
	}
	if access.GetOwnerOnly() && !project.Owner() {
		return ctx, biz.Forbidden
	}
	if access.GetRecovery() && !biz.MayRecoverProjects(user) {
		return ctx, biz.Forbidden
	}
	return service.WithProject(ctx, projectID, project), nil
}
