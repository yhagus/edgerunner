package data

import (
	"context"
	"errors"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

type acceptanceDeliveryUpdate struct {
	ID, ProjectID, ReviewID, RequirementID string
	Status                                 biz.RequirementDeliveryStatus
	Representative                         string
	ReportedOn                             time.Time
	Note                                   string
	RecordedBy                             *string
	RecordedByName                         string
	RecordedAt                             time.Time
}

func (row acceptanceDeliveryUpdate) entity() biz.DeliveryUpdate {
	return biz.DeliveryUpdate{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, RequirementID: row.RequirementID,
		Status: row.Status, Representative: row.Representative, ReportedOn: row.ReportedOn, Note: row.Note,
		RecordedBy: biz.UserRef{ID: value(row.RecordedBy), Name: row.RecordedByName}, RecordedAt: row.RecordedAt}
}

type acceptanceVerificationAttempt struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID, CriterionText string
	WordingRevision, AgreementRevision                                 int
	DeliveryStatus                                                     biz.RequirementDeliveryStatus
	Result                                                             biz.VerificationResult
	Observer                                                           string
	ObservedOn                                                         time.Time
	Observation, BusinessImpact                                        string
	Files                                                              []evidenceFile `gorm:"serializer:json"`
	Origin                                                             biz.AttemptOrigin
	Cited                                                              []citedEvidence `gorm:"serializer:json"`
	CorrectsID, SourceID, RecordedBy                                   *string
	RecordedByName                                                     string
	RecordedAt                                                         time.Time
}

// evidenceFile describes a stored file; its bytes are a
// acceptanceVerificationFile.
type evidenceFile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	Size      int    `json:"size"`
}

// citedEvidence is a biz.EvidenceReference as it was when cited.
type citedEvidence struct {
	Kind      biz.EvidenceKind `json:"kind"`
	ID        string           `json:"id"`
	Name      string           `json:"name"`
	Status    string           `json:"status"`
	TestRunID string           `json:"test_run_id,omitempty"`
}

func (f evidenceFile) entity() biz.EvidenceFile {
	return biz.EvidenceFile{ID: f.ID, ChatAttachment: biz.ChatAttachment{Name: f.Name, MediaType: f.MediaType, Size: f.Size}}
}

type acceptanceVerificationFile struct {
	ID, AttemptID string
	Data          []byte
}

type acceptanceVerificationConfirmation struct {
	AttemptID       string
	ConfirmedBy     *string
	ConfirmedByName string
	ConfirmedAt     time.Time
}

func newVerificationConfirmation(attemptID string, c biz.Confirmation) acceptanceVerificationConfirmation {
	return acceptanceVerificationConfirmation{AttemptID: attemptID, ConfirmedBy: optional(c.By.ID), ConfirmedByName: c.By.Name, ConfirmedAt: c.At}
}

func newVerificationAttempt(a biz.VerificationAttempt) acceptanceVerificationAttempt {
	files := make([]evidenceFile, len(a.Files))
	for i, f := range a.Files {
		files[i] = evidenceFile{ID: f.ID, Name: f.Name, MediaType: f.MediaType, Size: f.Size}
	}
	cited := make([]citedEvidence, len(a.References))
	for i, r := range a.References {
		cited[i] = citedEvidence{Kind: r.Kind, ID: r.ID, Name: r.Name, Status: r.Status, TestRunID: r.TestRunID}
	}
	return acceptanceVerificationAttempt{Origin: a.Origin, Cited: cited, ID: a.ID, ProjectID: a.ProjectID, ReviewID: a.ReviewID, RequirementID: a.RequirementID,
		CriterionID: a.CriterionID, CriterionText: a.CriterionText, WordingRevision: a.WordingRevision,
		AgreementRevision: a.AgreementRevision, DeliveryStatus: a.DeliveryStatus, Result: a.Result, Observer: a.Observer,
		ObservedOn: a.ObservedOn, Observation: a.Observation, BusinessImpact: a.BusinessImpact, Files: files, CorrectsID: optional(a.CorrectsID),
		SourceID: optional(a.SourceID), RecordedBy: optional(a.RecordedBy.ID), RecordedByName: a.RecordedBy.Name, RecordedAt: a.RecordedAt}
}

