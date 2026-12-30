package biz

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
)

// AuditAction names an audited security operation.
type AuditAction string

// Audited operations.
const (
	AuditLogin                AuditAction = "auth.login"
	AuditRefresh              AuditAction = "auth.refresh"
	AuditRefreshReuse         AuditAction = "auth.refresh_reuse"
	AuditAccessDenied         AuditAction = "auth.access_denied"
	AuditSessionRevoke        AuditAction = "session.revoke"
	AuditSessionRevokeOthers  AuditAction = "session.revoke_others"
	AuditPasswordChange       AuditAction = "password.change"
	AuditPasswordResetRequest AuditAction = "password.reset_request"
	AuditPasswordReset        AuditAction = "password.reset"
	AuditRoleCreate           AuditAction = "role.create"
	AuditRoleUpdate           AuditAction = "role.update"
	AuditRoleDelete           AuditAction = "role.delete"
	AuditUserCreate           AuditAction = "user.create"
	AuditUserUpdate           AuditAction = "user.update"
	AuditUserDeactivate       AuditAction = "user.deactivate"
	AuditUserReactivate       AuditAction = "user.reactivate"
	AuditUserDelete           AuditAction = "user.delete"
	AuditAuthProfileCreate    AuditAction = "auth_profile.create"
	AuditAuthProfileUpdate    AuditAction = "auth_profile.update"
	AuditAuthProfileDelete    AuditAction = "auth_profile.delete"
	AuditMCPCatalogCreate     AuditAction = "mcp_catalog_entry.create"
	AuditMCPCatalogUpdate     AuditAction = "mcp_catalog_entry.update"
	AuditMCPCatalogDelete     AuditAction = "mcp_catalog_entry.delete"
	AuditAgentProfileUpdate   AuditAction = "agent_profile.update"
	AuditSkillCreate          AuditAction = "skill.create"
	AuditSkillUpdate          AuditAction = "skill.update"
	AuditSkillDelete          AuditAction = "skill.delete"
	AuditRemoteServerCreate   AuditAction = "remote_mcp_server.create"
	AuditRemoteServerUpdate   AuditAction = "remote_mcp_server.update"
	AuditRemoteServerDelete   AuditAction = "remote_mcp_server.delete"
	AuditMCPSelectionUpdate   AuditAction = "mcp_selection.update"
	AuditMCPSelectionDelete   AuditAction = "mcp_selection.delete"
	AuditProjectCreate        AuditAction = "project.create"
	AuditProjectUpdate        AuditAction = "project.update"
	AuditProjectDelete        AuditAction = "project.delete"
	AuditProjectTransfer      AuditAction = "project.transfer"
	AuditProjectRecover       AuditAction = "project.recover"
	AuditProjectMemberInvite  AuditAction = "project_member.invite"
	AuditProjectMemberRevoke  AuditAction = "project_member.revoke"
	AuditGitCredentialCreate  AuditAction = "git_credential.create"
	AuditGitCredentialUpdate  AuditAction = "git_credential.update"
	AuditGitCredentialDelete  AuditAction = "git_credential.delete"

	AuditTrackedRepositoryCreate AuditAction = "tracked_repository.create"
	AuditTrackedRepositoryUpdate AuditAction = "tracked_repository.update"
	AuditTrackedRepositoryDelete AuditAction = "tracked_repository.delete"
	AuditTrackedRepositorySync   AuditAction = "tracked_repository.sync"

	AuditAssetCreate AuditAction = "qa_asset.create"
	AuditAssetUpdate AuditAction = "qa_asset.update"
	AuditAssetDelete AuditAction = "qa_asset.delete"
	AuditAssetRevert AuditAction = "qa_asset.revert"

	AuditTargetEnvironmentCreate AuditAction = "target_environment.create"
	AuditTargetEnvironmentUpdate AuditAction = "target_environment.update"
	AuditTargetEnvironmentDelete AuditAction = "target_environment.delete"
	AuditBranchMappingSet        AuditAction = "branch_mapping.set"
	AuditBranchMappingDelete     AuditAction = "branch_mapping.delete"
	AuditEnvironmentSecretCreate AuditAction = "environment_secret.create"
	AuditEnvironmentSecretRotate AuditAction = "environment_secret.rotate"
	AuditEnvironmentSecretDelete AuditAction = "environment_secret.delete"

	AuditShareLinkRevoke         AuditAction = "share_link.revoke"
	AuditShareLinkCreate         AuditAction = "share_link.create"
	AuditShareLinkPublish        AuditAction = "share_link.publish"
	AuditShareLinkExpiryChange   AuditAction = "share_link.expiry_change"
	AuditShareLinkPasswordChange AuditAction = "share_link.password_change"

	AuditTestRunCreate AuditAction = "test_run.create"
	AuditTestRunCancel AuditAction = "test_run.cancel"

	AuditTakeoverClaim   AuditAction = "interactive_takeover.claim"
	AuditTakeoverRelease AuditAction = "interactive_takeover.release"

	AuditBrowserAuthStateSave   AuditAction = "browser_auth_state.save"
	AuditBrowserAuthStateDelete AuditAction = "browser_auth_state.delete"

	AuditRunPresetCreate AuditAction = "run_preset.create"
	AuditRunPresetUpdate AuditAction = "run_preset.update"
	AuditRunPresetDelete AuditAction = "run_preset.delete"

	AuditScheduledRunCreate AuditAction = "scheduled_run.create"
	AuditScheduledRunUpdate AuditAction = "scheduled_run.update"
	AuditScheduledRunDelete AuditAction = "scheduled_run.delete"
	AuditWebhookSet         AuditAction = "scheduled_run.webhook_set"
	AuditWebhookDelete      AuditAction = "scheduled_run.webhook_delete"

	AuditQAFindingCreate AuditAction = "qa_finding.create"
	AuditQAFindingUpdate AuditAction = "qa_finding.update"
	AuditQAFindingDelete AuditAction = "qa_finding.delete"

	AuditBusinessAreaCreate        AuditAction = "business_area.create"
	AuditBusinessAreaUpdate        AuditAction = "business_area.update"
	AuditBusinessRequirementCreate AuditAction = "business_requirement.create"
	AuditBusinessRequirementUpdate AuditAction = "business_requirement.update"

	AuditResponsibilityAssign     AuditAction = "responsibility.assign"
	AuditResponsibilityRevoke     AuditAction = "responsibility.revoke"
	AuditDecisionRecord           AuditAction = "acceptance_decision.record"
	AuditReportScheduleCreate     AuditAction = "report_schedule.create"
	AuditReportScheduleUpdate     AuditAction = "report_schedule.update"
	AuditReportScheduleDelete     AuditAction = "report_schedule.delete"
	AuditAcceptanceReportPrepare  AuditAction = "acceptance_report.prepare"
	AuditAcceptanceReportUpdate   AuditAction = "acceptance_report.update"
	AuditAcceptanceReportSuggest  AuditAction = "acceptance_report.suggest"
	AuditAcceptanceReportIssue    AuditAction = "acceptance_report.issue"
	AuditAcceptanceImportPropose  AuditAction = "acceptance_import.propose"
	AuditAcceptanceImportApply    AuditAction = "acceptance_import.apply"
	AuditAcceptanceImportReject   AuditAction = "acceptance_import.reject"
	AuditAcceptanceFocusSet       AuditAction = "acceptance_focus.set"
	AuditAcceptanceFocusClear     AuditAction = "acceptance_focus.clear"
	AuditCoveragePropose          AuditAction = "acceptance_coverage.propose"
	AuditCoverageConfirm          AuditAction = "acceptance_coverage.confirm"
	AuditCoverageDismiss          AuditAction = "acceptance_coverage.dismiss"
	AuditAcceptanceReviewCreate   AuditAction = "acceptance_review.create"
	AuditAcceptanceReviewUpdate   AuditAction = "acceptance_review.update"
	AuditAcceptanceReviewConfirm  AuditAction = "acceptance_review.confirm"
	AuditAcceptanceReviewComplete AuditAction = "acceptance_review.complete"

	AuditScopeChangePropose AuditAction = "scope_change.propose"
	AuditScopeChangeDecide  AuditAction = "scope_change.decide"

	AuditDeliveryRecord        AuditAction = "delivery.record"
	AuditVerificationRecord    AuditAction = "verification.record"
	AuditVerificationConfirm   AuditAction = "verification.confirm"
	AuditVerificationReconfirm AuditAction = "verification.reconfirm"
	AuditVerificationReject    AuditAction = "verification.reject"
	AuditVerificationPropose   AuditAction = "verification.propose"
	AuditReverificationRequire AuditAction = "verification.require_reverification"
	AuditReadinessRecommend    AuditAction = "readiness.recommend"
	AuditDeliveryPlanRecord    AuditAction = "delivery_plan.record"
	AuditChangeImpactRecord    AuditAction = "change_impact.record"
	AuditCheckRuleCreate       AuditAction = "check_rule.create"
	AuditCheckRuleRevoke       AuditAction = "check_rule.revoke"
	AuditAutomaticCheckStart   AuditAction = "automatic_check.start"

	AuditChatThreadCreate AuditAction = "chat_thread.create"
	AuditChatThreadUpdate AuditAction = "chat_thread.update"
	AuditChatThreadDelete AuditAction = "chat_thread.delete"
	AuditChatTurnSend     AuditAction = "chat_turn.send"
	AuditChatTurnCancel   AuditAction = "chat_turn.cancel"

	AuditRunnerSettingsUpdate AuditAction = "runner_settings.update"
)

