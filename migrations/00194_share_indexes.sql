-- +goose Up
CREATE INDEX publication_drafts_publisher_id_idx ON publication_drafts (publisher_id);
CREATE INDEX publication_drafts_test_run_id_idx ON publication_drafts (test_run_id);
CREATE INDEX finding_publication_drafts_publisher_id_idx ON finding_publication_drafts (publisher_id);
CREATE INDEX finding_publication_drafts_finding_id_idx ON finding_publication_drafts (finding_id);
CREATE INDEX share_links_test_run_id_idx ON share_links (test_run_id);
CREATE INDEX share_links_publisher_id_idx ON share_links (publisher_id);
CREATE INDEX finding_share_links_finding_id_idx ON finding_share_links (finding_id);
CREATE INDEX finding_share_links_publisher_id_idx ON finding_share_links (publisher_id);
CREATE INDEX finding_share_links_related_run_id_idx ON finding_share_links (related_run_id);

-- +goose Down
DROP INDEX publication_drafts_publisher_id_idx;
DROP INDEX publication_drafts_test_run_id_idx;
DROP INDEX finding_publication_drafts_publisher_id_idx;
DROP INDEX finding_publication_drafts_finding_id_idx;
DROP INDEX share_links_test_run_id_idx;
DROP INDEX share_links_publisher_id_idx;
DROP INDEX finding_share_links_finding_id_idx;
DROP INDEX finding_share_links_publisher_id_idx;
DROP INDEX finding_share_links_related_run_id_idx;
