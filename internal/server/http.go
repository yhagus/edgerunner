package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	agentprofilev1 "edgerunner/api/agentprofile/v1"
	artifactv1 "edgerunner/api/artifact/v1"
	authv1 "edgerunner/api/auth/v1"
	authprofilev1 "edgerunner/api/authprofile/v1"
	chatv1 "edgerunner/api/chat/v1"
	healthv1 "edgerunner/api/health/v1"
	mcpcatalogv1 "edgerunner/api/mcpcatalog/v1"
	policy "edgerunner/api/policy/v1"
	projectv1 "edgerunner/api/project/v1"
	rolev1 "edgerunner/api/role/v1"
	runnerv1 "edgerunner/api/runner/v1"
	usagev1 "edgerunner/api/usage/v1"
	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// NewHTTPServer serves services at addr, giving each request timeout to
// finish. observer runs outermost, then the guard's browser controls.
func NewHTTPServer(addr string, timeout time.Duration, services Services, docsEnabled bool, guard Guard, observer Observer) *khttp.Server {
	health, auth, roles := services.Health, services.Auth, services.Roles
	missing := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { encodeError(w, r, biz.NotFound) })
	srv := khttp.NewServer(
		khttp.Address(addr), khttp.Timeout(timeout), khttp.Filter(append([]khttp.FilterFunc{observer.http}, append(guard.filters(), rawRequests)...)...), khttp.Middleware(observer.operation, guard.clientAddress, guard.throttle, authorize(auth.Auth), validate), khttp.ErrorEncoder(encodeError), khttp.ResponseEncoder(encodeResponse),
		khttp.RequestDecoder(decodeBody), khttp.RequestVarsDecoder(decodeVars), khttp.RequestQueryDecoder(decodeQuery),
		khttp.NotFoundHandler(missing), khttp.MethodNotAllowedHandler(missing),
	)
	rolev1.RegisterRoleServiceHTTPServer(srv, roles)
	rolev1.RegisterPermissionServiceHTTPServer(srv, &service.PermissionService{})
	authv1.RegisterAuthServiceHTTPServer(srv, auth)
	authv1.RegisterUserServiceHTTPServer(srv, services.Users)
	authv1.RegisterSessionServiceHTTPServer(srv, &service.SessionService{Auth: auth.Auth})
	authprofilev1.RegisterSharedAuthProfileServiceHTTPServer(srv, services.SharedAuthProfiles)
	authprofilev1.RegisterPersonalAuthProfileServiceHTTPServer(srv, services.PersonalAuthProfiles)
	agentprofilev1.RegisterAgentProfileServiceHTTPServer(srv, services.AgentProfile)
	mcpcatalogv1.RegisterMcpCatalogServiceHTTPServer(srv, services.MCPCatalog)
	healthv1.RegisterHealthServiceHTTPServer(srv, health)
	artifactv1.RegisterArtifactServiceHTTPServer(srv, services.Artifacts)
	mountRaw(srv, auth.Auth, services.Raw, services.live)
	projectv1.RegisterProjectServiceHTTPServer(srv, services.Projects)
	projectv1.RegisterProjectMemberServiceHTTPServer(srv, services.ProjectMembers)
	projectv1.RegisterGitCredentialServiceHTTPServer(srv, services.GitCredentials)
	projectv1.RegisterTrackedRepositoryServiceHTTPServer(srv, services.TrackedRepositories)
	projectv1.RegisterQaAssetServiceHTTPServer(srv, services.QAAssets)
	projectv1.RegisterRepositoryExplorerServiceHTTPServer(srv, services.RepositoryExplorer)
	projectv1.RegisterTargetEnvironmentServiceHTTPServer(srv, services.TargetEnvironments)
	projectv1.RegisterEnvironmentSecretServiceHTTPServer(srv, services.EnvironmentSecrets)
	projectv1.RegisterTestRunServiceHTTPServer(srv, services.TestRuns)
	projectv1.RegisterInteractiveTakeoverServiceHTTPServer(srv, services.InteractiveTakeovers)
	projectv1.RegisterBrowserAuthStateServiceHTTPServer(srv, services.BrowserAuthStates)
	projectv1.RegisterQaFindingServiceHTTPServer(srv, services.QAFindings)
	projectv1.RegisterBusinessRequirementServiceHTTPServer(srv, services.BusinessRequirements)
	projectv1.RegisterAcceptanceReviewServiceHTTPServer(srv, services.AcceptanceReviews)
	projectv1.RegisterAcceptanceImportServiceHTTPServer(srv, services.AcceptanceImports)
	projectv1.RegisterAcceptanceAssistanceServiceHTTPServer(srv, services.AcceptanceAssistance)
	projectv1.RegisterChangeImpactServiceHTTPServer(srv, services.ChangeImpacts)
	projectv1.RegisterVerificationServiceHTTPServer(srv, services.Verification)
	projectv1.RegisterProgressServiceHTTPServer(srv, services.Progress)
	projectv1.RegisterDecisionServiceHTTPServer(srv, services.Decisions)
	projectv1.RegisterAcceptanceCompletionServiceHTTPServer(srv, services.Completions)
	projectv1.RegisterAcceptanceReportServiceHTTPServer(srv, services.AcceptanceReports)
	projectv1.RegisterReportScheduleServiceHTTPServer(srv, services.ReportSchedules)
	projectv1.RegisterScenarioServiceHTTPServer(srv, services.Scenarios)
	projectv1.RegisterRunPresetServiceHTTPServer(srv, services.RunPresets)
	projectv1.RegisterScheduledRunServiceHTTPServer(srv, services.ScheduledRuns)
	chatv1.RegisterChatThreadServiceHTTPServer(srv, services.ChatThreads)
	runnerv1.RegisterRunnerSettingsServiceHTTPServer(srv, services.RunnerSettings)
	usagev1.RegisterUsageServiceHTTPServer(srv, services.Usage)
	if docsEnabled {
		registerDocs(srv)
	}
	if observer.ExposeMetrics {
		srv.Handle("/metrics", observer.metrics())
	}
	return srv
}

