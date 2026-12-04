-- +goose Up
-- Trial duration settings were removed in the free-only rewrite.

-- +goose Down
DROP TABLE IF EXISTS trial_settings;
