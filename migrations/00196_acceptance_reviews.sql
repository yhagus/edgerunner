-- +goose Up
CREATE TABLE acceptance_reviews (
    id uuid PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name text NOT NULL,
    release_version text NOT NULL,
    phase text NOT NULL,
    -- Separates parallel releases. Empty is the Project's main sequence.
    delivery_sequence text NOT NULL,
    delivery_order integer NOT NULL CHECK (delivery_order >= 1),
    -- The scope while the review is a draft. Once confirmed, the latest
    -- agreement holds the scope.
    draft jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    -- Counts the changes, so that simultaneous ones don't mix.
    version integer NOT NULL,
    -- For the foreign key that keeps what belongs to a review in its Project.
    UNIQUE (project_id, id)
);
CREATE INDEX acceptance_reviews_delivery_idx ON acceptance_reviews (project_id, delivery_sequence, delivery_order);

-- The confirmed Agreed Scope of a review. Rows are never changed: revision 1 is
-- the original agreement.
CREATE TABLE acceptance_agreements (
    project_id uuid NOT NULL,
    review_id uuid NOT NULL,
    revision integer NOT NULL CHECK (revision >= 1),
    scope jsonb NOT NULL,
    confirmed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    confirmed_by_name text NOT NULL,
    confirmed_at timestamptz NOT NULL,
    PRIMARY KEY (review_id, revision),
    FOREIGN KEY (project_id, review_id) REFERENCES acceptance_reviews (project_id, id) ON DELETE CASCADE
);
CREATE INDEX acceptance_agreements_confirmed_by_idx ON acceptance_agreements (confirmed_by);

-- +goose Down
DROP TABLE acceptance_agreements;
DROP TABLE acceptance_reviews;
