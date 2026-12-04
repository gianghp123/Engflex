-- +goose Up
ALTER TABLE scenarios ADD COLUMN status text NOT NULL DEFAULT 'draft'
    CONSTRAINT chk_scenarios_status CHECK (status IN ('draft', 'published'));
-- Preserve current visibility: everything seeded before this migration was
-- already live for learners, so backfill it published. Only rows an admin
-- creates from here on start as draft.
UPDATE scenarios SET status = 'published';

CREATE INDEX idx_scenarios_status_level_created
    ON scenarios (status, cefr_level, created_at DESC);
CREATE INDEX idx_scenarios_topic_status_created
    ON scenarios (topic_id, status, created_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_scenarios_topic_status_created;
DROP INDEX IF EXISTS idx_scenarios_status_level_created;
ALTER TABLE scenarios DROP COLUMN status;
