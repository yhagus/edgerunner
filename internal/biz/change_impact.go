package biz

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// maxImpactRepositories, maxImpacts and maxImpactFiles bound what one
// assessment records.
const (
	maxImpactRepositories = 10
	maxImpacts            = 50
	maxImpactFiles        = 50
)

// ChangeImpact is the agent's suggestion that repository changes may affect one
// wording of a criterion. Only the user who sent its prompt sees it, and it
// changes no result.
type ChangeImpact struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID string
	WordingRevision                                     int
	Reason                                              string
	Changes                                             []RepositoryChange
	ProposedBy                                          UserRef
	ProposedAt                                          time.Time
}

// RepositoryChange names the files that differ between two commits of a Tracked
// Repository. Neither commit is known to be deployed.
type RepositoryChange struct {
	RepositoryID, RepositoryName, BaseCommit, HeadCommit string
	Files                                                []string
}

// CheckRule authorizes its creator to have the Test Specs that cover its
// criteria run in a Target Environment without asking each time.
type CheckRule struct {
	ID, ProjectID, ReviewID string
	// EnvironmentID is empty after the Target Environment was deleted.
	EnvironmentID, EnvironmentName string
	// Criteria are the authorized wordings. Another wording is not covered.
	Criteria  []AuthorizedCheck
	CreatedBy UserRef
	CreatedAt time.Time
	// Revocation is nil while the rule is active.
	Revocation *Confirmation
	// Checks are what the rule started, oldest first.
	Checks []AutomaticCheck
}

// AutomaticCheck is one Test Run that a rule started. ID is that of the run.
type AutomaticCheck struct {
	ID, ProjectID, ReviewID, RuleID string
	CriterionIDs                    []string
	CreatedAt                       time.Time
}

// ExclusionReason says why a criterion was not checked automatically.
type ExclusionReason string

const (
	// ExcludedNotAuthorized means no rule of the user names the criterion.
	ExcludedNotAuthorized ExclusionReason = "NOT_AUTHORIZED"
	ExcludedRevoked       ExclusionReason = "REVOKED"
	// ExcludedReworded means a rule names an earlier wording only.
	ExcludedReworded  ExclusionReason = "REWORDED"
	ExcludedForbidden ExclusionReason = "FORBIDDEN"
	// ExcludedNotCovered means no confirmed coverage names a Test Spec that exists.
	ExcludedNotCovered ExclusionReason = "NOT_COVERED"
	// ExcludedUnavailable means the run cannot be set up as the rule says.
	ExcludedUnavailable ExclusionReason = "UNAVAILABLE"
)

// ExcludedCheck is a criterion that was left out and why.
type ExcludedCheck struct {
	CriterionID string
	Reason      ExclusionReason
}

// AutomaticResult is what a request for automatic checks did.
type AutomaticResult struct {
	Started  []AutomaticCheck
	Excluded []ExcludedCheck
}

// ErrCheckRuleRevoked reports a rule that was revoked before its check was
// reserved.
var ErrCheckRuleRevoked = errors.New("check rule revoked")

// ImpactRepo stores suggestions, rules and what the rules started. What belongs
// to another Project or user is NotFound. Writes about an agreement return
// VerificationOutdated when it is not at the given revision any more.
type ImpactRepo interface {
	// ChangeImpacts returns the user's, in the order they were first recorded.
	ChangeImpacts(ctx context.Context, projectID, reviewID, userID string) ([]ChangeImpact, error)
	// SaveChangeImpacts stores suggestions and risks. Each replaces the
	// proposer's earlier one for the same wording of a criterion, or for the
	// same risk.
	SaveChangeImpacts(ctx context.Context, projectID, reviewID string, revision int, impacts []ChangeImpact, risks []AcceptanceRisk) error
	DismissChangeImpact(ctx context.Context, projectID, reviewID, userID, id string) error

	// CheckRules returns those of a review with their checks, oldest first.
	CheckRules(ctx context.Context, projectID, reviewID string) ([]CheckRule, error)
	// InsertCheckRule stores r with the name of its Target Environment, which
	// must be one of the Project.
	InsertCheckRule(ctx context.Context, r CheckRule, revision int) error
	// RevokeCheckRule revokes a rule unless it is revoked already.
	RevokeCheckRule(ctx context.Context, projectID, reviewID, id string, by Confirmation) error
	// ReserveAutomaticCheck records that a rule is about to start a run, and
	// reports whether it was not recorded before. It returns
	// ErrCheckRuleRevoked for a revoked rule.
	ReserveAutomaticCheck(ctx context.Context, c AutomaticCheck, revision int) (bool, error)
	ReleaseAutomaticCheck(ctx context.Context, id string) error
}

