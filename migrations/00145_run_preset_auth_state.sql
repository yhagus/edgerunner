-- +goose Up
ALTER TABLE run_presets
    -- The Browser Auth State that the runs start with. The label stays when the
    -- state is deleted: such a preset cannot be launched, because its runs
    -- would be signed out.
    ADD COLUMN auth_state_id uuid REFERENCES browser_auth_states(id) ON DELETE SET NULL,
    ADD COLUMN auth_state_label text NOT NULL DEFAULT '';
CREATE INDEX run_presets_auth_state_idx ON run_presets (auth_state_id) WHERE auth_state_id IS NOT NULL;

-- +goose Down
ALTER TABLE run_presets DROP COLUMN auth_state_id, DROP COLUMN auth_state_label;