// AuditOutcome says whether an audited operation succeeded.
type AuditOutcome string

const (
	AuditSuccess AuditOutcome = "success"
	AuditFailure AuditOutcome = "failure"
)

// Kinds of audit event targets.
const (
	TargetUser        = "user"
	TargetRole        = "role"
	TargetSession     = "session"
	TargetAuthProfile = "auth_profile"
	// TargetMCPCatalog is also the target of a user's selection of the entry.
	TargetMCPCatalog   = "mcp_catalog_entry"
	TargetAgentProfile = "agent_profile"
	TargetSkill        = "skill"
	TargetRemoteServer = "remote_mcp_server"
	TargetProject      = "project"

	TargetGitCredential     = "git_credential"
	TargetTrackedRepository = "tracked_repository"
	// TargetTargetEnvironment is also the target of changes to the Branch
	// Mappings and Environment Secrets of the environment.
	TargetTargetEnvironment = "target_environment"
	// TargetChatThread is also the target of operations on its turns.
	TargetChatThread = "chat_thread"

	TargetTestRun   = "test_run"
	TargetRunPreset = "run_preset"
	// TargetScheduledRun is also the target of changes to its webhook.
	TargetScheduledRun = "scheduled_run"

	TargetQAFinding = "qa_finding"

	TargetBusinessArea        = "business_area"
	TargetBusinessRequirement = "business_requirement"
	TargetResponsibility      = "responsibility"
	TargetAcceptanceDecision  = "acceptance_decision"
	TargetAcceptanceImport    = "acceptance_import"
	TargetAcceptanceReport    = "acceptance_report"
	TargetReportSchedule      = "report_schedule"
	TargetAcceptanceReview    = "acceptance_review"
	TargetScopeChange         = "scope_change"
	TargetDeliveryUpdate      = "delivery_update"
	TargetVerificationAttempt = "verification_attempt"
	TargetReverification      = "reverification"
	// TargetReadinessRecommendation is a QA Business Readiness recommendation.
	TargetReadinessRecommendation = "readiness_recommendation"
	TargetDeliveryPlan            = "delivery_plan"

	// TargetRunnerSettings has no ID: there is one set of them.
	TargetRunnerSettings = "runner_settings"
)

