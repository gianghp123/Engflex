-- +goose Up
-- Reconciles environments that applied the pre-dictionary rendition of
-- create_vocabulary_items (20261005193721). That file was edited in place to
-- add definition_vi and make cefr nullable; the deployed database had already
-- recorded the old shape (no definition_vi, cefr NOT NULL) and goose tracks
-- versions, not shapes, so it would never re-apply. Idempotent everywhere:
-- environments built from the current file already have both.
ALTER TABLE vocabulary_items
    ADD COLUMN IF NOT EXISTS definition_vi text NOT NULL DEFAULT '';
ALTER TABLE vocabulary_items
    ALTER COLUMN cefr DROP NOT NULL;

-- +goose Down
-- Restoring NOT NULL fails while any row has a NULL cefr; a genuine rollback
-- must settle those rows first. definition_vi drops cleanly.
ALTER TABLE vocabulary_items
    ALTER COLUMN cefr SET NOT NULL;
ALTER TABLE vocabulary_items
    DROP COLUMN IF EXISTS definition_vi;
