-- +goose Up
ALTER TABLE user_vocabulary
    DROP COLUMN IF EXISTS mastered,
    DROP COLUMN IF EXISTS interval_days,
    DROP COLUMN IF EXISTS review_count,
    ADD COLUMN IF NOT EXISTS state text NOT NULL DEFAULT 'new',
    ADD COLUMN IF NOT EXISTS stability double precision NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS difficulty double precision NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS reps integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS lapses integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS remaining_steps integer NOT NULL DEFAULT 0,
    -- encountered_form shipped in the pushed create-migration after some
    -- environments had already applied the older rendition; reconcile here
    -- so every env converges without re-running recorded versions.
    ADD COLUMN IF NOT EXISTS encountered_form text;

ALTER TABLE user_vocabulary DROP CONSTRAINT IF EXISTS chk_user_vocabulary_state;
ALTER TABLE user_vocabulary
    ADD CONSTRAINT chk_user_vocabulary_state
    CHECK (state IN ('new', 'learning', 'review', 'relearning'));

-- +goose Down
ALTER TABLE user_vocabulary DROP CONSTRAINT IF EXISTS chk_user_vocabulary_state;
ALTER TABLE user_vocabulary
    DROP COLUMN IF EXISTS remaining_steps,
    DROP COLUMN IF EXISTS lapses,
    DROP COLUMN IF EXISTS reps,
    DROP COLUMN IF EXISTS difficulty,
    DROP COLUMN IF EXISTS stability,
    DROP COLUMN IF EXISTS state,
    ADD COLUMN IF NOT EXISTS review_count integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS interval_days integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS mastered boolean NOT NULL DEFAULT false;
