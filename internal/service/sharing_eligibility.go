package service

import (
	"context"
	"slices"

	v1 "edgerunner/api/project/v1"
	"edgerunner/internal/biz"
)

// sharingEligibility checks the current Project policy and caller's membership
// on every request. It does not create a draft or grant recipient access.
func sharingEligibility(ctx context.Context, projects biz.ProjectRepo, projectID string, required ...string) (*v1.SharingEligibility, error) {
	projectsFound, err := projects.Projects(ctx, projectID)
	if err != nil {
		return nil, err
	}
	settings := projectsFound[0].SharingSettings
	_, access := CurrentProject(ctx)
	user := Current(ctx).Profile
	reason := ""
	switch {
	case access.Relationship != biz.ProjectOwner && access.Relationship != biz.ProjectMember:
		reason = "not_project_member"
	case !settings.Enabled:
		reason = "sharing_disabled"
	case access.Relationship != biz.ProjectOwner && (!settings.QAEngineersMayPublish || !slices.ContainsFunc(user.Roles, func(r biz.Role) bool { return r.IsSystem && r.Name == biz.RoleQAEngineer })):
		reason = "publisher_not_permitted"
	default:
		for _, permission := range required {
			if !access.May(permission) {
				reason = "related_resource_forbidden"
				break
			}
		}
	}
	return &v1.SharingEligibility{Eligible: reason == "", Reason: reason}, nil
}