// encodeResponse writes value with the status successStatus gives its
// operation.
func encodeResponse(w http.ResponseWriter, r *http.Request, value any) error {
	if service.WriteDerivative(w, r) {
		return nil
	}
	msg := value.(proto.Message)
	fields := msg.ProtoReflect().Descriptor().Fields()
	status := successStatus(r, fields.Len() == 0)
	if fields.Len() == 0 {
		w.WriteHeader(status)
		_, err := w.Write(nil)
		return err
	}
	data, err := (protojson.MarshalOptions{EmitUnpopulated: true}).Marshal(msg)
	if err != nil {
		return err
	}
	// Only non-paginated list responses use bare arrays.
	if fields.Len() == 1 && fields.Get(0).Name() == "items" && fields.Get(0).IsList() {
		var wrapper struct{ Items json.RawMessage }
		if err := json.Unmarshal(data, &wrapper); err != nil {
			return err
		}
		data = wrapper.Items
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, err = w.Write(data)
	return err
}

// successStatus returns the status the operation behind r declares with
// (api.policy.v1.success_status). Without one, a response without content is
// 204, a POST operation named Create... is 201 and the rest are 200.
func successStatus(r *http.Request, empty bool) int {
	var operation string
	if tr, ok := transport.FromServerContext(r.Context()); ok {
		operation = tr.Operation()
	}
	if method := operationDescriptor(operation); method != nil {
		if declared, _ := proto.GetExtension(method.Options(), policy.E_SuccessStatus).(int32); declared != 0 {
			return int(declared)
		}
	}
	_, name, _ := strings.Cut(strings.TrimPrefix(operation, "/"), "/")
	switch {
	case empty:
		return http.StatusNoContent
	case r.Method == http.MethodPost && strings.HasPrefix(name, "Create"):
		return http.StatusCreated
	default:
		return http.StatusOK
	}
}
