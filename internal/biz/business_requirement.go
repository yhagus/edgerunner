package biz

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Limits of the requirement library. business_requirement.proto repeats those
// of a request.
const (
	maxAreaName               = 100 // characters
	maxRequirementReference   = 64
	maxRequirementTitle       = 200
	maxRequirementDescription = 10_000
	maxCriteria               = 50
	maxCriterionText          = 2000
	// requirementUpdateAttempts is how often a change starts over because
	// another one was faster.
	requirementUpdateAttempts = 5
)

// BusinessArea groups related Business Requirements of a Project.
type BusinessArea struct {
	ID, ProjectID, Name  string
	CreatedAt, UpdatedAt time.Time
}

// BusinessRequirement is an outcome the business needs, in the library of a
// Project. Its ID, Reference and the IDs of its Criteria stay the same through
// edits. Its texts are untrusted plain text.
type BusinessRequirement struct {
	ID, ProjectID string
	// Area has only the ID and, when read, the Name.
	Area BusinessArea
	// Reference is the permanent Requirement Reference, unique in the Project
	// ignoring case.
	Reference, Title, Description string
	Priority                      BusinessPriority
	Criteria                      []AcceptanceCriterion
	// Source and Basis say where an imported requirement comes from and whether
	// the source states it. Both are empty for one written by hand, and no edit
	// changes them.
	Source               string
	Basis                SuggestionBasis
	CreatedAt, UpdatedAt time.Time
	// Version counts the changes.
	Version int
}

// AcceptanceCriterion is an observable condition of a Business Requirement.
type AcceptanceCriterion struct {
	ID, Text string
	// Mandatory criteria all have to be met for the requirement to be met.
	Mandatory bool
	// WordingRevision is set in an Agreed Scope only: the agreement revision
	// that last changed the Text, or the title or description of the
	// requirement. A verification of an earlier wording does not apply.
	WordingRevision int
}

// BusinessPriority says how important a Business Requirement is to operating
// the business.
type BusinessPriority string

// The priorities.
const (
	PriorityEssential BusinessPriority = "essential"
	PriorityImportant BusinessPriority = "important"
	PriorityDesirable BusinessPriority = "desirable"
)

var businessPriorities = []BusinessPriority{PriorityEssential, PriorityImportant, PriorityDesirable}

// BusinessRequirementFilter selects requirements. Empty fields match every one.
type BusinessRequirementFilter struct {
	AreaID   string
	Priority BusinessPriority
	// Search is a part of the reference or title, ignoring case.
	Search string
}

// BusinessRequirementPatch lists the changes to a requirement; nil fields stay
// as they are. A criterion without an ID is a new one.
type BusinessRequirementPatch struct {
	AreaID, Title, Description *string
	Priority                   *BusinessPriority
	Criteria                   *[]AcceptanceCriterion
}

// BusinessRequirementRepo stores the requirement library of Projects. What
// belongs to another Project is NotFound.
type BusinessRequirementRepo interface {
	// BusinessAreas returns the areas of a Project by name.
	BusinessAreas(ctx context.Context, projectID string) ([]BusinessArea, error)
	BusinessArea(ctx context.Context, projectID, id string) (BusinessArea, error)
	// InsertBusinessArea returns BusinessAreaNameTaken for a name the Project
	// has.
	InsertBusinessArea(ctx context.Context, a BusinessArea) error
	// RenameBusinessArea stores the name and update time of a.
	RenameBusinessArea(ctx context.Context, a BusinessArea) error

	// BusinessRequirements returns a page of a Project's requirements by
	// reference, with the number of all that match.
	BusinessRequirements(ctx context.Context, projectID string, filter BusinessRequirementFilter, offset, limit int) ([]BusinessRequirement, int, error)
	BusinessRequirement(ctx context.Context, projectID, id string) (BusinessRequirement, error)
	// InsertBusinessRequirement generates a Reference when r has none. It
	// returns RequirementReferenceTaken for one the Project has.
	InsertBusinessRequirement(ctx context.Context, r BusinessRequirement) error
	// UpdateBusinessRequirement replaces all but the reference of the
	// requirement with that of r. ok is false, and nothing stored, when it is
	// not the version of r any more.
	UpdateBusinessRequirement(ctx context.Context, r BusinessRequirement) (ok bool, err error)
}

