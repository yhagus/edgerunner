package server

import (
	"context"
	"slices"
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

// authorize admits requests that satisfy the access policy of their operation
// or the permission of their raw route.
func authorize(auth *biz.AuthUsecase) middleware.Middleware {
	return func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			tr, _ := transport.FromServerContext(ctx)
			access := operationPolicy(tr.Operation())
			permission, isRaw := ctx.Value(rawPermissionKey{}).(string)
			if isRaw {
				access = &policy.Access{Requirement: &policy.Access_Permission{Permission: permission}}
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
			if !access.GetAuthenticated() && (access.GetPermission() == "" || !slices.Contains(id.Profile.Permissions, access.GetPermission())) {
				err := biz.Forbidden
				auth.Audit.Result(ctx, biz.AuditEvent{Action: biz.AuditAccessDenied, Details: map[string]any{"operation": tr.Operation()}}, err)
				return nil, err
			}
			return next(ctx, req)
		}
	}
}
