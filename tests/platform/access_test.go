package platform_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"

	policyv1 "edgerunner/api/policy/v1"
	"edgerunner/internal/biz"
	_ "edgerunner/internal/server" // Links the API of every served service.
	"edgerunner/tests/support"
)

// operation is one declared RPC with its HTTP binding.
type operation struct {
	name                 string // /api.auth.v1.UserService/GetUser
	access               *policyv1.Access
	input, output        protoreflect.MessageDescriptor
	httpMethod, httpPath string
}

var pathVariable = regexp.MustCompile(`\{[^}]+\}`)

// TestEveryOperationEnforcesItsAccessPolicy calls each declared operation on
// both transports, anonymously and as a viewer. New services are covered as
// soon as the server registers them.
func TestEveryOperationEnforcesItsAccessPolicy(t *testing.T) {
	t.Parallel()
	srv := support.NewStack(t, nil).Start(t)
	viewer := srv.SignIn(t, biz.RoleViewer)
	operations := declaredOperations(t)
	if len(operations) < 20 {
		t.Fatalf("found %d operations, want the whole API", len(operations))
	}
	for _, op := range operations {
		t.Run(strings.TrimPrefix(op.name, "/"), func(t *testing.T) {
			permission := op.access.GetPermission()
			switch {
			case op.access.GetPublic(), op.access.GetAuthenticated():
			case permission == "":
				t.Fatal("no access policy declared")
			case !slices.Contains(biz.Permissions(), permission):
				t.Fatalf("permission %q is not in the catalog", permission)
			}
			if op.access.GetPublic() {
				return
			}
			if err := op.call(t, srv, ""); status.Code(err) != codes.Unauthenticated {
				t.Errorf("anonymous RPC = %v, want Unauthenticated", err)
			}
			srv.Do(t, op.httpMethod, op.httpPath, "", nil).WantError(t, 401, "AUTH_UNAUTHENTICATED")
			if permission == "" || slices.Contains(viewerGrants, permission) {
				return
			}
			if err := op.call(t, srv, viewer.AccessToken); status.Code(err) != codes.PermissionDenied {
				t.Errorf("RPC as viewer = %v, want PermissionDenied", err)
			}
			srv.Do(t, op.httpMethod, op.httpPath, viewer.AccessToken, nil).WantError(t, 403, "AUTH_FORBIDDEN")
		})
	}
}

// call invokes the operation over gRPC with an empty request. Access is
// decided before the request is validated.
func (op operation) call(t *testing.T, srv *support.Server, accessToken string) error {
	t.Helper()
	ctx := t.Context()
	if accessToken != "" {
		ctx = support.Bearer(ctx, accessToken)
	}
	return srv.GRPC.Invoke(ctx, op.name, dynamicpb.NewMessage(op.input), dynamicpb.NewMessage(op.output))
}

// declaredOperations lists the operations of every service under api/.
func declaredOperations(t *testing.T) []operation {
	t.Helper()
	var operations []operation
	protoregistry.GlobalFiles.RangeFiles(func(file protoreflect.FileDescriptor) bool {
		if !strings.HasPrefix(string(file.Package()), "api.") {
			return true
		}
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			for j := range service.Methods().Len() {
				method := service.Methods().Get(j)
				op := operation{name: "/" + string(service.FullName()) + "/" + string(method.Name()), input: method.Input(), output: method.Output()}
				op.access, _ = proto.GetExtension(method.Options(), policyv1.E_Access).(*policyv1.Access)
				rule, _ := proto.GetExtension(method.Options(), annotations.E_Http).(*annotations.HttpRule)
				op.httpMethod, op.httpPath = binding(t, op.name, rule)
				operations = append(operations, op)
			}
		}
		return true
	})
	return operations
}

// binding returns the HTTP method and a concrete path of rule.
func binding(t *testing.T, name string, rule *annotations.HttpRule) (method, path string) {
	t.Helper()
	switch {
	case rule.GetGet() != "":
		method, path = "GET", rule.GetGet()
	case rule.GetPost() != "":
		method, path = "POST", rule.GetPost()
	case rule.GetPut() != "":
		method, path = "PUT", rule.GetPut()
	case rule.GetPatch() != "":
		method, path = "PATCH", rule.GetPatch()
	case rule.GetDelete() != "":
		method, path = "DELETE", rule.GetDelete()
	default:
		t.Errorf("%s has no HTTP binding", name)
	}
	return method, pathVariable.ReplaceAllString(path, "01930000-0000-7000-8000-000000000009")
}