func (row acceptanceVerificationAttempt) entity() biz.VerificationAttempt {
	files := make([]biz.EvidenceFile, len(row.Files))
	for i, f := range row.Files {
		files[i] = f.entity()
	}
	var references []biz.EvidenceReference
	for _, r := range row.Cited {
		references = append(references, biz.EvidenceReference{Kind: r.Kind, ID: r.ID, Name: r.Name, Status: r.Status, TestRunID: r.TestRunID})
	}
	return biz.VerificationAttempt{Origin: row.Origin, References: references, ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID, RequirementID: row.RequirementID,
		CriterionID: row.CriterionID, CriterionText: row.CriterionText, WordingRevision: row.WordingRevision,
		AgreementRevision: row.AgreementRevision, DeliveryStatus: row.DeliveryStatus, Result: row.Result, Observer: row.Observer,
		ObservedOn: row.ObservedOn, Observation: row.Observation, BusinessImpact: row.BusinessImpact, Files: files, CorrectsID: value(row.CorrectsID),
		SourceID: value(row.SourceID), RecordedBy: biz.UserRef{ID: value(row.RecordedBy), Name: row.RecordedByName}, RecordedAt: row.RecordedAt}
}

// DeliveryUpdates implements biz.VerificationRepo.
func (s *Store) DeliveryUpdates(ctx context.Context, projectID, reviewID string) ([]biz.DeliveryUpdate, error) {
	var rows []acceptanceDeliveryUpdate
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	updates := make([]biz.DeliveryUpdate, len(rows))
	for i, row := range rows {
		updates[i] = row.entity()
	}
	return updates, nil
}

// InsertDeliveryUpdate implements biz.VerificationRepo.
func (s *Store) InsertDeliveryUpdate(ctx context.Context, u biz.DeliveryUpdate) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdOpenReview(tx, u.ProjectID, u.ReviewID); err != nil {
			return err
		}
		return tx.Create(&acceptanceDeliveryUpdate{ID: u.ID, ProjectID: u.ProjectID, ReviewID: u.ReviewID,
			RequirementID: u.RequirementID, Status: u.Status, Representative: u.Representative, ReportedOn: u.ReportedOn, Note: u.Note,
			RecordedBy: optional(u.RecordedBy.ID), RecordedByName: u.RecordedBy.Name, RecordedAt: u.RecordedAt}).Error
	})
}

// VerificationAttempts implements biz.VerificationRepo.
func (s *Store) VerificationAttempts(ctx context.Context, projectID, reviewID string) ([]biz.VerificationAttempt, error) {
	db := s.db.WithContext(ctx)
	return verificationAttempts(db, db.Where("project_id = ? AND review_id = ?", projectID, reviewID))
}

// ConfirmedAttempts implements biz.VerificationRepo.
func (s *Store) ConfirmedAttempts(ctx context.Context, projectID string, requirementIDs []string) ([]biz.ConfirmedAttempt, error) {
	if len(requirementIDs) == 0 {
		return nil, nil
	}
	db := s.db.WithContext(ctx)
	attempts, err := verificationAttempts(db, db.Where("project_id = ? AND requirement_id IN ?", projectID, requirementIDs).
		Where("id IN (SELECT attempt_id FROM acceptance_verification_confirmations)"))
	if err != nil {
		return nil, err
	}
	var reviews []acceptanceReview
	if err := db.Select("id", "name").Where("project_id = ?", projectID).Find(&reviews).Error; err != nil {
		return nil, err
	}
	names := make(map[string]string, len(reviews))
	for _, r := range reviews {
		names[r.ID] = r.Name
	}
	confirmed := make([]biz.ConfirmedAttempt, len(attempts))
	for i, a := range attempts {
		confirmed[i] = biz.ConfirmedAttempt{VerificationAttempt: a, ReviewName: names[a.ReviewID]}
	}
	return confirmed, nil
}