// AuditContext is who made a request and how to find it in other telemetry.
// Every field may be empty.
type AuditContext struct {
	ActorID, SessionID, IP, RequestID, TraceID string
}

// AuditEvent records one security operation. It never holds credentials,
// raw tokens or links: Details carry only values such as permission names,
// role IDs, field names and counts.
type AuditEvent struct {
	ID         string
	OccurredAt time.Time
	Action     AuditAction
	Outcome    AuditOutcome
	// Reason is the failure code of a failed operation.
	Reason string
	AuditContext
	TargetType, TargetID string
	Details              map[string]any
}

// patchField is a field a patch may set, by its name in the audit trail.
type patchField struct {
	name string
	set  bool
}

// setFields names the fields a patch sets, for the audit trail.
func setFields(fields ...patchField) []string {
	names := []string{}
	for _, f := range fields {
		if f.set {
			names = append(names, f.name)
		}
	}
	return names
}

// AuditRepo keeps audit events for investigation.
type AuditRepo interface {
	AppendAudit(ctx context.Context, e AuditEvent) error
}

// auditWriteTimeout bounds the store write that follows an audited operation.
const auditWriteTimeout = 5 * time.Second

// projectEvent starts the audit event of an operation on something in a
// Project. Prompts, titles and other texts of users stay out of its details,
// and so does a URL that is not validated: it may contain credentials.
func projectEvent(action AuditAction, targetType, projectID, id string) AuditEvent {
	return AuditEvent{Action: action, TargetType: targetType, TargetID: id, Details: map[string]any{"project_id": projectID}}
}