// BusinessRequirementUsecase manages the requirement library of Projects.
type BusinessRequirementUsecase struct {
	Repo  BusinessRequirementRepo
	Audit *Auditor
}

// CreateArea adds a Business Area to a Project.
func (uc BusinessRequirementUsecase) CreateArea(ctx context.Context, projectID, name string) (a BusinessArea, err error) {
	event := projectEvent(AuditBusinessAreaCreate, TargetBusinessArea, projectID, "")
	defer func() {
		event.TargetID = a.ID
		uc.Audit.Result(ctx, event, err)
	}()
	name, err = areaName(name)
	if err != nil {
		return BusinessArea{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return BusinessArea{}, err
	}
	now := databaseNow()
	area := BusinessArea{ID: id.String(), ProjectID: projectID, Name: name, CreatedAt: now, UpdatedAt: now}
	if err := uc.Repo.InsertBusinessArea(ctx, area); err != nil {
		return BusinessArea{}, err
	}
	return area, nil
}

// RenameArea changes the name of a Business Area.
func (uc BusinessRequirementUsecase) RenameArea(ctx context.Context, projectID, id, name string) (_ BusinessArea, err error) {
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditBusinessAreaUpdate, TargetBusinessArea, projectID, id), err)
	}()
	area, err := uc.Repo.BusinessArea(ctx, projectID, id)
	if err != nil {
		return BusinessArea{}, err
	}
	if area.Name, err = areaName(name); err != nil {
		return BusinessArea{}, err
	}
	area.UpdatedAt = databaseNow()
	if err := uc.Repo.RenameBusinessArea(ctx, area); err != nil {
		return BusinessArea{}, err
	}
	return area, nil
}