// EarlierDeliveries implements biz.DeliveryHistory.
func (s *Store) EarlierDeliveries(ctx context.Context, projectID, reviewID string) ([]biz.DeliveryRecord, error) {
	db := s.db.WithContext(ctx)
	var current acceptanceReview
	err := db.Select("delivery_sequence", "delivery_order", "completed_at").Where("project_id = ? AND id = ?", projectID, reviewID).Take(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, biz.NotFound
	}
	if err != nil {
		return nil, err
	}
	var reviews []acceptanceReview
	err = db.Select("id", "name", "delivery_order").
		Where("project_id = ? AND id <> ?", projectID, reviewID).
		Where("LOWER(delivery_sequence) = LOWER(?) AND delivery_order <= ?", current.DeliverySequence, current.DeliveryOrder).
		Order("delivery_order, id").Find(&reviews).Error
	if err != nil || len(reviews) == 0 {
		return nil, err
	}
	ids := make([]string, len(reviews))
	for i, r := range reviews {
		ids[i] = r.ID
	}
	var agreements []acceptanceAgreement
	err = db.Where("project_id = ? AND review_id IN ?", projectID, ids).Order("revision").Find(&agreements).Error
	if err != nil {
		return nil, err
	}
	attempts, err := verificationAttempts(db, db.Where("project_id = ? AND review_id IN ?", projectID, ids))
	if err != nil {
		return nil, err
	}
	deliveries := make([]biz.DeliveryRecord, len(reviews))
	byID := make(map[string]*biz.DeliveryRecord, len(reviews))
	for i, r := range reviews {
		deliveries[i] = biz.DeliveryRecord{ReviewID: r.ID, ReviewName: r.Name, Order: r.DeliveryOrder}
		byID[r.ID] = &deliveries[i]
	}
	// What was confirmed after a review was completed does not change it.
	late := func(at time.Time) bool { return current.CompletedAt != nil && at.After(*current.CompletedAt) }
	for _, row := range agreements {
		if a := row.entity(); !late(a.ConfirmedAt) {
			byID[row.ReviewID].Agreements = append(byID[row.ReviewID].Agreements, a)
		}
	}
	for _, a := range attempts {
		if a.Confirmation == nil || !late(a.Confirmation.At) {
			byID[a.ReviewID].Attempts = append(byID[a.ReviewID].Attempts, a)
		}
	}
	return deliveries, nil
}

// verificationAttempts returns the attempts that query selects, oldest first,
// with their confirmations, rejections and whether what they cite is there.
func verificationAttempts(db, query *gorm.DB) ([]biz.VerificationAttempt, error) {
	var rows []acceptanceVerificationAttempt
	if err := query.Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	attempts := make([]biz.VerificationAttempt, len(rows))
	ids := make([]string, len(rows))
	for i, row := range rows {
		attempts[i], ids[i] = row.entity(), row.ID
	}
	if len(ids) == 0 {
		return attempts, nil
	}
	var confirmations []acceptanceVerificationConfirmation
	if err := db.Where("attempt_id IN ?", ids).Find(&confirmations).Error; err != nil {
		return nil, err
	}
	byAttempt := make(map[string]*biz.Confirmation, len(confirmations))
	for _, c := range confirmations {
		byAttempt[c.AttemptID] = &biz.Confirmation{By: biz.UserRef{ID: value(c.ConfirmedBy), Name: c.ConfirmedByName}, At: c.ConfirmedAt}
	}
	var rejections []acceptanceVerificationRejection
	if err := db.Where("attempt_id IN ?", ids).Find(&rejections).Error; err != nil {
		return nil, err
	}
	rejected := make(map[string]*biz.Rejection, len(rejections))
	for _, r := range rejections {
		rejected[r.AttemptID] = &biz.Rejection{By: biz.UserRef{ID: value(r.RejectedBy), Name: r.RejectedByName}, At: r.RejectedAt,
			Reason: r.Reason}
	}
	var cited []biz.EvidenceReference
	for i := range attempts {
		attempts[i].Confirmation, attempts[i].Rejection = byAttempt[attempts[i].ID], rejected[attempts[i].ID]
		cited = append(cited, attempts[i].References...)
	}
	// The query already restricts the attempts to one Project.
	if len(cited) == 0 {
		return attempts, nil
	}
	there, err := citable(db, attempts[0].ProjectID, cited)
	if err != nil {
		return nil, err
	}
	for _, a := range attempts {
		for i, r := range a.References {
			a.References[i].Available = slices.ContainsFunc(there, func(o biz.EvidenceReference) bool { return o.Kind == r.Kind && o.ID == r.ID })
		}
	}
	return attempts, nil
}

// EvidenceReferences implements biz.VerificationRepo.
func (s *Store) EvidenceReferences(ctx context.Context, projectID string, refs []biz.EvidenceReference) ([]biz.EvidenceReference, error) {
	return citable(s.db.WithContext(ctx), projectID, refs)
}

