package biz

// Failure identifies an application failure independently of the transport.
// Its text is the error code clients receive.
type Failure string

func (f Failure) Error() string { return string(f) }

// InvalidField rejects one value of a request when the reason depends on the
// request, such as the name of an unknown parameter. It matches Code.
type InvalidField struct {
	Code Failure
	// Field is the JSON name of the request field.
	Field string
	// Reason is shown to the user. It never repeats a secret value.
	Reason string
}

func (e *InvalidField) Error() string { return string(e.Code) }

// Unwrap returns the failure code.
func (e *InvalidField) Unwrap() error { return e.Code }

// The failures the business and data layers report. internal/server maps
// each to a response status; any other error is an internal error.
const (
	// DraftChanged rejects review of a stale draft revision.
	DraftChanged Failure = "PUBLICATION_DRAFT_CHANGED"
	// NotFound reports that the addressed resource does not exist.
	NotFound Failure = "NOT_FOUND"
	// Unauthenticated rejects a request without a valid access token.
	Unauthenticated Failure = "AUTH_UNAUTHENTICATED"
	// Forbidden rejects a request the caller may not make.
	Forbidden Failure = "AUTH_FORBIDDEN"
	// RegistrationDisabled rejects a self-registration when only
	// administrators create accounts.
	RegistrationDisabled Failure = "AUTH_REGISTRATION_DISABLED"
	// InvalidCredentials rejects a sign-in with an unknown email or wrong password.
	InvalidCredentials Failure = "AUTH_INVALID_CREDENTIALS"
	// EmailNotVerified rejects a sign-in before the account proved its email
	// address, when verification is required.
	EmailNotVerified Failure = "AUTH_EMAIL_NOT_VERIFIED"
	// AccountDeactivated rejects a sign-in with valid credentials to an
	// account an administrator deactivated.
	AccountDeactivated Failure = "AUTH_ACCOUNT_DEACTIVATED"
	// InvalidRefresh rejects a refresh token that cannot be rotated.
	InvalidRefresh Failure = "AUTH_INVALID_REFRESH_TOKEN"
	// InvalidToken rejects unknown, expired and already used single-use tokens.
	InvalidToken Failure = "AUTH_INVALID_TOKEN"
	// InvalidCurrentPassword rejects a password change whose current password is wrong.
	InvalidCurrentPassword Failure = "AUTH_INVALID_CURRENT_PASSWORD"
	// EmailTaken rejects an email address another account uses.
	EmailTaken Failure = "USER_EMAIL_TAKEN"
	// CannotDeleteSelf stops administrators from deleting their own account.
	CannotDeleteSelf Failure = "USER_CANNOT_DELETE_SELF"
	// CannotDeactivateSelf stops administrators from locking themselves out.
	CannotDeactivateSelf Failure = "USER_CANNOT_DEACTIVATE_SELF"
	// UnknownRole rejects a role assignment naming a role that does not exist.
	UnknownRole Failure = "UNKNOWN_ROLE"
	// RoleNameTaken rejects a role name another role uses.
	RoleNameTaken Failure = "ROLE_NAME_TAKEN"
	// RoleProtected stops renaming or deleting a system role.
	RoleProtected Failure = "ROLE_PROTECTED"
	// AuthProfileNameTaken rejects a name another shared Auth Profile uses, or
	// another personal one of the same user.
	AuthProfileNameTaken Failure = "AUTH_PROFILE_NAME_TAKEN"
	// InvalidEndpoint rejects an Auth Profile base URL that a runner must not
	// call or that carries more than an endpoint.
	InvalidEndpoint Failure = "AUTH_PROFILE_INVALID_ENDPOINT"
	// AuthTokenRequired rejects moving an Auth Profile to another endpoint
	// without entering a token for it.
	AuthTokenRequired Failure = "AUTH_PROFILE_TOKEN_REQUIRED"
	// DefaultModelNotAllowed rejects an Auth Profile whose default model is
	// not one of its allowed models.
	DefaultModelNotAllowed Failure = "AUTH_PROFILE_DEFAULT_MODEL_NOT_ALLOWED"
	// ModelNotAllowed rejects a model the chosen Auth Profile does not offer.
	ModelNotAllowed Failure = "AUTH_PROFILE_MODEL_NOT_ALLOWED"
	// SkillNameTaken rejects a name another Skill of the same user has.
	SkillNameTaken Failure = "SKILL_NAME_TAKEN"
	// InvalidSkillContent rejects a Skill with frontmatter that is malformed
	// or holds fields that are not allowed.
	InvalidSkillContent Failure = "SKILL_CONTENT_INVALID"
	// AgentProfileLimitReached rejects adding more to an Agent Profile than a
	// turn can carry.
	AgentProfileLimitReached Failure = "AGENT_PROFILE_LIMIT_REACHED"
	// MCPServerNameTaken rejects an MCP server name that another server of the
	// same user or of the MCP Catalog has.
	MCPServerNameTaken Failure = "MCP_SERVER_NAME_TAKEN"
	// MCPServerNameReserved rejects the name of a built-in MCP server.
	MCPServerNameReserved Failure = "MCP_SERVER_NAME_RESERVED"
	// InvalidRemoteMCPURL rejects the URL of a Remote MCP server that a runner
	// must not call or that carries more than an address.
	InvalidRemoteMCPURL Failure = "REMOTE_MCP_SERVER_INVALID_URL"
	// InvalidRemoteMCPHeaders rejects headers a Remote MCP server cannot have.
	InvalidRemoteMCPHeaders Failure = "REMOTE_MCP_SERVER_INVALID_HEADERS"
	// RemoteMCPHeadersRequired rejects moving a Remote MCP server to another
	// URL without entering its headers again.
	RemoteMCPHeadersRequired Failure = "REMOTE_MCP_SERVER_HEADERS_REQUIRED"
	// MCPCatalogEntryDisabled rejects opting in to an MCP Catalog entry an
	// administrator disabled.
	MCPCatalogEntryDisabled Failure = "MCP_CATALOG_ENTRY_DISABLED"
	// InvalidMCPParameters rejects a parameter list of an MCP Catalog entry,
	// or the values a user gives for one.
	InvalidMCPParameters Failure = "MCP_PARAMETERS_INVALID"
	// UnknownPermission rejects a grant outside the permission catalog.
	UnknownPermission Failure = "UNKNOWN_PERMISSION"
	// ProjectSlugTaken rejects a slug another Project uses.
	ProjectSlugTaken Failure = "PROJECT_SLUG_TAKEN"
	// ProjectMemberExists rejects inviting a user who already is a member of the
	// Project, as its owner is.
	ProjectMemberExists Failure = "PROJECT_MEMBER_EXISTS"
	// ProjectOwnerNotRemovable stops removing the owner from their Project.
	ProjectOwnerNotRemovable Failure = "PROJECT_OWNER_NOT_REMOVABLE"
	// ProjectRecipientIneligible rejects giving a Project to a user who cannot
	// own it, or transferring it to one who is no member.
	ProjectRecipientIneligible Failure = "PROJECT_RECIPIENT_INELIGIBLE"
	// ProjectHasOwner stops recovering a Project whose owner can still act.
	ProjectHasOwner Failure = "PROJECT_HAS_OWNER"
	// UnknownUser rejects naming a user who does not exist or was deactivated.
	UnknownUser Failure = "UNKNOWN_USER"
	// GitCredentialNameTaken rejects a name another Git Credential uses.
	GitCredentialNameTaken Failure = "GIT_CREDENTIAL_NAME_TAKEN"
	// GitCredentialInUse stops deleting a Git Credential that a Tracked
	// Repository references.
	GitCredentialInUse Failure = "GIT_CREDENTIAL_IN_USE"
	// InvalidGitToken rejects an https token with spaces or control characters.
	InvalidGitToken Failure = "INVALID_GIT_TOKEN"
	// InvalidGitHost rejects an https token without a valid host, or an SSH key
	// with one.
	InvalidGitHost Failure = "INVALID_GIT_HOST"
	// InvalidSSHKey rejects a private key that cannot be read without a
	// passphrase.
	InvalidSSHKey Failure = "INVALID_SSH_KEY"
	// InvalidRemoteURL rejects a remote that is neither https nor SSH, or
	// that carries a password.
	InvalidRemoteURL Failure = "INVALID_REMOTE_URL"
	// UnknownGitCredential rejects a reference to a Git Credential that does
	// not exist.
	UnknownGitCredential Failure = "UNKNOWN_GIT_CREDENTIAL"
	// GitCredentialMismatch rejects a remote whose protocol cannot use the
	// chosen Git Credential, or that needs one.
	GitCredentialMismatch Failure = "GIT_CREDENTIAL_MISMATCH"
	// TrackedRepositoryNameTaken rejects a name another Tracked Repository of
	// the Project uses.
	TrackedRepositoryNameTaken Failure = "TRACKED_REPOSITORY_NAME_TAKEN"
	// TrackedRepositoryNotSynced rejects reading a Tracked Repository before
	// its first successful sync, also after its remote changed.
	TrackedRepositoryNotSynced Failure = "TRACKED_REPOSITORY_NOT_SYNCED"
	// InvalidGitRef rejects a ref that no branch, tag or commit can have, a
	// short SHA of several commits, or two refs for one repository.
	InvalidGitRef Failure = "INVALID_GIT_REF"
	// InvalidGitPath rejects a path that cannot be in a repository.
	InvalidGitPath Failure = "INVALID_GIT_PATH"
	// InvalidGitCursor rejects a page token the history did not issue.
	InvalidGitCursor Failure = "INVALID_GIT_CURSOR"
	// GitRefNotFound reports that no branch, tag or commit has the given name.
	GitRefNotFound Failure = "GIT_REF_NOT_FOUND"
	// GitPathNotFound reports that the commit has nothing at the given path.
	GitPathNotFound Failure = "GIT_PATH_NOT_FOUND"
	// GitPathNotFile rejects reading a directory or submodule as a file.
	GitPathNotFile Failure = "GIT_PATH_NOT_FILE"
	// GitPathNotDirectory rejects listing anything but a directory.
	GitPathNotDirectory Failure = "GIT_PATH_NOT_DIRECTORY"
	// GitReadTimedOut reports that a repository is too large to answer within
	// the request timeout.
	GitReadTimedOut Failure = "GIT_READ_TIMED_OUT"
	// TargetEnvironmentNameTaken rejects a name another Target Environment of
	// the Project uses.
	TargetEnvironmentNameTaken Failure = "TARGET_ENVIRONMENT_NAME_TAKEN"
	// InvalidTestTarget rejects a base URL of a Target Environment that a
	// runner must not call or that carries more than an address.
	InvalidTestTarget Failure = "TARGET_ENVIRONMENT_INVALID_URL"
	// InvalidBranch rejects a branch name that Git does not allow.
	InvalidBranch Failure = "INVALID_BRANCH"
	// RefsUnresolved reports that a Tracked Repository has no commit for the
	// ref a run needs. The error is an *UnresolvedRefsError.
	RefsUnresolved Failure = "REPOSITORY_REFS_UNRESOLVED"
	// EnvironmentSecretKeyTaken rejects a key another Environment Secret of
	// the Target Environment has.
	EnvironmentSecretKeyTaken Failure = "ENVIRONMENT_SECRET_KEY_TAKEN"
	// EnvironmentSecretKeyReserved rejects a key that would configure the
	// test process.
	EnvironmentSecretKeyReserved Failure = "ENVIRONMENT_SECRET_KEY_RESERVED"
	// UnexpectedGitUsername rejects a user name on an SSH key.
	UnexpectedGitUsername Failure = "UNEXPECTED_GIT_USERNAME"
	// InvalidAssetPath rejects a path no QA Asset can have.
	InvalidAssetPath Failure = "INVALID_QA_ASSET_PATH"
	// AssetChanged rejects an edit of a QA Asset file that was changed or
	// deleted since the version the edit started from.
	AssetChanged Failure = "QA_ASSET_CHANGED"
	// AssetPathTaken rejects a new QA Asset file whose path is a file or
	// folder, or lies below a file.
	AssetPathTaken Failure = "QA_ASSET_PATH_TAKEN"
	// AssetRevertConflict stops reverting a commit whose changes were changed
	// again since.
	AssetRevertConflict Failure = "QA_ASSET_REVERT_CONFLICT"
	// AssetNothingToRevert stops reverting a commit of which nothing is left.
	AssetNothingToRevert Failure = "QA_ASSET_NOTHING_TO_REVERT"
	// AssetLimitReached rejects a change that gives a Project too many QA
	// Asset files, or that is too large for one commit.
	AssetLimitReached Failure = "QA_ASSET_LIMIT_REACHED"
	// TestRunFinished stops cancelling a Test Run that has ended.
	TestRunFinished Failure = "TEST_RUN_FINISHED"
	// InvalidTestRun rejects a value that does not go with the mode of a Test
	// Run.
	InvalidTestRun Failure = "INVALID_TEST_RUN"
	// RunPresetNameTaken rejects a name another Run Preset of the Project has.
	RunPresetNameTaken Failure = "RUN_PRESET_NAME_TAKEN"
	// RunPresetLimitReached rejects one more Run Preset in a Project.
	RunPresetLimitReached Failure = "RUN_PRESET_LIMIT_REACHED"
	// RunPresetEnvironmentMissing stops launching a Run Preset whose Target
	// Environment was deleted.
	RunPresetEnvironmentMissing Failure = "RUN_PRESET_ENVIRONMENT_MISSING"
	// RunPresetAuthStateMissing stops launching a Run Preset whose Browser Auth
	// State was deleted: its Test Runs would be signed out.
	RunPresetAuthStateMissing Failure = "RUN_PRESET_AUTH_STATE_MISSING"
	// InvalidRunPreset rejects a value of a Run Preset.
	InvalidRunPreset Failure = "INVALID_RUN_PRESET"
	// RunPresetInUse stops deleting a Run Preset that has Scheduled Runs.
	RunPresetInUse Failure = "RUN_PRESET_IN_USE"
	// ReportScheduleExists rejects a second report schedule of a review with the
	// same template.
	ReportScheduleExists Failure = "REPORT_SCHEDULE_EXISTS"
	// ReportOccurrencePrepared says that a due time has its draft already. No
	// request can cause it.
	ReportOccurrencePrepared Failure = "REPORT_OCCURRENCE_PREPARED"
	// ScheduledRunNameTaken rejects a name another Scheduled Run of the Project
	// has.
	ScheduledRunNameTaken Failure = "SCHEDULED_RUN_NAME_TAKEN"
	// ScheduledRunLimitReached rejects one more Scheduled Run in a Project.
	ScheduledRunLimitReached Failure = "SCHEDULED_RUN_LIMIT_REACHED"
	// InvalidScheduledRun rejects a value of a Scheduled Run or its webhook.
	InvalidScheduledRun Failure = "INVALID_SCHEDULED_RUN"
	// TestRunHasNoPreview rejects watching a Test Run whose browser, if any,
	// has no screen.
	TestRunHasNoPreview Failure = "TEST_RUN_HAS_NO_PREVIEW"
	// TestRunNotLive rejects taking control of a browser that is not there yet
	// or no longer, or reading its session.
	TestRunNotLive Failure = "TEST_RUN_NOT_LIVE"
	// TakeoverHeld rejects a second controller of a live browser. The error is a
	// *TakeoverHeldError.
	TakeoverHeld Failure = "TAKEOVER_HELD"
	// TakeoverLost tells somebody that they no longer control the browser.
	TakeoverLost Failure = "TAKEOVER_LOST"
	// BrowserNotOpen reports that a live run has no page open whose session could
	// be saved.
	BrowserNotOpen Failure = "BROWSER_NOT_OPEN"
	// BrowserAuthStateTooLarge rejects a browser session with more cookies and
	// storage than a Browser Auth State can hold.
	BrowserAuthStateTooLarge Failure = "BROWSER_AUTH_STATE_TOO_LARGE"
	// BrowserAuthStateEmpty rejects saving a browser session without any cookie
	// or storage: nobody has signed in.
	BrowserAuthStateEmpty Failure = "BROWSER_AUTH_STATE_EMPTY"
	// BrowserAuthStateLabelTaken rejects a label that another Browser Auth State
	// of the Target Environment has, unless that is to be replaced.
	BrowserAuthStateLabelTaken Failure = "BROWSER_AUTH_STATE_LABEL_TAKEN"
	// UnknownBrowserAuthState rejects launching a Test Run with a Browser Auth
	// State that its Target Environment does not have.
	UnknownBrowserAuthState Failure = "UNKNOWN_BROWSER_AUTH_STATE"
	// WebSocketRequired rejects another request where a viewer has to open a
	// WebSocket.
	WebSocketRequired Failure = "WEBSOCKET_REQUIRED"
	// ChatThreadBusy rejects a turn, or the deletion of a Chat Thread, while
	// another turn is active. The error is a *ChatThreadBusyError.
	ChatThreadBusy Failure = "CHAT_THREAD_BUSY"
	// ChatThreadIdle rejects cancelling a turn that is not active.
	ChatThreadIdle Failure = "CHAT_THREAD_IDLE"
	// InvalidChatRequest rejects a value of a Chat Thread or prompt.
	InvalidChatRequest Failure = "INVALID_CHAT_REQUEST"
	// InvalidQAFinding rejects a value of a QA Finding.
	InvalidQAFinding Failure = "INVALID_QA_FINDING"
	// QAFindingLimitReached stops the agent from drafting more QA Findings in
	// one turn.
	QAFindingLimitReached Failure = "QA_FINDING_LIMIT_REACHED"
	// InvalidBusinessRequirement rejects a value of a Business Area or Business
	// Requirement.
	InvalidBusinessRequirement Failure = "INVALID_BUSINESS_REQUIREMENT"
	// BusinessAreaNameTaken rejects a name another Business Area of the Project
	// has.
	BusinessAreaNameTaken Failure = "BUSINESS_AREA_NAME_TAKEN"
	// RequirementReferenceTaken rejects a Requirement Reference that the
	// Project already has.
	RequirementReferenceTaken Failure = "REQUIREMENT_REFERENCE_TAKEN"
	// InvalidAcceptanceReview rejects a value of an Acceptance Review.
	InvalidAcceptanceReview Failure = "INVALID_ACCEPTANCE_REVIEW"
	// AcceptanceReviewChanged rejects a change that starts from an outdated
	// draft.
	AcceptanceReviewChanged Failure = "ACCEPTANCE_REVIEW_CHANGED"
	// AcceptanceReviewConfirmed stops editing an Agreed Scope as a draft.
	AcceptanceReviewConfirmed Failure = "ACCEPTANCE_REVIEW_CONFIRMED"
	// AcceptanceReviewNotConfirmed stops changing a scope that is not agreed
	// yet.
	AcceptanceReviewNotConfirmed Failure = "ACCEPTANCE_REVIEW_NOT_CONFIRMED"
	// AcceptanceReviewCompleted stops any change to a completed review.
	AcceptanceReviewCompleted Failure = "ACCEPTANCE_REVIEW_COMPLETED"
	// AcceptanceReviewNotCompleted stops following up on a review that is not
	// completed.
	AcceptanceReviewNotCompleted Failure = "ACCEPTANCE_REVIEW_NOT_COMPLETED"
	// InvalidAcceptanceReport rejects a value of a report draft.
	InvalidAcceptanceReport Failure = "INVALID_ACCEPTANCE_REPORT"
	// AcceptanceReportChanged rejects an edit that starts from an outdated
	// report draft.
	AcceptanceReportChanged Failure = "ACCEPTANCE_REPORT_CHANGED"
	// AcceptanceReportIssued rejects an edition with the content of the latest
	// one.
	AcceptanceReportIssued Failure = "ACCEPTANCE_REPORT_ISSUED"
	// InvalidAcceptanceImport rejects a value of a proposed or selected
	// suggestion.
	InvalidAcceptanceImport Failure = "INVALID_ACCEPTANCE_IMPORT"
	// AcceptanceImportChanged rejects a decision on a suggestion that is decided
	// already, or one that lost against a simultaneous decision.
	AcceptanceImportChanged Failure = "ACCEPTANCE_IMPORT_CHANGED"
	// AcceptanceImportFull stops the agent from proposing more in one turn.
	AcceptanceImportFull Failure = "ACCEPTANCE_IMPORT_FULL"
	// InvalidAcceptanceDecision rejects a value of a responsibility or
	// Acceptance Decision.
	InvalidAcceptanceDecision Failure = "INVALID_ACCEPTANCE_DECISION"
	// ResponsibilityAssigned rejects assigning a responsibility twice.
	ResponsibilityAssigned Failure = "RESPONSIBILITY_ASSIGNED"
	// DecisionOutdated rejects a decision on an agreement that is not current.
	DecisionOutdated Failure = "ACCEPTANCE_DECISION_OUTDATED"
	// InvalidScopeChange rejects a value of a Scope Change.
	InvalidScopeChange Failure = "INVALID_SCOPE_CHANGE"
	// ScopeChangeDecided rejects a decision on, or replacement of, a Scope
	// Change that is no longer pending.
	ScopeChangeDecided Failure = "SCOPE_CHANGE_DECIDED"
	// ScopeChangeOutdated rejects a change that starts from an agreement that
	// is no longer current.
	ScopeChangeOutdated Failure = "SCOPE_CHANGE_OUTDATED"
	// InvalidVerification rejects a value of a delivery update or Verification
	// Attempt.
	InvalidVerification Failure = "INVALID_VERIFICATION"
	// VerificationOutdated rejects a record or confirmation made against a
	// superseded agreement.
	VerificationOutdated Failure = "VERIFICATION_OUTDATED"
	// VerificationConfirmed rejects a second confirmation of an attempt.
	VerificationConfirmed Failure = "VERIFICATION_CONFIRMED"
	// VerificationRejected rejects the confirmation or second rejection of a
	// rejected attempt.
	VerificationRejected Failure = "VERIFICATION_REJECTED"
	// InvalidDeliveryPlan rejects a target date or Planned Checkpoint.
	InvalidDeliveryPlan Failure = "INVALID_DELIVERY_PLAN"
	// DeliveryPlanChanged rejects a plan that replaces one that is not current.
	DeliveryPlanChanged Failure = "DELIVERY_PLAN_CHANGED"
	// InvalidCoverage rejects a value of an acceptance selection or coverage.
	InvalidCoverage Failure = "INVALID_COVERAGE"
	// CoverageOutdated rejects confirming coverage of wording that is not
	// agreed now, or a proposal that was replaced.
	CoverageOutdated Failure = "COVERAGE_OUTDATED"
	// InvalidCheckRule rejects a value of a rule for automatic checks.
	InvalidCheckRule Failure = "INVALID_CHECK_RULE"
	// InvalidUsagePeriod rejects a time that no turn can have ended at.
	InvalidUsagePeriod Failure = "INVALID_USAGE_PERIOD"
	// RateLimited rejects a request over its throttle limit.
	RateLimited Failure = "RATE_LIMITED"
	// Unavailable reports that a dependency the operation needs is down.
	Unavailable Failure = "SERVICE_UNAVAILABLE"
)
