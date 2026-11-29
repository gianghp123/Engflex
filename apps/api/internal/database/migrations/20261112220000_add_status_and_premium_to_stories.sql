-- +goose Up
ALTER TABLE stories ADD COLUMN status text NOT NULL DEFAULT 'draft'
    CONSTRAINT chk_stories_status CHECK (status IN ('draft', 'published'));
-- is_premium was removed; all published stories are free.
UPDATE stories SET status = 'published';

-- +goose Down
ALTER TABLE stories DROP COLUMN IF EXISTS is_premium;
ALTER TABLE stories DROP COLUMN IF EXISTS status;