// citable returns, of the references named by Kind and ID, those that the
// Project has: artifacts that are still stored and not private to a Chat Thread.
func citable(db *gorm.DB, projectID string, refs []biz.EvidenceReference) ([]biz.EvidenceReference, error) {
	ids := map[biz.EvidenceKind][]string{}
	for _, r := range refs {
		ids[r.Kind] = append(ids[r.Kind], r.ID)
	}
	var found []biz.EvidenceReference
	if wanted := ids[biz.EvidenceTestRun]; len(wanted) > 0 {
		var runs []testRun
		if err := db.Select("id", "mode", "status").Where("project_id = ? AND id IN ?", projectID, wanted).Find(&runs).Error; err != nil {
			return nil, err
		}
		for _, r := range runs {
			found = append(found, biz.EvidenceReference{Kind: biz.EvidenceTestRun, ID: r.ID, Name: string(r.Mode), Status: string(r.Status),
				TestRunID: r.ID, Available: true})
		}
	}
	if wanted := ids[biz.EvidenceTestArtifact]; len(wanted) > 0 {
		var artifacts []artifact
		err := db.Select("artifacts.id, artifacts.name, artifacts.kind, artifacts.owner_id").
			Joins("JOIN test_runs ON test_runs.id = artifacts.owner_id AND artifacts.owner_type = ?", biz.TestRunArtifacts).
			Where("test_runs.project_id = ? AND artifacts.id IN ?", projectID, wanted).
			Where("artifacts.kind NOT IN ?", biz.PrivateArtifactKinds()).
			Where("artifacts.published_at IS NOT NULL AND (artifacts.expires_at IS NULL OR artifacts.expires_at > ?)", time.Now()).
			Find(&artifacts).Error
		if err != nil {
			return nil, err
		}
		for _, a := range artifacts {
			found = append(found, biz.EvidenceReference{Kind: biz.EvidenceTestArtifact, ID: a.ID, Name: a.Name, Status: string(a.Kind),
				TestRunID: value(a.OwnerID), Available: true})
		}
	}
	if wanted := ids[biz.EvidenceQAFinding]; len(wanted) > 0 {
		var findings []qaFinding
		if err := db.Select("id", "title", "status").Where("project_id = ? AND id IN ?", projectID, wanted).Find(&findings).Error; err != nil {
			return nil, err
		}
		for _, f := range findings {
			found = append(found, biz.EvidenceReference{Kind: biz.EvidenceQAFinding, ID: f.ID, Name: f.Title, Status: string(f.Status),
				Available: true})
		}
	}
	return found, nil
}

// InsertAttempts implements biz.VerificationRepo.
func (s *Store) InsertAttempts(ctx context.Context, attempts []biz.VerificationAttempt) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		first := attempts[0]
		if err := holdAgreement(tx, first.ProjectID, first.ReviewID, first.AgreementRevision); err != nil {
			return err
		}
		for _, a := range attempts {
			if err := insertAttempt(tx, a); err != nil {
				return err
			}
		}
		return nil
	})
}

func insertAttempt(tx *gorm.DB, a biz.VerificationAttempt) error {
	row := newVerificationAttempt(a)
	if err := tx.Create(&row).Error; err != nil {
		return err
	}
	for _, f := range a.Files {
		if err := tx.Create(&acceptanceVerificationFile{ID: f.ID, AttemptID: a.ID, Data: f.Data}).Error; err != nil {
			return err
		}
	}
	if a.Confirmation == nil {
		return nil
	}
	confirmation := newVerificationConfirmation(a.ID, *a.Confirmation)
	return tx.Create(&confirmation).Error
}

// ConfirmAttempts implements biz.VerificationRepo.
func (s *Store) ConfirmAttempts(ctx context.Context, projectID, reviewID string, revision int, ids []string, by biz.Confirmation) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdAgreement(tx, projectID, reviewID, revision); err != nil {
			return err
		}
		if err := undecided(tx, &acceptanceVerificationRejection{}, ids, biz.VerificationRejected); err != nil {
			return err
		}
		confirmations := make([]acceptanceVerificationConfirmation, len(ids))
		for i, id := range ids {
			confirmations[i] = newVerificationConfirmation(id, by)
		}
		err := tx.Create(&confirmations).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return biz.VerificationConfirmed
		}
		return err
	})
}

type acceptanceVerificationRejection struct {
	AttemptID      string
	RejectedBy     *string
	RejectedByName string
	RejectedAt     time.Time
	Reason         string
}

// RejectAttempts implements biz.VerificationRepo.
func (s *Store) RejectAttempts(ctx context.Context, projectID, reviewID string, revision int, ids []string, by biz.Rejection) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdAgreement(tx, projectID, reviewID, revision); err != nil {
			return err
		}
		if err := undecided(tx, &acceptanceVerificationConfirmation{}, ids, biz.VerificationConfirmed); err != nil {
			return err
		}
		rejections := make([]acceptanceVerificationRejection, len(ids))
		for i, id := range ids {
			rejections[i] = acceptanceVerificationRejection{AttemptID: id, RejectedBy: optional(by.By.ID), RejectedByName: by.By.Name,
				RejectedAt: by.At, Reason: by.Reason}
		}
		err := tx.Create(&rejections).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return biz.VerificationRejected
		}
		return err
	})
}

