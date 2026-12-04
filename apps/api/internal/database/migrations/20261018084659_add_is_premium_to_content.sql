-- +goose Up
-- Content premium gating was removed: every published item is available to
-- every authenticated user. This tombstone keeps goose's version chain
-- resettable; Down drops the old columns.

-- +goose Down
ALTER TABLE lessons DROP COLUMN IF EXISTS is_premium;
ALTER TABLE scenarios DROP COLUMN IF EXISTS is_premium;
ALTER TABLE video_exercises DROP COLUMN IF EXISTS is_premium;
ALTER TABLE vocabulary_items DROP COLUMN IF EXISTS is_premium;
ALTER TABLE vocabulary_decks DROP COLUMN IF EXISTS is_premium;