// RunCreator queues Test Runs.
type RunCreator interface {
	Create(ctx context.Context, in NewTestRun) (TestRun, error)
}

// EvidenceRuns reads the Test Runs that evidence cites.
type EvidenceRuns interface {
	TestRun(ctx context.Context, projectID, id string) (TestRun, error)
}

// ChangeImpactUsecase relates repository changes to agreed expectations and
// runs checks again under rules of QA.
type ChangeImpactUsecase struct {
	Repo       ImpactRepo
	Assistance AcceptanceAssistanceUsecase
	Code       RepositoryExplorerUsecase
	Runs       RunCreator
	Evidence   EvidenceRuns
	Audit      *Auditor
}

// ImpactAssessment is a suggestion with what it is about now.
type ImpactAssessment struct {
	ChangeImpact
	// Requirement and Criterion are zero apart from their IDs for one that was
	// removed from the agreement.
	Requirement RequirementAssessment
	Criterion   CriterionAssessment
	// Outdated means the wording of the suggestion is not agreed any more.
	Outdated   bool
	Prior      *PriorConfirmation
	TestSpecs  []string
	Authorized bool
}

// PriorConfirmation is the latest confirmed result of a criterion.
type PriorConfirmation struct {
	Attempt VerificationAttempt
	// ReviewName is empty for one of the same review.
	ReviewName string
	Runs       []EvidenceRun
}

// EvidenceRun is a cited Test Run with the commits it recorded.
type EvidenceRun struct {
	TestRunID string
	Commits   []RepositoryRef
}

// ImpactReport is what one user was suggested for a review.
type ImpactReport struct {
	Impacts []ImpactAssessment
	Risks   []AcceptanceRisk
}

// impactState is what assessing and checking a confirmed review needs.
type impactState struct {
	review       AcceptanceReview
	verification Verification
	coverage     ReviewCoverage
	index        *ProjectIndex
	rules        []CheckRule
}

func (uc ChangeImpactUsecase) state(ctx context.Context, projectID, userID, reviewID string) (impactState, error) {
	var s impactState
	var err error
	if s.review, err = uc.Assistance.Reviews.AcceptanceReview(ctx, projectID, reviewID); err != nil {
		return impactState{}, err
	}
	if !s.review.Confirmed() {
		return impactState{}, AcceptanceReviewNotConfirmed
	}
	if s.verification, err = uc.Assistance.Verification.Verification(ctx, projectID, reviewID); err != nil {
		return impactState{}, err
	}
	if s.coverage, err = uc.Assistance.Coverage(ctx, projectID, userID, reviewID); err != nil {
		return impactState{}, err
	}
	if s.index, err = uc.Assistance.Index.Project(ctx, projectID); err != nil {
		return impactState{}, err
	}
	s.rules, err = uc.Repo.CheckRules(ctx, projectID, reviewID)
	return s, err
}

// testSpecs are the runnable files of the confirmed coverage of a criterion.
func (s impactState) testSpecs(criterionID string) []string {
	var specs []string
	for _, q := range s.coverage.Requirements {
		for _, c := range q.Criteria {
			if c.ID != criterionID || c.Confirmed == nil {
				continue
			}
			for _, file := range c.Confirmed.Files {
				if _, ok := findPath(s.index.TestSpecs, file.Path, testSpecPath); ok {
					specs = append(specs, file.Path)
				}
			}
		}
	}
	return specs
}

// wording returns the agreed wording of a criterion.
func (s impactState) wording(criterionID string) (int, bool) {
	for _, q := range s.review.Scope.Requirements {
		for _, c := range q.Criteria {
			if c.ID == criterionID {
				return c.WordingRevision, true
			}
		}
	}
	return 0, false
}

