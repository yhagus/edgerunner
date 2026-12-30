package server

import (
	"sync"

	"edgerunner/internal/service"
)

// Services holds the application services that every transport serves. To add
// a service, add its field here, construct it in cmd/server/main.go and
// register it in NewHTTPServer and, in dual-transport projects, NewGRPCServer.
type Services struct {
	Health *service.HealthService
	Auth   *service.AuthService
	Users  *service.UserService
	Roles  *service.RoleService

	SharedAuthProfiles   *service.SharedAuthProfileService
	PersonalAuthProfiles *service.PersonalAuthProfileService

	MCPCatalog   *service.MCPCatalogService
	AgentProfile *service.AgentProfileService

	Projects            *service.ProjectService
	ProjectMembers      *service.ProjectMemberService
	GitCredentials      *service.GitCredentialService
	TrackedRepositories *service.TrackedRepositoryService
	RepositoryExplorer  *service.RepositoryExplorerService
	TargetEnvironments  *service.TargetEnvironmentService
	EnvironmentSecrets  *service.EnvironmentSecretService

	QAAssets *service.QAAssetService

	ChatThreads *service.ChatThreadService

	Artifacts *service.ArtifactService
	TestRuns  *service.TestRunService

	InteractiveTakeovers *service.InteractiveTakeoverService
	BrowserAuthStates    *service.BrowserAuthStateService

	QAFindings           *service.QAFindingService
	BusinessRequirements *service.BusinessRequirementService
	AcceptanceReviews    *service.AcceptanceReviewService
	AcceptanceImports    *service.AcceptanceImportService
	AcceptanceAssistance *service.AcceptanceAssistanceService
	ChangeImpacts        *service.ChangeImpactService
	Verification         *service.VerificationService
	Progress             *service.ProgressService
	Decisions            *service.DecisionService
	Completions          *service.CompletionService
	AcceptanceReports    *service.ReportService
	ReportSchedules      *service.ReportScheduleService

	Scenarios  *service.ScenarioService
	RunPresets *service.RunPresetService

	ScheduledRuns *service.ScheduledRunService

	RunnerSettings *service.RunnerSettingsService
	Usage          *service.UsageService

	// Raw lists the HTTP routes that are not Protobuf operations.
	Raw []RawRoute
	// live is set by NewTransports. See patientServer.
	live *sync.WaitGroup
}
