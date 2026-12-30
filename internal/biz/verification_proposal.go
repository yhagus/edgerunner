package biz

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"
)

// maxReferences is how many of each kind an attempt cites. verification.proto
// repeats it, as it does maxRejectionReason.
const (
	maxReferences      = 20
	maxRejectionReason = 2000 // characters
)

// AttemptOrigin says who recorded an attempt.
type AttemptOrigin string

const (
	AttemptManual AttemptOrigin = "manual"
	// AttemptAgent is a proposal of the agent of a chat, for the user who sent
	// the prompt.
	AttemptAgent AttemptOrigin = "agent"
)

// AttemptState is where an attempt stands with QA.
type AttemptState string

const (
	AttemptProposed  AttemptState = "proposed"
	AttemptConfirmed AttemptState = "confirmed"
	AttemptRejected  AttemptState = "rejected"
	// AttemptStale is an unconfirmed result that cannot be confirmed any more.
	AttemptStale AttemptState = "stale"
)

// State returns the state of a.
func (a VerificationAttempt) State() AttemptState {
	switch {
	case a.Confirmation != nil:
		return AttemptConfirmed
	case a.Rejection != nil:
		return AttemptRejected
	case a.Stale:
		return AttemptStale
	}
	return AttemptProposed
}

// startsVerification reports whether a puts its criterion in review. A refused
// check and a proposal of the agent change nothing until QA acts.
func startsVerification(a VerificationAttempt) bool {
	return a.Confirmation != nil || a.Rejection == nil && a.Origin != AttemptAgent
}

// predates reports whether a was recorded before a Reverification of its
// wording, so that it is not the fresh check that one asks for.
func (a VerificationAttempt) predates(reverifications []Reverification) bool {
	return slices.ContainsFunc(reverifications, func(o Reverification) bool {
		return o.RequirementID == a.RequirementID && o.CriterionID == a.CriterionID && o.WordingRevision == a.WordingRevision &&
			!a.RecordedAt.After(o.RecordedAt)
	})
}

// markStale sets Stale on the attempts that the scope or a Reverification has
// overtaken.
func markStale(attempts []VerificationAttempt, scope []ScopeRequirement, reverifications []Reverification) {
	agreed := scopeByID(scope)
	for i, a := range attempts {
		current := slices.ContainsFunc(agreed[a.RequirementID].Criteria, func(c AcceptanceCriterion) bool {
			return c.ID == a.CriterionID && c.WordingRevision == a.WordingRevision
		})
		attempts[i].Stale = a.Confirmation == nil && a.Rejection == nil && (!current || a.predates(reverifications))
	}
}

// EvidenceKind is what an EvidenceReference cites.
type EvidenceKind string

const (
	EvidenceTestRun      EvidenceKind = "test_run"
	EvidenceTestArtifact EvidenceKind = "test_artifact"
	EvidenceQAFinding    EvidenceKind = "qa_finding"
)

// evidenceFields are the request fields and permissions of each kind.
var evidenceFields = map[EvidenceKind]struct{ field, permission string }{
	EvidenceTestRun:      {"testRunIds", "test_runs:read"},
	EvidenceTestArtifact: {"artifactIds", "test_runs:read"},
	EvidenceQAFinding:    {"findingIds", "qa_findings:read"},
}

// EvidenceReference is something in the Project that supports a result. All but
// Available is as it was when cited.
type EvidenceReference struct {
	Kind EvidenceKind
	ID   string
	// Name is the mode of a Test Run, the file name of an artifact or the title
	// of a QA Finding. Status is that of the run or finding, or the kind of the
	// artifact.
	Name, Status string
	// TestRunID is empty for a QA Finding.
	TestRunID string
	// Available is false once it expired or was deleted.
	Available bool
}

// References names what an attempt cites, before Record fills in the details.
func References(testRunIDs, artifactIDs, findingIDs []string) []EvidenceReference {
	var refs []EvidenceReference
	for _, kind := range []struct {
		kind EvidenceKind
		ids  []string
	}{{EvidenceTestRun, testRunIDs}, {EvidenceTestArtifact, artifactIDs}, {EvidenceQAFinding, findingIDs}} {
		for _, id := range kind.ids {
			refs = append(refs, EvidenceReference{Kind: kind.kind, ID: id})
		}
	}
	return refs
}

// cite returns refs with their details, if user may read them and the Project
// has them. A Test Run is citable once it has ended.
func (uc VerificationUsecase) cite(ctx context.Context, user Profile, projectID string, refs []EvidenceReference) ([]EvidenceReference, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	count := map[EvidenceKind]int{}
	for _, r := range refs {
		kind := evidenceFields[r.Kind]
		if !user.May(kind.permission) {
			return nil, Forbidden
		}
		if count[r.Kind]++; count[r.Kind] > maxReferences {
			return nil, invalidVerification(kind.field, fmt.Sprintf("Must have at most %d", maxReferences))
		}
	}
	found, err := uc.Repo.EvidenceReferences(ctx, projectID, refs)
	if err != nil {
		return nil, err
	}
	cited := make([]EvidenceReference, 0, len(refs))
	seen := map[EvidenceKind]int{}
	for _, r := range refs {
		field := evidenceFields[r.Kind].field + "." + strconv.Itoa(seen[r.Kind])
		seen[r.Kind]++
		i := slices.IndexFunc(found, func(f EvidenceReference) bool { return f.Kind == r.Kind && f.ID == r.ID })
		if i < 0 {
			return nil, invalidVerification(field, "Is not evidence of this Project that is still available")
		}
		if r.Kind == EvidenceTestRun && !TestRunStatus(found[i].Status).Finished() {
			return nil, invalidVerification(field, "Must be a Test Run that has ended")
		}
		cited = append(cited, found[i])
	}
	return cited, nil
}

// Rejection is QA refusing a proposed result.
type Rejection struct {
	By     UserRef
	At     time.Time
	Reason string
}

// Reject refuses the proposals, all or none. It returns the rejected attempts.
func (uc VerificationUsecase) Reject(ctx context.Context, projectID, reviewID string, ids []string, reason string, by UserRef) (_ []VerificationAttempt, err error) {
	defer func() {
		for _, id := range ids {
			uc.audit(ctx, AuditVerificationReject, VerificationAttempt{ID: id, ProjectID: projectID, ReviewID: reviewID}, err)
		}
	}()
	r, err := uc.confirmedReview(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > maxConfirmedAttempts {
		return nil, invalidVerification("attemptIds", fmt.Sprintf("Must name between 1 and %d attempts", maxConfirmedAttempts))
	}
	if reason, err = verificationText("reason", reason, maxRejectionReason); err != nil {
		return nil, err
	}
	attempts, err := uc.Repo.VerificationAttempts(ctx, projectID, reviewID)
	if err != nil {
		return nil, err
	}
	rejection := Rejection{By: by, At: databaseNow(), Reason: reason}
	rejected := make([]VerificationAttempt, len(ids))
	for i, id := range ids {
		n := slices.IndexFunc(attempts, func(a VerificationAttempt) bool { return a.ID == id })
		switch {
		case n < 0:
			return nil, NotFound
		case attempts[n].Confirmation != nil:
			return nil, VerificationConfirmed
		case attempts[n].Rejection != nil:
			return nil, VerificationRejected
		}
		rejected[i] = attempts[n]
		rejected[i].Rejection = &rejection
	}
	if err := uc.Repo.RejectAttempts(ctx, projectID, reviewID, r.Revision, ids, rejection); err != nil {
		return nil, err
	}
	return rejected, nil
}
