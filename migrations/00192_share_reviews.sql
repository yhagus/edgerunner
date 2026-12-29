-- +goose Up
ALTER TABLE share_links ADD COLUMN download_count bigint NOT NULL DEFAULT 0;
ALTER TABLE finding_share_links ADD COLUMN download_count bigint NOT NULL DEFAULT 0;
ALTER TABLE publication_drafts ADD COLUMN audience text NOT NULL DEFAULT '', DROP CONSTRAINT publication_drafts_pkey, ADD PRIMARY KEY (project_id,test_run_id,publisher_id,audience);
ALTER TABLE finding_publication_drafts ADD COLUMN audience text NOT NULL DEFAULT '', DROP CONSTRAINT finding_publication_drafts_pkey, ADD PRIMARY KEY (project_id,finding_id,publisher_id,audience);

-- +goose Down
DELETE FROM finding_publication_drafts WHERE audience <> '';
ALTER TABLE finding_publication_drafts DROP COLUMN audience, ADD PRIMARY KEY (project_id,finding_id,publisher_id);
DELETE FROM publication_drafts WHERE audience <> '';
ALTER TABLE publication_drafts DROP COLUMN audience, ADD PRIMARY KEY (project_id,test_run_id,publisher_id);
ALTER TABLE finding_share_links DROP COLUMN download_count;
ALTER TABLE share_links DROP COLUMN download_count;
