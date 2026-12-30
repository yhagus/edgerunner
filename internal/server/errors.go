package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"

	"edgerunner/internal/biz"
)

type problem struct {
	Details []detail `json:"details,omitempty"`
	Status  int      `json:"statusCode"`
	Code    string   `json:"errorCode"`
	Message string   `json:"message"`
}

func describe(err error) problem {
	if errors.Is(err, biz.UnknownRole) {
		err = violations{"roleIds": {"Unknown role"}}
	}
	if errors.Is(err, biz.UnknownPermission) {
		err = violations{"permissions": {"Unknown permission"}}
	}
	if errors.Is(err, biz.UnknownUser) {
		err = violations{"userId": {"No active user has this ID"}}
	}
	if errors.Is(err, biz.InvalidEndpoint) {
		err = violations{"baseUrl": {biz.EndpointRules}}
	}
	if errors.Is(err, biz.AuthTokenRequired) {
		err = violations{"authToken": {"Enter the token again to change the base URL"}}
	}
	if errors.Is(err, biz.DefaultModelNotAllowed) {
		err = violations{"defaultModel": {"Must be one of the allowed models"}}
	}
	if invalid, ok := errors.AsType[*biz.InvalidField](err); ok {
		err = violations{invalid.Field: {invalid.Reason}}
	}
	var fields violations
	if errors.As(err, &fields) {
		return problem{fields.details(), 400, "VALIDATION_FAILED", fields.Error()}
	}
	var failure biz.Failure
	errors.As(err, &failure)
	p := problem{Code: string(failure)}
	switch failure {
	case badRequest, biz.InvalidToken, biz.InvalidCurrentPassword, biz.ModelNotAllowed, biz.GitPathNotFile, biz.GitPathNotDirectory,
		biz.WebSocketRequired:
		p.Status, p.Message = 400, "Bad request"
	case biz.Unauthenticated, biz.InvalidCredentials, biz.InvalidRefresh:
		p.Status, p.Message = 401, "Unauthorized"
	case biz.Forbidden, biz.EmailNotVerified, biz.RegistrationDisabled, biz.AccountDeactivated:
		p.Status, p.Message = 403, "Forbidden"
	case biz.NotFound, biz.GitRefNotFound, biz.GitPathNotFound:
		p.Status, p.Message = 404, "Not found"
	case biz.EmailTaken, biz.RoleNameTaken, biz.CannotDeleteSelf, biz.CannotDeactivateSelf, biz.RoleProtected,
		biz.AuthProfileNameTaken, biz.MCPServerNameTaken, biz.SkillNameTaken, biz.AgentProfileLimitReached, biz.MCPCatalogEntryDisabled,
		biz.ProjectSlugTaken, biz.ProjectMemberExists, biz.ProjectOwnerNotRemovable, biz.ProjectRecipientIneligible, biz.ProjectHasOwner,
		biz.GitCredentialNameTaken, biz.GitCredentialInUse, biz.TrackedRepositoryNameTaken,
		biz.TargetEnvironmentNameTaken, biz.RefsUnresolved, biz.EnvironmentSecretKeyTaken,
		biz.TrackedRepositoryNotSynced, biz.TestRunFinished, biz.TestRunHasNoPreview,
		biz.DraftChanged, biz.AssetChanged, biz.AssetPathTaken, biz.AssetLimitReached, biz.AssetRevertConflict, biz.AssetNothingToRevert,
		biz.RunPresetNameTaken, biz.RunPresetLimitReached, biz.RunPresetEnvironmentMissing, biz.RunPresetAuthStateMissing, biz.RunPresetInUse,
		biz.ScheduledRunNameTaken, biz.ScheduledRunLimitReached, biz.ReportScheduleExists,
		biz.BusinessAreaNameTaken, biz.RequirementReferenceTaken,
		biz.AcceptanceReviewChanged, biz.AcceptanceReviewConfirmed,
		biz.AcceptanceReviewNotConfirmed, biz.AcceptanceReviewCompleted, biz.AcceptanceReviewNotCompleted, biz.ScopeChangeDecided, biz.ScopeChangeOutdated,
		biz.VerificationOutdated, biz.VerificationConfirmed, biz.VerificationRejected, biz.DeliveryPlanChanged,
		biz.AcceptanceReportChanged, biz.AcceptanceReportIssued, biz.AcceptanceImportChanged, biz.ResponsibilityAssigned, biz.DecisionOutdated, biz.CoverageOutdated,
		biz.ChatThreadBusy, biz.ChatThreadIdle,
		biz.TestRunNotLive, biz.TakeoverHeld, biz.TakeoverLost, biz.BrowserNotOpen,
		biz.BrowserAuthStateLabelTaken, biz.BrowserAuthStateEmpty, biz.BrowserAuthStateTooLarge:
		p.Status, p.Message = 409, "Conflict"
	case requestTooLarge:
		p.Status, p.Message = 413, "Request too large"
	case biz.RateLimited:
		p.Status, p.Message = 429, "Too many requests"
	case biz.Unavailable, biz.GitReadTimedOut:
		p.Status, p.Message = 503, "Service unavailable"
	default:
		p.Status, p.Code, p.Message = 500, "INTERNAL_ERROR", "Internal server error"
	}
	if conflicts, ok := errors.AsType[*biz.AssetConflicts](err); ok {
		for _, path := range conflicts.Paths {
			p.Details = append(p.Details, detail{path, []string{"Changed again by a later commit"}})
		}
	}
	if unresolved, ok := errors.AsType[*biz.UnresolvedRefsError](err); ok {
		reasons := unresolved.Reasons()
		for _, name := range slices.Sorted(maps.Keys(reasons)) {
			p.Details = append(p.Details, detail{name, []string{reasons[name]}})
		}
	}
	if busy, ok := errors.AsType[*biz.ChatThreadBusyError](err); ok {
		p.Details = append(p.Details, detail{"activeTurn", []string{busy.Reason()}})
	}
	if held, ok := errors.AsType[*biz.TakeoverHeldError](err); ok {
		p.Details = append(p.Details, detail{"holder", []string{held.Reason()}})
	}
	return p
}

// respond describes err for a response and logs an internal error, the one
// kind whose cause the response hides, so operators can find it by the
// request's correlation fields.
func respond(ctx context.Context, err error) problem {
	p := describe(err)
	if p.Status == http.StatusInternalServerError {
		slog.ErrorContext(ctx, "internal error", "error", err)
	}
	return p
}

func encodeError(w http.ResponseWriter, r *http.Request, err error) {
	p := respond(r.Context(), err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p) // the status is sent; the client went away
}