// rule returns the newest active rule of the user that authorizes the agreed
// wording of a criterion, or why there is none.
func (s impactState) rule(userID, criterionID string) (CheckRule, ExclusionReason) {
	wording, agreed := s.wording(criterionID)
	reason := ExcludedNotAuthorized
	for _, r := range slices.Backward(s.rules) {
		i := slices.IndexFunc(r.Criteria, func(c AuthorizedCheck) bool { return c.CriterionID == criterionID })
		if !agreed || r.CreatedBy.ID != userID || i < 0 {
			continue
		}
		why := ExcludedRevoked
		if r.Revocation == nil {
			if r.Criteria[i].WordingRevision == wording {
				return r, ""
			}
			why = ExcludedReworded
		}
		if reason == ExcludedNotAuthorized {
			reason = why
		}
	}
	return CheckRule{}, reason
}

// lastConfirmed returns the latest confirmed result of a criterion, of this
// review before any other.
func lastConfirmed(v Verification, criterionID string) (PriorConfirmation, bool) {
	for _, a := range slices.Backward(v.Attempts) {
		if a.CriterionID == criterionID && a.Confirmation != nil {
			return PriorConfirmation{Attempt: a}, true
		}
	}
	for _, p := range slices.Backward(v.PriorEvidence) {
		if p.Attempt.CriterionID == criterionID {
			return PriorConfirmation{Attempt: p.Attempt, ReviewName: p.ReviewName}, true
		}
	}
	return PriorConfirmation{}, false
}

// prior is lastConfirmed with the commits of the Test Runs it cites that still
// exist.
func (uc ChangeImpactUsecase) prior(ctx context.Context, projectID string, v Verification, criterionID string) (*PriorConfirmation, error) {
	found, ok := lastConfirmed(v, criterionID)
	if !ok {
		return nil, nil
	}
	var ids []string
	for _, r := range found.Attempt.References {
		if r.TestRunID != "" && !slices.Contains(ids, r.TestRunID) {
			ids = append(ids, r.TestRunID)
		}
	}
	for _, id := range ids {
		run, err := uc.Evidence.TestRun(ctx, projectID, id)
		if errors.Is(err, NotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		commits := slices.DeleteFunc(slices.Clone(run.Refs), func(r RepositoryRef) bool { return r.Commit == "" })
		found.Runs = append(found.Runs, EvidenceRun{TestRunID: id, Commits: commits})
	}
	return &found, nil
}

// Report returns the user's suggestions for a confirmed review, the Essential
// requirements first.
func (uc ChangeImpactUsecase) Report(ctx context.Context, projectID, userID, reviewID string) (ImpactReport, error) {
	s, err := uc.state(ctx, projectID, userID, reviewID)
	if err != nil {
		return ImpactReport{}, err
	}
	impacts, err := uc.Repo.ChangeImpacts(ctx, projectID, reviewID, userID)
	if err != nil {
		return ImpactReport{}, err
	}
	report := ImpactReport{Risks: s.coverage.Risks}
	for _, impact := range impacts {
		a := ImpactAssessment{ChangeImpact: impact, Outdated: true, TestSpecs: s.testSpecs(impact.CriterionID)}
		a.Requirement.RequirementID, a.Criterion.ID = impact.RequirementID, impact.CriterionID
		for _, q := range s.verification.Requirements {
			for _, c := range q.Criteria {
				if c.ID == impact.CriterionID {
					a.Requirement, a.Criterion, a.Outdated = q, c, c.WordingRevision != impact.WordingRevision
				}
			}
		}
		rule, _ := s.rule(userID, impact.CriterionID)
		a.Authorized = rule.ID != ""
		if a.Prior, err = uc.prior(ctx, projectID, s.verification, impact.CriterionID); err != nil {
			return ImpactReport{}, err
		}
		report.Impacts = append(report.Impacts, a)
	}
	rank := func(a ImpactAssessment) int {
		if i := slices.Index(businessPriorities, a.Requirement.Priority); i >= 0 {
			return i
		}
		return len(businessPriorities)
	}
	slices.SortStableFunc(report.Impacts, func(a, b ImpactAssessment) int { return cmp.Compare(rank(a), rank(b)) })
	return report, nil
}

// Dismiss removes a suggestion of the user.
func (uc ChangeImpactUsecase) Dismiss(ctx context.Context, projectID, userID, reviewID, id string) error {
	return uc.Repo.DismissChangeImpact(ctx, projectID, reviewID, userID, id)
}

// Rules returns the check rules of a confirmed review.
func (uc ChangeImpactUsecase) Rules(ctx context.Context, projectID, reviewID string) (AcceptanceReview, []CheckRule, error) {
	r, err := uc.Assistance.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return AcceptanceReview{}, nil, err
	}
	rules, err := uc.Repo.CheckRules(ctx, projectID, reviewID)
	return r, rules, err
}

