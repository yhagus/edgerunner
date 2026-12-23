-- +goose Up
-- Stored files: Test Artifacts and Chat Thread transcripts. The bytes live in
-- the artifact store under storage_key.
CREATE TABLE artifacts (
    id uuid PRIMARY KEY,
    kind text NOT NULL,
    name text NOT NULL,
    content_type text NOT NULL,
    byte_size bigint NOT NULL CHECK (byte_size >= 0),
    -- The driver that holds the bytes, local or s3, and their key there.
    driver text NOT NULL,
    storage_key text NOT NULL UNIQUE,
    -- The record this artifact belongs to, such as ('test_run', its ID). Not a
    -- foreign key: a row must outlive its owner until its bytes are deleted,
    -- because it is the only record of where they are.
    owner_type text,
    owner_id uuid,
    -- Set on the other files of a multi-file report: the artifact of its
    -- index page. Not a foreign key, because rows are deleted one by one.
    report_id uuid,
    created_at timestamptz NOT NULL,
    -- NULL until every byte is stored. Unpublished artifacts are not served.
    published_at timestamptz,
    -- NULL keeps the artifact until it is deleted explicitly.
    expires_at timestamptz,
    CHECK ((owner_type IS NULL) = (owner_id IS NULL)),
    -- An upload that never finishes is cleaned up like an expired artifact.
    CHECK (published_at IS NOT NULL OR expires_at IS NOT NULL)
);
CREATE INDEX artifacts_owner_idx ON artifacts (owner_type, owner_id) WHERE owner_id IS NOT NULL;
CREATE UNIQUE INDEX artifacts_report_idx ON artifacts (report_id, name) WHERE report_id IS NOT NULL;
CREATE INDEX artifacts_expiry_idx ON artifacts (expires_at, id) WHERE expires_at IS NOT NULL;

-- +goose Down
-- Leaves the stored bytes in place: delete them from the artifact store too.
DROP TABLE artifacts;
