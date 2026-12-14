-- +goose Up
CREATE TABLE user_settings (
    user_id         text PRIMARY KEY,
    new_per_day     integer NOT NULL DEFAULT 20 CHECK (new_per_day BETWEEN 5 AND 100),
    reviews_per_day integer NOT NULL DEFAULT 100 CHECK (reviews_per_day BETWEEN 10 AND 500),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS user_settings;
