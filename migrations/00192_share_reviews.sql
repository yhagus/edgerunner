-- +goose Up
ALTER TABLE share_links ADD COLUMN download_count bigint NOT NULL DEFAULT 0;
ALTER TABLE finding_share_links ADD COLUMN download_count bigint NOT NULL DEFAULT 0;
ALTER TABLE publication_drafts ADD COLUMN audience text NOT NULL DEFAULT '', DROP CONSTRAINT publication_drafts_pkey, ADD PRIMARY KEY (project_id,test_run_id,publisher_id,audience);
ALTER TABLE finding_publication_drafts ADD COLUMN audience text NOT NULL DEFAULT '', DROP CONSTRAINT finding_publication_drafts_pkey, ADD PRIMARY KEY (project_id,finding_id,publisher_id,audience);

-- Reopen existing links from their own frozen text. Earlier reports omitted
-- private result identifiers, so those selections need a fresh review.
INSERT INTO publication_drafts
    (audience, project_id, test_run_id, publisher_id, internal_name, revision,
     title, summary, limitations, recommendation, qa_notes, template, show_results, hidden_sections_json)
SELECT snapshot_id, project_id, test_run_id, publisher_id, internal_name, gen_random_uuid()::text,
       coalesce(report->>'Title',''), coalesce(report->>'Summary',''),
       coalesce(report->>'Limitations',''), coalesce(report->>'Recommendation',''),
       coalesce(report->>'QANotes',''), 'custom', coalesce((report->>'ShowResults')::boolean,false),
       to_json(array_remove(ARRAY[
           CASE WHEN (report->>'HideSummary')::boolean THEN 'summary' END,
           CASE WHEN (report->>'HideDuration')::boolean THEN 'duration' END,
           CASE WHEN (report->>'HideQANotes')::boolean THEN 'qa_notes' END
       ],NULL))::text
FROM share_links WHERE NOT revoked;

INSERT INTO finding_publication_drafts
    (audience, project_id, finding_id, publisher_id, revision, content)
SELECT snapshot_id, project_id, finding_id, publisher_id, gen_random_uuid()::text,
       jsonb_build_object('InternalName', internal_name, 'Title', report->>'title',
           'Description', report->>'description', 'Steps', report->'steps',
           'Environment', report->>'environment', 'Expected', report->>'expected',
           'Actual', report->>'actual', 'RelatedRunID', related_run_id)
FROM finding_share_links WHERE NOT revoked;

-- +goose Down
DELETE FROM finding_publication_drafts WHERE audience <> '';
ALTER TABLE finding_publication_drafts DROP COLUMN audience, ADD PRIMARY KEY (project_id,finding_id,publisher_id);
DELETE FROM publication_drafts WHERE audience <> '';
ALTER TABLE publication_drafts DROP COLUMN audience, ADD PRIMARY KEY (project_id,test_run_id,publisher_id);
ALTER TABLE finding_share_links DROP COLUMN download_count;
ALTER TABLE share_links DROP COLUMN download_count;
