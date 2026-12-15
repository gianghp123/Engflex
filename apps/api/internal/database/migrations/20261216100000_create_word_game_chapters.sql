-- +goose Up
CREATE TABLE word_game_chapters (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ord            integer NOT NULL UNIQUE,
    world          integer NOT NULL,
    text           text NOT NULL,
    type           text NOT NULL CHECK (type IN ('word', 'phrase', 'idiom')),
    ipa            text NOT NULL DEFAULT '',
    meaning        text NOT NULL DEFAULT '',
    frequency_rank integer NOT NULL DEFAULT 0,
    difficulty     numeric(6,3) NOT NULL DEFAULT 0,
    word_audio_key text NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_word_game_chapters_world ON word_game_chapters (world, ord);

-- +goose Down
DROP TABLE IF EXISTS word_game_chapters;
