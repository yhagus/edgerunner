-- +goose Up
-- Schedules that prepare Progress Report drafts of an Acceptance Review.
CREATE TABLE report_schedules (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    template text NOT NULL,
    cron text NOT NULL,
    time_zone text NOT NULL,
    enabled boolean NOT NULL,
    suspended_reason text NOT NULL DEFAULT '',
    -- The user drafts are prepared for, NULL after the account was deleted.
    owner_id uuid REFERENCES users(id) ON DELETE SET NULL,
    next_run_at timestamptz,
    -- A due time that a worker took, with the ID its draft has or will get.
    pending_report_id uuid,
    pending_due_at timestamptz,
    pending_since timestamptz,
    last_due_at timestamptz,
    last_outcome text NOT NULL DEFAULT '' CHECK (last_outcome IN ('', 'prepared', 'failed')),
    last_reason text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    version integer NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE,
    UNIQUE (project_id, review_id, template),
    CHECK (enabled = (next_run_at IS NOT NULL)),
    CHECK (suspended_reason = '' OR NOT enabled),
    CHECK ((pending_report_id IS NULL) = (pending_due_at IS NULL) AND (pending_report_id IS NULL) = (pending_since IS NULL))
);
CREATE INDEX report_schedules_owner_idx ON report_schedules (owner_id);
CREATE INDEX report_schedules_due_idx ON report_schedules (next_run_at) WHERE enabled;
CREATE INDEX report_schedules_pending_idx ON report_schedules (id) WHERE pending_report_id IS NOT NULL;

ALTER TABLE acceptance_reports
    ADD COLUMN schedule_id uuid REFERENCES report_schedules(id) ON DELETE SET NULL,
    ADD COLUMN scheduled_for timestamptz;
-- A schedule has one draft for each due time.
CREATE UNIQUE INDEX acceptance_reports_occurrence_idx ON acceptance_reports (schedule_id, scheduled_for);

-- +goose Down
ALTER TABLE acceptance_reports DROP COLUMN schedule_id, DROP COLUMN scheduled_for;
DROP TABLE report_schedules;
