package server

import (
	"context"
	"strings"
	"time"

	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport/grpc"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agentprofilev1 "edgerunner/api/agentprofile/v1"
	artifactv1 "edgerunner/api/artifact/v1"
	authv1 "edgerunner/api/auth/v1"
	authprofilev1 "edgerunner/api/authprofile/v1"
	chatv1 "edgerunner/api/chat/v1"
	healthv1 "edgerunner/api/health/v1"
	mcpcatalogv1 "edgerunner/api/mcpcatalog/v1"
	projectv1 "edgerunner/api/project/v1"
	rolev1 "edgerunner/api/role/v1"
	runnerv1 "edgerunner/api/runner/v1"
	usagev1 "edgerunner/api/usage/v1"
	"edgerunner/internal/biz"
	"edgerunner/internal/service"
)

// NewGRPCServer serves services at addr behind observer and the guard, giving
// each call timeout to finish.
func NewGRPCServer(addr string, timeout time.Duration, services Services, guard Guard, observer Observer) *grpc.Server {
	health, auth, roles := services.Health, services.Auth, services.Roles
	srv := grpc.NewServer(grpc.Address(addr), grpc.Timeout(timeout), grpc.Middleware(observer.rpc, rpcErrors, guard.clientAddress, guard.throttle, authorize(auth.Auth), validate))
	rolev1.RegisterRoleServiceServer(srv, roles)
	rolev1.RegisterPermissionServiceServer(srv, &service.PermissionService{})
	authv1.RegisterAuthServiceServer(srv, auth)
	authv1.RegisterUserServiceServer(srv, services.Users)
	authv1.RegisterSessionServiceServer(srv, &service.SessionService{Auth: auth.Auth})
	authprofilev1.RegisterSharedAuthProfileServiceServer(srv, services.SharedAuthProfiles)
	authprofilev1.RegisterPersonalAuthProfileServiceServer(srv, services.PersonalAuthProfiles)
	agentprofilev1.RegisterAgentProfileServiceServer(srv, services.AgentProfile)
	mcpcatalogv1.RegisterMcpCatalogServiceServer(srv, services.MCPCatalog)
	healthv1.RegisterHealthServiceServer(srv, health)
	artifactv1.RegisterArtifactServiceServer(srv, services.Artifacts)
	projectv1.RegisterProjectServiceServer(srv, services.Projects)
	projectv1.RegisterProjectMemberServiceServer(srv, services.ProjectMembers)
	projectv1.RegisterGitCredentialServiceServer(srv, services.GitCredentials)
	projectv1.RegisterTrackedRepositoryServiceServer(srv, services.TrackedRepositories)
	projectv1.RegisterQaAssetServiceServer(srv, services.QAAssets)
	projectv1.RegisterRepositoryExplorerServiceServer(srv, services.RepositoryExplorer)
	projectv1.RegisterTargetEnvironmentServiceServer(srv, services.TargetEnvironments)
	projectv1.RegisterEnvironmentSecretServiceServer(srv, services.EnvironmentSecrets)
	projectv1.RegisterTestRunServiceServer(srv, services.TestRuns)
	projectv1.RegisterInteractiveTakeoverServiceServer(srv, services.InteractiveTakeovers)
	projectv1.RegisterBrowserAuthStateServiceServer(srv, services.BrowserAuthStates)
	projectv1.RegisterQaFindingServiceServer(srv, services.QAFindings)
	projectv1.RegisterBusinessRequirementServiceServer(srv, services.BusinessRequirements)
	projectv1.RegisterAcceptanceReviewServiceServer(srv, services.AcceptanceReviews)
	projectv1.RegisterAcceptanceImportServiceServer(srv, services.AcceptanceImports)
	projectv1.RegisterAcceptanceAssistanceServiceServer(srv, services.AcceptanceAssistance)
	projectv1.RegisterChangeImpactServiceServer(srv, services.ChangeImpacts)
	projectv1.RegisterVerificationServiceServer(srv, services.Verification)
	projectv1.RegisterProgressServiceServer(srv, services.Progress)
	projectv1.RegisterDecisionServiceServer(srv, services.Decisions)
	projectv1.RegisterAcceptanceCompletionServiceServer(srv, services.Completions)
	projectv1.RegisterAcceptanceReportServiceServer(srv, services.AcceptanceReports)
	projectv1.RegisterReportScheduleServiceServer(srv, services.ReportSchedules)
	projectv1.RegisterScenarioServiceServer(srv, services.Scenarios)
	projectv1.RegisterRunPresetServiceServer(srv, services.RunPresets)
	projectv1.RegisterScheduledRunServiceServer(srv, services.ScheduledRuns)
	chatv1.RegisterChatThreadServiceServer(srv, services.ChatThreads)
	runnerv1.RegisterRunnerSettingsServiceServer(srv, services.RunnerSettings)
	usagev1.RegisterUsageServiceServer(srv, services.Usage)
	return srv
}

func rpcErrors(next middleware.Handler) middleware.Handler {
	return func(ctx context.Context, req any) (any, error) {
		result, err := next(ctx, req)
		if err == nil {
			return result, nil
		}
		p := respond(ctx, err)
		code := map[int]codes.Code{
			400: codes.InvalidArgument, 401: codes.Unauthenticated, 403: codes.PermissionDenied,
			404: codes.NotFound, 409: codes.FailedPrecondition, 429: codes.ResourceExhausted,
			500: codes.Internal, 503: codes.Unavailable,
		}[p.Status]
		switch biz.Failure(p.Code) {
		case biz.EmailTaken, biz.RoleNameTaken, biz.AuthProfileNameTaken, biz.MCPServerNameTaken, biz.SkillNameTaken,
			biz.ProjectSlugTaken, biz.ProjectMemberExists, biz.GitCredentialNameTaken, biz.TrackedRepositoryNameTaken,
			biz.TargetEnvironmentNameTaken, biz.EnvironmentSecretKeyTaken, biz.AssetPathTaken, biz.RunPresetNameTaken,
			biz.ScheduledRunNameTaken, biz.BrowserAuthStateLabelTaken,
			biz.BusinessAreaNameTaken, biz.RequirementReferenceTaken, biz.ReportScheduleExists, biz.ResponsibilityAssigned:
			code = codes.AlreadyExists
		}
		s := status.New(code, p.Message)
		s, err = s.WithDetails(&errdetails.ErrorInfo{Reason: p.Code})
		if err == nil && len(p.Details) > 0 {
			bad := &errdetails.BadRequest{}
			for _, d := range p.Details {
				bad.FieldViolations = append(bad.FieldViolations, &errdetails.BadRequest_FieldViolation{Field: d.Field, Description: strings.Join(d.Errors, ", ")})
			}
			s, err = s.WithDetails(bad)
		}
		if err != nil {
			return nil, status.Error(codes.Internal, "Internal server error")
		}
		return nil, s.Err()
	}
}
