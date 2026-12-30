package platform_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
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

// A public method must reach its handler without a bearer token. A refused
// login or refresh must report the specific credential error on both transports.
type publicRequest struct {
	body       string
	httpStatus int
	rpcCode    codes.Code
	reason     string
}

func (want publicRequest) check(t *testing.T, srv *support.Server, op operation) {
	t.Helper()
	in := dynamicpb.NewMessage(op.input)
	var body any
	if want.body != "" {
		if err := protojson.Unmarshal([]byte(want.body), in); err != nil {
			t.Fatal(err)
		}
		if op.httpMethod != "GET" {
			body = want.body
		}
	}
	err := srv.GRPC.Invoke(t.Context(), op.name, in, dynamicpb.NewMessage(op.output))
	var reason string
	if err != nil {
		for _, detail := range status.Convert(err).Details() {
			if info, ok := detail.(*errdetails.ErrorInfo); ok {
				reason = info.Reason
			}
		}
	}
	if status.Code(err) != want.rpcCode || reason != want.reason {
		t.Errorf("anonymous RPC = %v (%s), want %s (%s)", err, reason, want.rpcCode, want.reason)
	}
	res := srv.Do(t, op.httpMethod, op.httpPath, "", body)
	if want.reason == "" {
		res.Want(t, want.httpStatus, nil)
	} else {
		res.WantError(t, want.httpStatus, want.reason)
	}
}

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
	// Keep this list independent of the declarations. Otherwise marking a
	// protected method public would silently bypass its anonymous checks.
	const unknownEmail = `{"email":"unknown@example.test"}`
	const unknownReport = `{"token":"01930000-0000-7000-8000-000000000009"}`
	public := map[string]publicRequest{
		"/api.health.v1.HealthService/Live":                       {"", 200, codes.OK, ""},
		"/api.health.v1.HealthService/Check":                      {"", 200, codes.OK, ""},
		"/api.auth.v1.AuthService/GetAuthSettings":                {"", 200, codes.OK, ""},
		"/api.auth.v1.AuthService/Register":                       {newcomer, 403, codes.PermissionDenied, "AUTH_REGISTRATION_DISABLED"},
		"/api.auth.v1.AuthService/VerifyEmail":                    {`{"token":"unknown"}`, 400, codes.InvalidArgument, "AUTH_INVALID_TOKEN"},
		"/api.auth.v1.AuthService/ResendVerification":             {unknownEmail, 202, codes.OK, ""},
		"/api.auth.v1.AuthService/ForgotPassword":                 {unknownEmail, 202, codes.OK, ""},
		"/api.auth.v1.AuthService/ResetPassword":                  {`{"token":"unknown","password":"new-password"}`, 400, codes.InvalidArgument, "AUTH_INVALID_TOKEN"},
		"/api.auth.v1.AuthService/Refresh":                        {`{"refreshToken":"unknown"}`, 401, codes.Unauthenticated, "AUTH_INVALID_REFRESH_TOKEN"},
		"/api.auth.v1.AuthService/Login":                          {`{"email":"unknown@example.test","password":"wrong-password"}`, 401, codes.Unauthenticated, "AUTH_INVALID_CREDENTIALS"},
		"/api.project.v1.TestRunService/GetSharedTestRunReport":   {unknownReport, 404, codes.NotFound, "NOT_FOUND"},
		"/api.project.v1.QaFindingService/GetSharedFindingReport": {unknownReport, 404, codes.NotFound, "NOT_FOUND"},
	}
	for _, op := range operations {
		probe, wantPublic := public[op.name]
		delete(public, op.name)
		t.Run(strings.TrimPrefix(op.name, "/"), func(t *testing.T) {
			if op.access.GetPublic() != wantPublic {
				t.Fatalf("public = %t, want %t", op.access.GetPublic(), wantPublic)
			}
			if wantPublic {
				probe.check(t, srv, op)
				return
			}
			permission := op.access.GetPermission()
			switch {
			case op.access.GetAuthenticated():
			case permission == "":
				t.Fatal("no access policy declared")
			case !slices.Contains(biz.Permissions(), permission):
				t.Fatalf("permission %q is not in the catalog", permission)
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
	for name := range public {
		t.Errorf("missing public method %s", name)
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
