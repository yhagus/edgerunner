-- +goose Up
ALTER TABLE projects ADD COLUMN brand_organization_name text NOT NULL DEFAULT '', ADD COLUMN brand_accent_color text NOT NULL DEFAULT '', ADD COLUMN brand_footer text NOT NULL DEFAULT '', ADD COLUMN brand_confidentiality_notice text NOT NULL DEFAULT '', ADD COLUMN brand_logo_data_url text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE projects DROP COLUMN brand_organization_name, DROP COLUMN brand_accent_color, DROP COLUMN brand_footer, DROP COLUMN brand_confidentiality_notice, DROP COLUMN brand_logo_data_url;
