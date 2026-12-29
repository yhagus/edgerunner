-- +goose Up
ALTER TABLE publication_drafts ADD COLUMN working_evidence text NOT NULL DEFAULT '', ADD COLUMN evidence_review text NOT NULL DEFAULT '';
ALTER TABLE finding_publication_drafts ADD COLUMN working_evidence text NOT NULL DEFAULT '', ADD COLUMN evidence_review text NOT NULL DEFAULT '';

ALTER TABLE finding_publication_drafts ADD COLUMN reviewed_source_version integer NOT NULL DEFAULT 0;

-- Every publication owns distinct copies. Retention retries physical removal.
-- +goose StatementBegin
CREATE FUNCTION release_share_gallery() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' OR NEW.revoked OR NEW.report IS DISTINCT FROM OLD.report THEN
        UPDATE artifacts SET expires_at = 'epoch'::timestamptz
        WHERE owner_type = 'shared_report' AND id IN
          (SELECT value::uuid FROM jsonb_array_elements_text(coalesce(OLD.report->'screenshots','[]') || coalesce(OLD.report->'videos','[]')));
    ELSIF NEW.expires_at IS DISTINCT FROM OLD.expires_at THEN
        UPDATE artifacts SET expires_at = NEW.expires_at
        WHERE owner_type = 'shared_report' AND id IN
          (SELECT value::uuid FROM jsonb_array_elements_text(coalesce(OLD.report->'screenshots','[]') || coalesce(OLD.report->'videos','[]')));
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER share_gallery AFTER UPDATE OF revoked, expires_at, report OR DELETE ON share_links
FOR EACH ROW EXECUTE FUNCTION release_share_gallery();
CREATE TRIGGER finding_gallery AFTER UPDATE OF revoked, expires_at, report OR DELETE ON finding_share_links
FOR EACH ROW EXECUTE FUNCTION release_share_gallery();

-- +goose Down
ALTER TABLE finding_publication_drafts DROP COLUMN reviewed_source_version;
DROP TRIGGER finding_gallery ON finding_share_links;
DROP TRIGGER share_gallery ON share_links;
DROP FUNCTION release_share_gallery();
ALTER TABLE finding_publication_drafts DROP COLUMN working_evidence, DROP COLUMN evidence_review;
ALTER TABLE publication_drafts DROP COLUMN working_evidence, DROP COLUMN evidence_review;
