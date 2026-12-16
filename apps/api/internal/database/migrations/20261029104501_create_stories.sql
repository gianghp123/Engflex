-- +goose Up
CREATE TABLE stories (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug             text NOT NULL,
    title            text NOT NULL,
    title_vietnamese text,
    cefr_level       text CONSTRAINT chk_stories_cefr_level
        CHECK (cefr_level IN ('A1', 'A2', 'B1', 'B2', 'C1', 'C2')),
    topic            text NOT NULL DEFAULT 'general',
    thumbnail_url    text,
    audio_url        text NOT NULL,
    duration         double precision NOT NULL DEFAULT 0,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    -- Archived, not destroyed (B5): stories have no attempts concept, so
    -- delete always archives — sentences/bookmarks/comments survive. The
    -- slug uniqueness excludes archived rows so the slug is reusable.
    deleted_at       timestamptz
);
CREATE INDEX idx_stories_cefr ON stories (cefr_level);
CREATE UNIQUE INDEX uq_stories_slug ON stories (slug) WHERE deleted_at IS NULL;
CREATE INDEX idx_stories_topic ON stories (topic);
CREATE INDEX idx_stories_deleted_at ON stories (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS stories;
