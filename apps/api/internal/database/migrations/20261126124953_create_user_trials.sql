-- +goose Up
-- The trial lifecycle was removed in the free-only rewrite. This tombstone
-- keeps the goose version chain resettable; Down drops the old table.

-- +goose Down
DROP TABLE IF EXISTS user_trials;
