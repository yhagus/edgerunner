package biz

import "context"

// PermissionLaunchRun lets a user launch Test Runs.
const PermissionLaunchRun = "test_runs:create"

// PermissionCancelRun lets a user cancel their Test Runs.
const PermissionCancelRun = "test_runs:cancel"

// CheckControl returns nil if user may do to the run what permission is about,
// and Forbidden otherwise. user has the permissions that they hold in the
// Project of the run now: see NewProjectAccess.
//
// Every way for a person to control a run is decided here. Only the Test Run
// Owner may, whatever anybody else's role is, and nobody once their account is
// gone. The agent and the platform end runs without asking.
func (r TestRun) CheckControl(user Profile, permission string) error {
	if r.LaunchedBy.ID == "" || r.LaunchedBy.ID != user.ID || !user.May(permission) {
		return Forbidden
	}
	return nil
}

// ControllableBy reports whether user may control the run in any way, whether
// or not it is still going on.
func (r TestRun) ControllableBy(user Profile) bool {
	return r.CheckControl(user, PermissionCancelRun) == nil || r.CheckControl(user, PermissionTakeover) == nil
}

// findControlled returns a run of the Project for user to do what permission is
// about. It returns NotFound or the error of CheckControl.
func (uc TestRunUsecase) findControlled(ctx context.Context, user Profile, projectID, id, permission string) (TestRun, error) {
	run, err := uc.Find(ctx, projectID, id)
	if err == nil {
		err = run.CheckControl(user, permission)
	}
	if err != nil {
		return TestRun{}, err
	}
	return run, nil
}
