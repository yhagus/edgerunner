-- +goose Up
-- Keep the original run even when its summary was excluded from the report.
ALTER TABLE finding_share_links ADD COLUMN origin_run_id text NOT NULL DEFAULT '';
UPDATE finding_share_links l SET origin_run_id = coalesce(f.test_run->>'id', '')
FROM qa_findings f WHERE f.id = l.finding_id;
CREATE INDEX finding_share_links_origin_run_idx ON finding_share_links(project_id, origin_run_id);

-- +goose Down
DROP INDEX finding_share_links_origin_run_idx;
ALTER TABLE finding_share_links DROP COLUMN origin_run_id;
