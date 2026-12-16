-- +goose Up
CREATE TABLE lessons (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        text NOT NULL,
    title       text NOT NULL,
    section_id  uuid NOT NULL REFERENCES lesson_sections (id) ON DELETE RESTRICT,
    cefr_level  text NOT NULL CONSTRAINT chk_lessons_cefr_level
        CHECK (cefr_level IN ('A1', 'A2', 'B1', 'B2', 'C1', 'C2')),
    description text NOT NULL DEFAULT '',
    details     jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    -- Archived, not destroyed (B4): a lesson with no attempts yet soft-
    -- deletes instead of cascading away its activities/bookmarks/comments.
    -- The slug uniqueness excludes archived rows so the slug is reusable.
    deleted_at  timestamptz
);
CREATE UNIQUE INDEX uq_lessons_slug ON lessons (slug) WHERE deleted_at IS NULL;
CREATE INDEX idx_lessons_section_created ON lessons (section_id, created_at);
CREATE INDEX idx_lessons_deleted_at ON lessons (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS lessons;