// Auditor logs and stores audit events. A nil *Auditor records nothing.
type Auditor struct {
	Repo AuditRepo
	// Logger receives every event; nil means slog.Default().
	Logger *slog.Logger
	// Context reads the actor and request correlation of a request context.
	// It may be nil.
	Context func(context.Context) AuditContext
}

// Result records e with the outcome of err: success when err is nil,
// otherwise failure with err's failure code. Fields of e's AuditContext that
// are empty are filled from the request. Recording never fails the
// operation: a store error is logged.
func (a *Auditor) Result(ctx context.Context, e AuditEvent, err error) {
	if a == nil {
		return
	}
	e.Outcome = AuditSuccess
	if err != nil {
		e.Outcome, e.Reason = AuditFailure, failureCode(err)
	}
	a.record(ctx, e)
}

func (a *Auditor) record(ctx context.Context, e AuditEvent) {
	logger := a.Logger
	if logger == nil {
		logger = slog.Default()
	}
	id, err := uuid.NewV7()
	if err != nil {
		logger.ErrorContext(ctx, "audit event lost", "action", string(e.Action), "error", err)
		return
	}
	e.ID, e.OccurredAt = id.String(), time.Now().UTC()
	if a.Context != nil {
		e.AuditContext = fill(e.AuditContext, a.Context(ctx))
	}
	logger.LogAttrs(ctx, slog.LevelInfo, "audit", auditAttrs(e)...)
	if a.Repo == nil {
		return
	}
	// Store the event even when the client has gone away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditWriteTimeout)
	defer cancel()
	if err := a.Repo.AppendAudit(ctx, e); err != nil {
		logger.ErrorContext(ctx, "audit event not stored", "audit_id", e.ID, "action", string(e.Action), "error", err)
	}
}

// fill returns own with its empty fields taken from request.
func fill(own, request AuditContext) AuditContext {
	pick := func(a, b string) string {
		if a != "" {
			return a
		}
		return b
	}
	return AuditContext{
		ActorID:   pick(own.ActorID, request.ActorID),
		SessionID: pick(own.SessionID, request.SessionID),
		IP:        pick(own.IP, request.IP),
		RequestID: pick(own.RequestID, request.RequestID),
		TraceID:   pick(own.TraceID, request.TraceID),
	}
}

// failureCode returns err's application failure code, hiding other errors'
// text, which may carry data.
func failureCode(err error) string {
	if f, ok := errors.AsType[Failure](err); ok {
		return string(f)
	}
	return "INTERNAL"
}

// auditAttrs lists e's non-empty fields as log attributes, leaving the
// request and trace IDs to the logger, which adds them from the context.
// Details form a group so the logger's redaction also applies to their keys.
func auditAttrs(e AuditEvent) []slog.Attr {
	attrs := []slog.Attr{slog.String("audit_id", e.ID), slog.String("action", string(e.Action)), slog.String("outcome", string(e.Outcome))}
	for _, f := range []struct{ key, value string }{
		{"reason", e.Reason}, {"actor_id", e.ActorID}, {"session_id", e.SessionID},
		{"target_type", e.TargetType}, {"target_id", e.TargetID}, {"ip", e.IP},
	} {
		if f.value != "" {
			attrs = append(attrs, slog.String(f.key, f.value))
		}
	}
	if len(e.Details) > 0 {
		var details []any
		for _, k := range slices.Sorted(maps.Keys(e.Details)) {
			details = append(details, slog.Any(k, e.Details[k]))
		}
		attrs = append(attrs, slog.Group("details", details...))
	}
	return attrs
}
