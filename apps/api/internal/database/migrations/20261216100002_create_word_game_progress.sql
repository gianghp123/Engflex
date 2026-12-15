-- +goose Up
-- user_id is the Clerk subject with no FK (matches user_vocabulary /
-- user_settings / attempts). chapter_order references the global chapter ord.
CREATE TABLE word_game_progress (
    user_id         text NOT NULL,
    chapter_order   integer NOT NULL REFERENCES word_game_chapters (ord) ON DELETE CASCADE,
    run_attempts    integer NOT NULL DEFAULT 0 CHECK (run_attempts >= 0),
    run_correct     integer NOT NULL DEFAULT 0 CHECK (run_correct BETWEEN 0 AND 5),
    run_score_sum   numeric(8,2) NOT NULL DEFAULT 0 CHECK (run_score_sum >= 0),
    run_best_score  numeric(5,2) NOT NULL DEFAULT 0 CHECK (run_best_score >= 0),
    stars           smallint CHECK (stars IS NULL OR stars BETWEEN 1 AND 3),
    best_avg_score  numeric(5,2),
    best_score      numeric(5,2),
    total_attempts  integer NOT NULL DEFAULT 0 CHECK (total_attempts >= 0),
    first_passed_at timestamptz,
    last_passed_at  timestamptz,
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, chapter_order)
);

-- +goose Down
DROP TABLE IF EXISTS word_game_progress;
