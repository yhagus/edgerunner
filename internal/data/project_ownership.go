package data

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"edgerunner/internal/biz"
)

// eligibleOwners selects the users who can own a Project: those with an active
// account whose roles grant biz.ProjectOwnerRequirements.
func eligibleOwners(db *gorm.DB) *gorm.DB {
	required := biz.ProjectOwnerRequirements()
	return db.Model(&user{}).Where("deactivated_at IS NULL").
		Where(`(SELECT COUNT(DISTINCT permission) FROM user_roles JOIN role_permissions USING (role_id)
			WHERE user_id = users.id AND permission IN ?) = ?`, required, len(required))
}

// transferRecipients selects the members of the Project who can own it.
func transferRecipients(db *gorm.DB, projectID string) *gorm.DB {
	return eligibleOwners(db).Where("EXISTS (SELECT FROM project_members WHERE project_id = ? AND user_id = users.id)", projectID)
}

// TransferRecipients implements biz.ProjectMemberRepo.
func (s *Store) TransferRecipients(ctx context.Context, projectID, search string, limit int) ([]biz.User, error) {
	return findUsers(transferRecipients(s.db.WithContext(ctx), projectID), search, limit)
}

// TransferProject implements biz.ProjectMemberRepo.
func (s *Store) TransferProject(ctx context.Context, projectID, ownerID, recipientID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockUsers(tx, ownerID, recipientID); err != nil {
			return err
		}
		if err := lockOwnedProject(tx, "NO KEY UPDATE", projectID, ownerID); err != nil {
			return err
		}
		if err := requireRecipient(transferRecipients(tx, projectID), recipientID); err != nil {
			return err
		}
		return changeOwner(tx, projectID, ownerID, recipientID)
	})
}

// RecoveryRecipients implements biz.ProjectMemberRepo.
func (s *Store) RecoveryRecipients(ctx context.Context, search string, limit int) ([]biz.User, error) {
	return findUsers(eligibleOwners(s.db.WithContext(ctx)), search, limit)
}

// RecoverProject implements biz.ProjectMemberRepo.
func (s *Store) RecoverProject(ctx context.Context, projectID, recipientID string) (string, error) {
	var formerOwnerID string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var seen, current project
		if err := tx.Select("owner_id").Where("id = ?", projectID).Take(&seen).Error; err != nil {
			return projectError(err)
		}
		users := []string{recipientID}
		if seen.OwnerID != nil {
			users = append(users, *seen.OwnerID)
		}
		if err := lockUsers(tx, users...); err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "NO KEY UPDATE"}).Select("owner_id").Where("id = ?", projectID).Take(&current).Error; err != nil {
			return projectError(err)
		}
		formerOwnerID = value(current.OwnerID)
		if formerOwnerID != "" {
			// Another owner than before the locks got the Project just now.
			if formerOwnerID != value(seen.OwnerID) {
				return biz.ProjectHasOwner
			}
			var active int64
			if err := tx.Model(&user{}).Where("id = ? AND deactivated_at IS NULL", formerOwnerID).Count(&active).Error; err != nil {
				return err
			}
			if active > 0 {
				return biz.ProjectHasOwner
			}
		}
		if err := requireRecipient(eligibleOwners(tx), recipientID); err != nil {
			return err
		}
		return changeOwner(tx, projectID, formerOwnerID, recipientID)
	})
	return formerOwnerID, err
}

// lockUsers keeps the accounts, their roles and what those grant as they are
// until tx ends. Take it before the Project: deleting an account holds the user
// and then waits for the Projects that it owns. Unknown IDs are left out.
func lockUsers(tx *gorm.DB, ids ...string) error {
	share := clause.Locking{Strength: "SHARE"}
	var locked []string
	if err := tx.Model(&user{}).Clauses(share).Where("id IN ?", ids).Order("id").Pluck("id", &locked).Error; err != nil {
		return err
	}
	return tx.Model(&role{}).Clauses(share).Where("id IN (SELECT role_id FROM user_roles WHERE user_id IN ?)", ids).
		Order("id").Pluck("id", &locked).Error
}

// requireRecipient returns ProjectRecipientIneligible unless the user is among
// those that eligible selects.
func requireRecipient(eligible *gorm.DB, userID string) error {
	var count int64
	if err := eligible.Where("id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return biz.ProjectRecipientIneligible
	}
	return nil
}

// changeOwner gives the Project, whose row tx has locked, to newOwnerID. The
// former owner, if any, becomes a member.
func changeOwner(tx *gorm.DB, projectID, formerOwnerID, newOwnerID string) error {
	if err := tx.Where("project_id = ? AND user_id = ?", projectID, newOwnerID).Delete(&projectMember{}).Error; err != nil {
		return err
	}
	if err := tx.Model(&project{}).Where("id = ?", projectID).Update("owner_id", newOwnerID).Error; err != nil {
		return err
	}
	if formerOwnerID == "" {
		return nil
	}
	return tx.Create(&projectMember{ProjectID: projectID, UserID: formerOwnerID}).Error
}
