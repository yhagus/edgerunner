-- +goose Up
-- What the agent suggested to a user that repository changes may affect. A
-- suggestion changes no result.
CREATE TABLE acceptance_change_impacts (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    requirement_id uuid NOT NULL,
    criterion_id uuid NOT NULL,
    wording_revision integer NOT NULL,
    reason text NOT NULL,
    changes jsonb NOT NULL,
    proposed_by uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    proposed_at timestamptz NOT NULL,
    UNIQUE (review_id, criterion_id, wording_revision, proposed_by),
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_change_impacts_review_idx ON acceptance_change_impacts (project_id, review_id);
CREATE INDEX acceptance_change_impacts_proposed_by_idx ON acceptance_change_impacts (proposed_by);

-- QA's authorization to run checks again. Its creator owns what it starts.
CREATE TABLE acceptance_check_rules (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    environment_id uuid REFERENCES target_environments(id) ON DELETE SET NULL,
    environment_name text NOT NULL,
    -- The authorized criteria, each in one wording.
    criteria jsonb NOT NULL,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_by_name text NOT NULL,
    created_at timestamptz NOT NULL,
    revoked_by uuid REFERENCES users(id) ON DELETE SET NULL,
    revoked_by_name text NOT NULL DEFAULT '',
    revoked_at timestamptz,
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_check_rules_review_idx ON acceptance_check_rules (project_id, review_id);
CREATE INDEX acceptance_check_rules_environment_idx ON acceptance_check_rules (environment_id);
CREATE INDEX acceptance_check_rules_created_by_idx ON acceptance_check_rules (created_by);
CREATE INDEX acceptance_check_rules_revoked_by_idx ON acceptance_check_rules (revoked_by);

-- The Test Runs that rules started. The ID is that of the run, which stays on
-- record when the run is gone.
CREATE TABLE acceptance_automatic_checks (
    id uuid PRIMARY KEY,
    rule_id uuid NOT NULL REFERENCES acceptance_check_rules(id) ON DELETE CASCADE,
    criterion_ids jsonb NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX acceptance_automatic_checks_rule_idx ON acceptance_automatic_checks (rule_id);

-- +goose Down
DROP TABLE acceptance_automatic_checks;
DROP TABLE acceptance_check_rules;
DROP TABLE acceptance_change_impacts;
