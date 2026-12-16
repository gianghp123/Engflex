-- +goose Up
ALTER TABLE usage_counters
    ADD COLUMN granted integer NOT NULL DEFAULT 0 CHECK (granted >= 0);

-- +goose Down
ALTER TABLE usage_counters DROP COLUMN granted;