// mayCheckAutomatically reports whether the user may authorize or start
// automatic checks now.
func mayCheckAutomatically(user Profile) bool {
	return user.May("user_acceptance:update") && user.May(PermissionLaunchRun)
}

// CreateRule authorizes automatic checks of criteria for by.
func (uc ChangeImpactUsecase) CreateRule(ctx context.Context, by Profile, projectID, reviewID, environmentID string, criterionIDs []string) (_ CheckRule, err error) {
	id, err := uuid.NewV7()
	if err != nil {
		return CheckRule{}, err
	}
	rule := CheckRule{ID: id.String(), ProjectID: projectID, ReviewID: reviewID, EnvironmentID: environmentID,
		CreatedBy: UserRef{ID: by.ID, Name: by.Name}, CreatedAt: databaseNow()}
	defer func() {
		event := projectEvent(AuditCheckRuleCreate, TargetAcceptanceReview, projectID, reviewID)
		event.Details["rule_id"], event.Details["environment_id"], event.Details["criteria"] = rule.ID, environmentID, len(criterionIDs)
		uc.Audit.Result(ctx, event, err)
	}()
	if !mayCheckAutomatically(by) {
		return CheckRule{}, Forbidden
	}
	r, err := uc.Assistance.Reviews.AcceptanceReview(ctx, projectID, reviewID)
	if err != nil {
		return CheckRule{}, err
	}
	if !r.Confirmed() {
		return CheckRule{}, AcceptanceReviewNotConfirmed
	}
	if rule.Criteria, err = authorizeChecks(criterionIDs, r, ""); err != nil || len(criterionIDs) == 0 {
		return CheckRule{}, &InvalidField{Code: InvalidCheckRule, Field: "criterionIds", Reason: "Must name 1 to 200 criteria of the agreed scope"}
	}
	if err := uc.Repo.InsertCheckRule(ctx, rule, r.Revision); err != nil {
		return CheckRule{}, err
	}
	return uc.rule(ctx, projectID, reviewID, rule.ID)
}

func (uc ChangeImpactUsecase) rule(ctx context.Context, projectID, reviewID, id string) (CheckRule, error) {
	rules, err := uc.Repo.CheckRules(ctx, projectID, reviewID)
	if err != nil {
		return CheckRule{}, err
	}
	i := slices.IndexFunc(rules, func(r CheckRule) bool { return r.ID == id })
	if i < 0 {
		return CheckRule{}, NotFound
	}
	return rules[i], nil
}

// RevokeRule ends a rule, which stays on record.
func (uc ChangeImpactUsecase) RevokeRule(ctx context.Context, by UserRef, projectID, reviewID, id string) (_ CheckRule, err error) {
	defer func() {
		event := projectEvent(AuditCheckRuleRevoke, TargetAcceptanceReview, projectID, reviewID)
		event.Details["rule_id"] = id
		uc.Audit.Result(ctx, event, err)
	}()
	if err := uc.Repo.RevokeCheckRule(ctx, projectID, reviewID, id, Confirmation{By: by, At: databaseNow()}); err != nil {
		return CheckRule{}, err
	}
	return uc.rule(ctx, projectID, reviewID, id)
}

// automaticRequest asks for checks under the rules of a user, who then owns the
// Test Runs.
type automaticRequest struct {
	projectID, reviewID, userID string
	criterionIDs                []string
	// key names the request, so that a repeated one starts nothing new.
	key          string
	chatThreadID string
}

// RunChecks starts the checks that the user's rules authorize now. requestID
// names the request for a retry; an empty one starts anew.
func (uc ChangeImpactUsecase) RunChecks(ctx context.Context, userID, projectID, reviewID string, criterionIDs []string, requestID string) (AutomaticResult, error) {
	if requestID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			return AutomaticResult{}, err
		}
		requestID = id.String()
	}
	return uc.runChecks(ctx, automaticRequest{projectID: projectID, reviewID: reviewID, userID: userID, criterionIDs: criterionIDs, key: requestID})
}

