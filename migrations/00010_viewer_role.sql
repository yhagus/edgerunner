-- The viewer role replaces the former user role: its accounts keep their
-- membership and any extra grants, and gain the read-only permissions. New
-- installations have no roles yet, so nothing changes; the seed creates them.

-- +goose Up
-- viewer becomes the name of a system role, so a custom role gives it up.
UPDATE roles SET name = 'viewer-custom', updated_at = now()
WHERE name = 'viewer' AND NOT is_system;

UPDATE roles SET name = 'viewer', description = 'Read-only access to Projects and their results', updated_at = now()
WHERE name = 'user' AND is_system;

INSERT INTO role_permissions (role_id, permission)
SELECT roles.id, permission
FROM roles, unnest(ARRAY[
    'projects:read', 'tracked_repositories:read', 'target_environments:read', 'environment_secrets:read',
    'chat_threads:read', 'qa_assets:read', 'run_presets:read', 'scheduled_runs:read', 'test_runs:read',
    'browser_auth_states:read', 'qa_findings:read'
]) AS permission
WHERE roles.name = 'viewer' AND roles.is_system
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM role_permissions
USING roles
WHERE roles.id = role_id AND roles.name = 'viewer' AND roles.is_system
    AND permission IN (
        'projects:read', 'tracked_repositories:read', 'target_environments:read', 'environment_secrets:read',
        'chat_threads:read', 'qa_assets:read', 'run_presets:read', 'scheduled_runs:read', 'test_runs:read',
        'browser_auth_states:read', 'qa_findings:read'
    );

-- user becomes the name of a system role again, so a custom role gives it up.
UPDATE roles SET name = 'user-custom', updated_at = now()
WHERE name = 'user' AND NOT is_system;

UPDATE roles SET name = 'user', description = '', updated_at = now()
WHERE name = 'viewer' AND is_system;

UPDATE roles SET name = 'viewer', updated_at = now()
WHERE name = 'viewer-custom' AND NOT is_system;
