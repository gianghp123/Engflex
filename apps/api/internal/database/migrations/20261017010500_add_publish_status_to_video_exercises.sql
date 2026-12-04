-- +goose Up
ALTER TABLE video_exercises ADD COLUMN status text NOT NULL DEFAULT 'draft'
    CONSTRAINT chk_video_exercises_status CHECK (status IN ('draft', 'published'));
-- Preserve current visibility: everything seeded before this migration was
-- already live for learners, so backfill it published. Only rows an admin
-- creates from here on start as draft.
UPDATE video_exercises SET status = 'published';

CREATE INDEX idx_video_exercises_status_level_category
    ON video_exercises (status, cefr_level, category_id);

-- +goose Down
DROP INDEX IF EXISTS idx_video_exercises_status_level_category;
ALTER TABLE video_exercises DROP COLUMN status;
