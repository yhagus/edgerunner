-- +goose Up
CREATE TABLE tracked_repositories (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name text NOT NULL,
    remote_url text NOT NULL,
    -- RESTRICT: a credential in use cannot be deleted.
    git_credential_id uuid REFERENCES git_credentials(id) ON DELETE RESTRICT,
    ssh_host_key text NOT NULL DEFAULT '',
    -- State of the last successful sync.
    default_branch text NOT NULL DEFAULT '',
    last_synced_commit text NOT NULL DEFAULT '',
    last_synced_at timestamptz,
    -- Outcome of the last finished sync, with an error code when it failed.
    sync_status text NOT NULL DEFAULT 'pending' CHECK (sync_status IN ('pending', 'synced', 'failed')),
    sync_error text NOT NULL DEFAULT '',
    -- The sync in progress: requested, then claimed by one worker, which
    -- keeps moving the lease.
    sync_requested_at timestamptz,
    sync_started_at timestamptz,
    sync_lease_until timestamptz,
    sync_token uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, name)
);
CREATE INDEX tracked_repositories_git_credential_id ON tracked_repositories (git_credential_id);

-- +goose Down
DROP TABLE tracked_repositories;