// undecided returns decided when the table of model has one of the attempts.
// holdAgreement makes confirmations and rejections of a review take turns.
func undecided(tx *gorm.DB, model any, attemptIDs []string, decided error) error {
	var count int64
	if err := tx.Model(model).Where("attempt_id IN ?", attemptIDs).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return decided
	}
	return nil
}

type acceptanceReverification struct {
	ID, ProjectID, ReviewID, RequirementID, CriterionID, CriterionText string
	WordingRevision, AgreementRevision                                 int
	Reason                                                             string
	RecordedBy                                                         *string
	RecordedByName                                                     string
	RecordedAt                                                         time.Time
}

// Reverifications implements biz.VerificationRepo.
func (s *Store) Reverifications(ctx context.Context, projectID, reviewID string) ([]biz.Reverification, error) {
	var rows []acceptanceReverification
	err := s.db.WithContext(ctx).Where("project_id = ? AND review_id = ?", projectID, reviewID).Order("id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	reverifications := make([]biz.Reverification, len(rows))
	for i, row := range rows {
		reverifications[i] = biz.Reverification{ID: row.ID, ProjectID: row.ProjectID, ReviewID: row.ReviewID,
			RequirementID: row.RequirementID, CriterionID: row.CriterionID, CriterionText: row.CriterionText,
			WordingRevision: row.WordingRevision, AgreementRevision: row.AgreementRevision, Reason: row.Reason,
			RecordedBy: biz.UserRef{ID: value(row.RecordedBy), Name: row.RecordedByName}, RecordedAt: row.RecordedAt}
	}
	return reverifications, nil
}

// InsertReverification implements biz.VerificationRepo.
func (s *Store) InsertReverification(ctx context.Context, r biz.Reverification) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := holdAgreement(tx, r.ProjectID, r.ReviewID, r.AgreementRevision); err != nil {
			return err
		}
		return tx.Create(&acceptanceReverification{ID: r.ID, ProjectID: r.ProjectID, ReviewID: r.ReviewID,
			RequirementID: r.RequirementID, CriterionID: r.CriterionID, CriterionText: r.CriterionText,
			WordingRevision: r.WordingRevision, AgreementRevision: r.AgreementRevision, Reason: r.Reason,
			RecordedBy: optional(r.RecordedBy.ID), RecordedByName: r.RecordedBy.Name, RecordedAt: r.RecordedAt}).Error
	})
}

// holdOpenReview keeps a review from being completed until the transaction
// ends, or returns AcceptanceReviewCompleted. Every change to the records of a
// review starts with it, which also lines the changes up.
func holdOpenReview(tx *gorm.DB, projectID, reviewID string) error {
	var review acceptanceReview
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "completed_at").
		Where("project_id = ? AND id = ?", projectID, reviewID).Take(&review).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.NotFound
	}
	if err == nil && review.CompletedAt != nil {
		return biz.AcceptanceReviewCompleted
	}
	return err
}

// holdAgreement is holdOpenReview that also keeps the agreement at revision:
// a new revision needs the same lock.
func holdAgreement(tx *gorm.DB, projectID, reviewID string, revision int) error {
	if err := holdOpenReview(tx, projectID, reviewID); err != nil {
		return err
	}
	var latest int
	err := tx.Model(&acceptanceAgreement{}).Where("project_id = ? AND review_id = ?", projectID, reviewID).
		Select("COALESCE(MAX(revision), 0)").Scan(&latest).Error
	if err != nil {
		return err
	}
	if latest != revision {
		return biz.VerificationOutdated
	}
	return nil
}

// EvidenceFile implements biz.VerificationRepo.
func (s *Store) EvidenceFile(ctx context.Context, projectID, reviewID, attemptID, id string) (biz.EvidenceFile, error) {
	db := s.db.WithContext(ctx)
	var row acceptanceVerificationAttempt
	err := db.Where("project_id = ? AND review_id = ? AND id = ?", projectID, reviewID, attemptID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return biz.EvidenceFile{}, biz.NotFound
	}
	if err != nil {
		return biz.EvidenceFile{}, err
	}
	i := slices.IndexFunc(row.Files, func(f evidenceFile) bool { return f.ID == id })
	if i < 0 {
		return biz.EvidenceFile{}, biz.NotFound
	}
	var file acceptanceVerificationFile
	if err := db.Where("attempt_id = ? AND id = ?", attemptID, id).Take(&file).Error; err != nil {
		return biz.EvidenceFile{}, err
	}
	out := row.Files[i].entity()
	out.Data = file.Data
	return out, nil
}
