-- +goose Up
CREATE TABLE word_game_chapter_examples (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    chapter_id uuid NOT NULL REFERENCES word_game_chapters (id) ON DELETE CASCADE,
    ordinal    smallint NOT NULL,
    text       text NOT NULL,
    audio_key  text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (chapter_id, ordinal)
);

-- +goose Down
DROP TABLE IF EXISTS word_game_chapter_examples;