// Create adds a requirement to a Project. An empty reference generates one; in
// has to set the area, title and priority.
func (uc BusinessRequirementUsecase) Create(ctx context.Context, projectID, reference string, in BusinessRequirementPatch) (_ BusinessRequirement, err error) {
	r := BusinessRequirement{ProjectID: projectID, Reference: singleLine(reference), Version: 1}
	defer func() {
		uc.Audit.Result(ctx, projectEvent(AuditBusinessRequirementCreate, TargetBusinessRequirement, projectID, r.ID), err)
	}()
	if utf8.RuneCountInString(r.Reference) > maxRequirementReference {
		return BusinessRequirement{}, invalidRequirement("reference", fmt.Sprintf("Must have at most %d characters", maxRequirementReference))
	}
	if in.AreaID == nil || in.Title == nil || in.Priority == nil {
		return BusinessRequirement{}, invalidRequirement("title", "A requirement needs a Business Area, title and priority")
	}
	if err := uc.apply(ctx, &r, in); err != nil {
		return BusinessRequirement{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return BusinessRequirement{}, err
	}
	r.ID, r.CreatedAt = id.String(), databaseNow()
	r.UpdatedAt = r.CreatedAt
	if err := uc.Repo.InsertBusinessRequirement(ctx, r); err != nil {
		return BusinessRequirement{}, err
	}
	return uc.Repo.BusinessRequirement(ctx, projectID, r.ID)
}

// Update applies patch to a requirement.
func (uc BusinessRequirementUsecase) Update(ctx context.Context, projectID, id string, patch BusinessRequirementPatch) (_ BusinessRequirement, err error) {
	event := projectEvent(AuditBusinessRequirementUpdate, TargetBusinessRequirement, projectID, id)
	event.Details["changed"] = setFields(patchField{"business_area", patch.AreaID != nil}, patchField{"title", patch.Title != nil},
		patchField{"description", patch.Description != nil}, patchField{"priority", patch.Priority != nil}, patchField{"criteria", patch.Criteria != nil})
	defer func() { uc.Audit.Result(ctx, event, err) }()
	for range requirementUpdateAttempts {
		r, err := uc.Repo.BusinessRequirement(ctx, projectID, id)
		if err != nil {
			return BusinessRequirement{}, err
		}
		if err := uc.apply(ctx, &r, patch); err != nil {
			return BusinessRequirement{}, err
		}
		r.UpdatedAt = databaseNow()
		saved, err := uc.Repo.UpdateBusinessRequirement(ctx, r)
		if err != nil {
			return BusinessRequirement{}, err
		}
		if saved {
			return uc.Repo.BusinessRequirement(ctx, projectID, id)
		}
	}
	return BusinessRequirement{}, Unavailable
}

// apply changes r as patch says.
func (uc BusinessRequirementUsecase) apply(ctx context.Context, r *BusinessRequirement, patch BusinessRequirementPatch) error {
	if patch.Title != nil {
		r.Title = singleLine(*patch.Title)
		if r.Title == "" || utf8.RuneCountInString(r.Title) > maxRequirementTitle {
			return invalidRequirement("title", fmt.Sprintf("Must have between 1 and %d visible characters", maxRequirementTitle))
		}
	}
	if patch.Description != nil {
		r.Description = strings.TrimSpace(cleanText(*patch.Description))
		if utf8.RuneCountInString(r.Description) > maxRequirementDescription {
			return invalidRequirement("description", fmt.Sprintf("Must have at most %d characters", maxRequirementDescription))
		}
	}
	if patch.Priority != nil {
		if !slices.Contains(businessPriorities, *patch.Priority) {
			return invalidRequirement("priority", "Must be essential, important or desirable")
		}
		r.Priority = *patch.Priority
	}
	if patch.Criteria != nil {
		criteria, err := reviseCriteria(r.Criteria, *patch.Criteria)
		if err != nil {
			return err
		}
		r.Criteria = criteria
	}
	if patch.AreaID == nil {
		return nil
	}
	area, err := uc.Repo.BusinessArea(ctx, r.ProjectID, *patch.AreaID)
	if errors.Is(err, NotFound) {
		return invalidRequirement("businessAreaId", "Must be a Business Area of the Project")
	}
	if err != nil {
		return err
	}
	r.Area = area
	return nil
}

// reviseCriteria returns next as the criteria that replace current. A criterion
// keeps only an ID that the requirement already has, and new ones get one.
func reviseCriteria(current, next []AcceptanceCriterion) ([]AcceptanceCriterion, error) {
	if len(next) > maxCriteria {
		return nil, invalidRequirement("criteria", fmt.Sprintf("Must have at most %d criteria", maxCriteria))
	}
	known := make(map[string]bool, len(current))
	for _, c := range current {
		known[c.ID] = true
	}
	revised := make([]AcceptanceCriterion, len(next))
	for i, c := range next {
		field := "criteria." + strconv.Itoa(i)
		c.Text = strings.TrimSpace(cleanText(c.Text))
		if c.Text == "" || utf8.RuneCountInString(c.Text) > maxCriterionText {
			return nil, invalidRequirement(field+".text", fmt.Sprintf("Must have between 1 and %d visible characters", maxCriterionText))
		}
		switch {
		case c.ID == "":
			id, err := uuid.NewV7()
			if err != nil {
				return nil, err
			}
			c.ID = id.String()
		case !known[c.ID]:
			return nil, invalidRequirement(field+".id", "Must be empty or a criterion of this requirement, named once")
		default:
			delete(known, c.ID)
		}
		revised[i] = c
	}
	return revised, nil
}

// singleLine returns text as one line without invisible characters or
// repeated spaces.
func singleLine(text string) string { return strings.Join(strings.Fields(cleanText(text)), " ") }

func areaName(name string) (string, error) {
	name = singleLine(name)
	if name == "" || utf8.RuneCountInString(name) > maxAreaName {
		return "", invalidRequirement("name", fmt.Sprintf("Must have between 1 and %d visible characters", maxAreaName))
	}
	return name, nil
}

func invalidRequirement(field, reason string) error {
	return &InvalidField{Code: InvalidBusinessRequirement, Field: field, Reason: reason}
}
