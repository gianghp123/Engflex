-- +goose Up
-- FSRS scheduling parameters move out of hardcoded library defaults into the
-- learner's central settings row: desired retention and the maximum interval
-- cap. Bounds mirror common.MinRequestRetention/MaxRequestRetention and
-- common.MinMaximumInterval/MaxMaximumInterval (guarded by limits tests).
ALTER TABLE user_settings
    ADD COLUMN request_retention numeric(3,2) NOT NULL DEFAULT 0.90
        CHECK (request_retention BETWEEN 0.70 AND 0.99),
    ADD COLUMN maximum_interval integer NOT NULL DEFAULT 36500
        CHECK (maximum_interval BETWEEN 1 AND 36500);

-- +goose Down
ALTER TABLE user_settings
    DROP COLUMN IF EXISTS maximum_interval,
    DROP COLUMN IF EXISTS request_retention;
