-- +goose Up
-- Admin authoring needs a half-written test to exist without a learner
-- being able to open it. Everything already in the table arrived through
-- the validated import scripts, so it is published by definition.
ALTER TABLE exam_tests ADD COLUMN status text NOT NULL DEFAULT 'draft'
    CONSTRAINT chk_exam_tests_status CHECK (status IN ('draft', 'published'));
UPDATE exam_tests SET status = 'published';

-- source_key and slug are both unique, and the import scripts set them
-- from Study4 ids without ON CONFLICT — import_toeic.py exits outright on
-- a unique violation. Namespacing admin rows means a later re-import of
-- the same source can never collide with something an admin typed.
ALTER TABLE exam_tests ADD COLUMN origin text NOT NULL DEFAULT 'import'
    CONSTRAINT chk_exam_tests_origin CHECK (origin IN ('import', 'admin'));
ALTER TABLE exam_tests ADD CONSTRAINT chk_exam_tests_admin_source_key
    CHECK (origin <> 'admin' OR source_key LIKE 'admin:%');

-- The learner-facing listing filters on both columns together.
CREATE INDEX idx_exam_tests_category_status ON exam_tests (category_id, status);

-- +goose Down
DROP INDEX IF EXISTS idx_exam_tests_category_status;
ALTER TABLE exam_tests DROP CONSTRAINT IF EXISTS chk_exam_tests_admin_source_key;
ALTER TABLE exam_tests DROP COLUMN IF EXISTS origin;
ALTER TABLE exam_tests DROP COLUMN IF EXISTS status;
