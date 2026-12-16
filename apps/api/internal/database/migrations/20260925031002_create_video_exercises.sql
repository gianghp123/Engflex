-- +goose Up
CREATE TABLE video_exercises (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug          text NOT NULL,
    category_id   uuid REFERENCES video_categories (id) ON DELETE SET NULL,
    title         text NOT NULL,
    description   text NOT NULL DEFAULT '',
    video_url     text NOT NULL,
    thumbnail_url text,
    cefr_level    text CONSTRAINT chk_video_exercises_cefr_level
        CHECK (cefr_level IN ('A1', 'A2', 'B1', 'B2', 'C1', 'C2')),
    duration      double precision,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    -- Archived, not destroyed (B6): a video with no attempts yet soft-
    -- deletes instead of cascading away its transcripts/bookmarks/comments/
    -- deck-item links. The slug uniqueness excludes archived rows.
    deleted_at    timestamptz
);
CREATE INDEX idx_video_exercises_category_id ON video_exercises (category_id);
CREATE UNIQUE INDEX uq_video_exercises_slug ON video_exercises (slug) WHERE deleted_at IS NULL;
CREATE INDEX idx_video_exercises_deleted_at ON video_exercises (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS video_exercises;
