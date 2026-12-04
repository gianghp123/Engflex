-- +goose Up
ALTER TABLE stories ADD COLUMN status text NOT NULL DEFAULT 'draft'
    CONSTRAINT chk_stories_status CHECK (status IN ('draft', 'published'));
-- is_premium was removed; all published stories are free.
UPDATE stories SET status = 'published';

CREATE INDEX idx_stories_status_level_created
    ON stories (status, cefr_level, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_stories_status_level_created;
ALTER TABLE stories DROP COLUMN IF EXISTS is_premium;
ALTER TABLE stories DROP COLUMN IF EXISTS status;
