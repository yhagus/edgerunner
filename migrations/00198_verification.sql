-- +goose Up
-- Delivery and verification records of a review. Rows are never changed: a
-- mistake is corrected by a further one.
CREATE TABLE acceptance_delivery_updates (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    requirement_id uuid NOT NULL,
    status text NOT NULL CHECK (status IN ('awaiting_delivery', 'partially_delivered', 'delivered')),
    representative text NOT NULL,
    reported_on date NOT NULL,
    note text NOT NULL,
    recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
    recorded_by_name text NOT NULL,
    recorded_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_delivery_updates_review_idx ON acceptance_delivery_updates (project_id, review_id, id);
CREATE INDEX acceptance_delivery_updates_recorded_by_idx ON acceptance_delivery_updates (recorded_by);

CREATE TABLE acceptance_verification_attempts (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    requirement_id uuid NOT NULL,
    criterion_id uuid NOT NULL,
    criterion_text text NOT NULL,
    wording_revision integer NOT NULL,
    agreement_revision integer NOT NULL,
    delivery_status text NOT NULL,
    result text NOT NULL CHECK (result IN ('met', 'failed', 'blocked', 'incomplete')),
    observer text NOT NULL,
    observed_on date NOT NULL,
    observation text NOT NULL,
    -- IDs, names, types and sizes, in the order given.
    files jsonb NOT NULL,
    corrects_id uuid REFERENCES acceptance_verification_attempts(id) ON DELETE CASCADE,
    source_id uuid REFERENCES acceptance_verification_attempts(id) ON DELETE CASCADE,
    recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
    recorded_by_name text NOT NULL,
    recorded_at timestamptz NOT NULL,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_verification_attempts_review_idx ON acceptance_verification_attempts (project_id, review_id, id);
CREATE INDEX acceptance_verification_attempts_requirement_idx ON acceptance_verification_attempts (project_id, requirement_id);
CREATE INDEX acceptance_verification_attempts_corrects_idx ON acceptance_verification_attempts (corrects_id);
CREATE INDEX acceptance_verification_attempts_source_idx ON acceptance_verification_attempts (source_id);
CREATE INDEX acceptance_verification_attempts_recorded_by_idx ON acceptance_verification_attempts (recorded_by);

-- The bytes of the supporting documents, apart from chat attachments.
CREATE TABLE acceptance_verification_files (
    attempt_id uuid NOT NULL REFERENCES acceptance_verification_attempts(id) ON DELETE CASCADE,
    id uuid PRIMARY KEY,
    data bytea NOT NULL
);

CREATE INDEX acceptance_verification_files_attempt_idx ON acceptance_verification_files (attempt_id);

-- QA's confirmation of an attempt's result, at most one.
CREATE TABLE acceptance_verification_confirmations (
    attempt_id uuid PRIMARY KEY REFERENCES acceptance_verification_attempts(id) ON DELETE CASCADE,
    confirmed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    confirmed_by_name text NOT NULL,
    confirmed_at timestamptz NOT NULL
);
CREATE INDEX acceptance_verification_confirmations_confirmed_by_idx ON acceptance_verification_confirmations (confirmed_by);

-- +goose Down
DROP TABLE acceptance_verification_confirmations;
DROP TABLE acceptance_verification_files;
DROP TABLE acceptance_verification_attempts;
DROP TABLE acceptance_delivery_updates;
