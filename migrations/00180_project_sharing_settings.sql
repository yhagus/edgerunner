-- +goose Up
ALTER TABLE projects
    ADD COLUMN sharing_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN sharing_qa_engineers boolean NOT NULL DEFAULT true,
    ADD COLUMN sharing_require_passwords boolean NOT NULL DEFAULT false,
    ADD COLUMN sharing_default_expiry_days integer NOT NULL DEFAULT 7,
    ADD COLUMN sharing_max_expiry_days integer NOT NULL DEFAULT 90,
    ADD COLUMN sharing_allow_permanent boolean NOT NULL DEFAULT false,
    ADD COLUMN sharing_allow_evidence boolean NOT NULL DEFAULT true,
    ADD COLUMN sharing_allow_downloads boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE projects DROP COLUMN sharing_enabled, DROP COLUMN sharing_qa_engineers,
    DROP COLUMN sharing_require_passwords, DROP COLUMN sharing_default_expiry_days,
    DROP COLUMN sharing_max_expiry_days, DROP COLUMN sharing_allow_permanent,
    DROP COLUMN sharing_allow_evidence, DROP COLUMN sharing_allow_downloads;