func (uc ChangeImpactUsecase) runChecks(ctx context.Context, req automaticRequest) (AutomaticResult, error) {
	s, err := uc.state(ctx, req.projectID, req.userID, req.reviewID)
	if err != nil {
		return AutomaticResult{}, err
	}
	// Read now, so that a permission taken away since the rule applies.
	user, err := ProjectProfile(ctx, uc.Assistance.Repo, req.projectID, req.userID)
	if errors.Is(err, NotFound) {
		return AutomaticResult{}, Forbidden
	}
	if err != nil {
		return AutomaticResult{}, err
	}
	var result AutomaticResult
	exclude := func(reason ExclusionReason, criterionIDs ...string) {
		for _, id := range criterionIDs {
			result.Excluded = append(result.Excluded, ExcludedCheck{CriterionID: id, Reason: reason})
		}
	}
	type batch struct {
		rule                CheckRule
		criterionIDs, files []string
	}
	var batches []*batch
	for _, id := range req.criterionIDs {
		rule, reason := s.rule(req.userID, id)
		if reason != "" {
			exclude(reason, id)
			continue
		}
		specs := s.testSpecs(id)
		switch {
		case !mayCheckAutomatically(user):
			exclude(ExcludedForbidden, id)
		case len(specs) == 0:
			exclude(ExcludedNotCovered, id)
		case rule.EnvironmentID == "":
			exclude(ExcludedUnavailable, id)
		default:
			i := slices.IndexFunc(batches, func(b *batch) bool { return b.rule.ID == rule.ID })
			if i < 0 {
				i, batches = len(batches), append(batches, &batch{rule: rule})
			}
			batches[i].criterionIDs = append(batches[i].criterionIDs, id)
			batches[i].files = append(batches[i].files, specs...)
		}
	}
	for _, b := range batches {
		check, reason, err := uc.start(ctx, req, s.review.Revision, b.rule, b.criterionIDs, unique(b.files))
		if err != nil {
			return AutomaticResult{}, err
		}
		if reason != "" {
			exclude(reason, b.criterionIDs...)
			continue
		}
		result.Started = append(result.Started, check)
	}
	return result, nil
}

// start launches the run of a rule. It returns why when the run cannot be had.
func (uc ChangeImpactUsecase) start(ctx context.Context, req automaticRequest, revision int, rule CheckRule, criterionIDs, files []string) (_ AutomaticCheck, _ ExclusionReason, err error) {
	ruleID, err := uuid.Parse(rule.ID)
	if err != nil {
		return AutomaticCheck{}, "", err
	}
	name := req.key + "\x00" + strings.Join(slices.Sorted(slices.Values(criterionIDs)), "\x00")
	check := AutomaticCheck{ID: uuid.NewSHA1(ruleID, []byte(name)).String(), ProjectID: req.projectID, ReviewID: req.reviewID,
		RuleID: rule.ID, CriterionIDs: criterionIDs, CreatedAt: databaseNow()}
	created, err := uc.Repo.ReserveAutomaticCheck(ctx, check, revision)
	if errors.Is(err, ErrCheckRuleRevoked) {
		return AutomaticCheck{}, ExcludedRevoked, nil
	}
	if err != nil {
		return AutomaticCheck{}, "", err
	}
	defer func() {
		event := projectEvent(AuditAutomaticCheckStart, TargetAcceptanceReview, req.projectID, req.reviewID)
		event.Details["rule_id"], event.Details["test_run_id"] = rule.ID, check.ID
		uc.Audit.Result(ctx, event, err)
	}()
	_, err = uc.Runs.Create(ctx, NewTestRun{ID: check.ID, ProjectID: req.projectID, EnvironmentID: rule.EnvironmentID,
		Selection: TestSelection{Mode: PlaywrightHeadless, Files: files}, LaunchedBy: req.userID, ChatThreadID: req.chatThreadID})
	if err == nil {
		return check, "", nil
	}
	if created {
		if releaseErr := uc.Repo.ReleaseAutomaticCheck(context.WithoutCancel(ctx), check.ID); releaseErr != nil {
			return AutomaticCheck{}, "", errors.Join(err, releaseErr)
		}
	}
	_, invalid := errors.AsType[*InvalidField](err)
	switch {
	case errors.Is(err, Forbidden):
		return AutomaticCheck{}, ExcludedForbidden, nil
	case errors.Is(err, NotFound) || invalid:
		return AutomaticCheck{}, ExcludedUnavailable, nil
	}
	return AutomaticCheck{}, "", err
}
