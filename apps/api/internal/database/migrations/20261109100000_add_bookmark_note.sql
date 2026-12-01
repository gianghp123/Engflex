-- +goose Up
-- note is part of create_bookmarks after the exclusive-arc rewrite.
ALTER TABLE bookmarks ADD COLUMN IF NOT EXISTS note text;

-- +goose Down
-- The column belongs to the base bookmarks table now; dropping it here would
-- leave the rewritten base table incomplete. The table drop owns its removal.
SELECT 1;
