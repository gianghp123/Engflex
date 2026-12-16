-- +goose Up
CREATE TABLE exam_tests (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id uuid NOT NULL REFERENCES exam_categories (id) ON DELETE RESTRICT,
    source_key  text NOT NULL,
    slug        text NOT NULL,
    title       text NOT NULL,
    content     jsonb NOT NULL CONSTRAINT chk_exam_tests_content_object
        CHECK (jsonb_typeof(content) = 'object'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    -- Archived, not destroyed (B7): an exam test with no attempts yet
    -- soft-deletes instead of cascading away its comments. The source_key/
    -- slug uniqueness excludes archived rows so both are reusable.
    deleted_at  timestamptz
);
CREATE INDEX idx_exam_tests_category_id ON exam_tests (category_id);
CREATE UNIQUE INDEX uq_exam_tests_source_key ON exam_tests (source_key) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uq_exam_tests_slug ON exam_tests (slug) WHERE deleted_at IS NULL;
CREATE INDEX idx_exam_tests_deleted_at ON exam_tests (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS exam_tests;
