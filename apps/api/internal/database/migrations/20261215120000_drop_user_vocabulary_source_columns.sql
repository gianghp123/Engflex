-- +goose Up
-- The word-provenance feature is removed: user_vocabulary no longer records
-- where a term came from (lesson/conversation/video/story) or which exact
-- source row. The source chips, the hub source filter, and the "custom
-- additions" stat are gone with it; the personal note and the FSRS state
-- remain the row's payload.
ALTER TABLE user_vocabulary
    DROP CONSTRAINT IF EXISTS chk_user_vocabulary_source_type;
ALTER TABLE user_vocabulary
    DROP COLUMN IF EXISTS source_type,
    DROP COLUMN IF EXISTS source_id;

-- +goose Down
ALTER TABLE user_vocabulary
    ADD COLUMN source_type text,
    ADD COLUMN source_id uuid;
-- The CHECK constraint and NOT NULL are not restored: the rows saved while
-- the columns were gone carry no provenance, so re-adding them would fail.
