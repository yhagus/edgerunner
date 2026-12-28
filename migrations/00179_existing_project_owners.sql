-- +goose Up
-- Keeps accounts and what they may do as they are until the end. Taken first,
-- because deleting an account holds the user and then waits for its Projects.
LOCK TABLE users, user_roles, role_permissions IN SHARE MODE;

-- Projects from before ownership go to their creators, whom only the audit
-- records name. These were written if possible and never checked, so a Project
-- gets an owner only when every record of its creation names the same user, and
-- that user can own Projects: the account is active and its roles grant what
-- biz.ProjectOwnerRequirements lists. Everything else is left to an
-- administrator. A Project that was given to somebody once and lost them since
-- does not go back to its creator.
WITH evidence AS (
    SELECT target_id, (array_agg(actor_id))[1] AS creator_id
    FROM audit_events
    WHERE action = 'project.create' AND outcome = 'success'
    GROUP BY target_id
    HAVING count(DISTINCT actor_id) = 1 AND count(actor_id) = count(*)
)
UPDATE projects SET owner_id = users.id
FROM evidence JOIN users ON users.id = evidence.creator_id
-- target_id is any text, so the ID of the Project is what gets converted.
WHERE projects.owner_id IS NULL AND evidence.target_id = projects.id::text
    AND users.deactivated_at IS NULL
    AND (SELECT count(DISTINCT permission) FROM user_roles JOIN role_permissions USING (role_id)
        WHERE user_id = users.id AND permission IN ('projects:create', 'projects:update', 'projects:delete')) = 3
    AND NOT EXISTS (SELECT FROM audit_events AS given
        WHERE given.action IN ('project.transfer', 'project.recover') AND given.outcome = 'success'
            AND given.target_type = 'project' AND given.target_id = projects.id::text);

-- An owner is never a member as well.
DELETE FROM project_members USING projects
WHERE projects.id = project_id AND projects.owner_id = user_id;

-- What the schedules of users without access launched would be refused each
-- time. They stay disabled after an invitation, until somebody enables them. This
-- also gives up a due time that a worker was handling. Queued Test Runs and turns
-- are checked before they start.
UPDATE scheduled_runs SET enabled = false, suspended_reason = 'OWNER_WITHOUT_ACCESS', next_run_at = NULL,
    pending_run_id = NULL, pending_due_at = NULL, pending_since = NULL, updated_at = now(), version = version + 1
WHERE enabled AND owner_id IS NOT NULL
    AND NOT EXISTS (SELECT FROM projects WHERE projects.id = project_id AND projects.owner_id = scheduled_runs.owner_id)
    AND NOT EXISTS (SELECT FROM project_members WHERE project_members.project_id = scheduled_runs.project_id AND user_id = scheduled_runs.owner_id);

-- +goose Down
-- Changes no owner and no member: those that Up assigned look the same as those
-- that users chose since. Schedules stay suspended, for the reason that the
-- release before knows.
UPDATE scheduled_runs SET suspended_reason = 'OWNER_REMOVED' WHERE suspended_reason = 'OWNER_WITHOUT_ACCESS';
