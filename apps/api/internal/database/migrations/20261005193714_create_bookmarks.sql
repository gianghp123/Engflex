-- +goose Up
-- Exclusive arc: exactly one target FK per row. The story FK is added in
-- 20261201121000 because stories is created later than bookmarks.
CREATE TABLE bookmarks (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           text NOT NULL,
    lesson_id         uuid REFERENCES lessons (id) ON DELETE CASCADE,
    video_exercise_id uuid REFERENCES video_exercises (id) ON DELETE CASCADE,
    story_id          uuid,
    note              text,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_bookmarks_one_target
        CHECK (num_nonnulls(lesson_id, video_exercise_id, story_id) = 1)
);

CREATE UNIQUE INDEX uq_bookmarks_lesson
    ON bookmarks (user_id, lesson_id) WHERE lesson_id IS NOT NULL;
CREATE UNIQUE INDEX uq_bookmarks_video
    ON bookmarks (user_id, video_exercise_id) WHERE video_exercise_id IS NOT NULL;
CREATE UNIQUE INDEX uq_bookmarks_story
    ON bookmarks (user_id, story_id) WHERE story_id IS NOT NULL;

CREATE INDEX idx_bookmarks_user_created ON bookmarks (user_id, created_at DESC);
CREATE INDEX idx_bookmarks_lesson_id ON bookmarks (lesson_id) WHERE lesson_id IS NOT NULL;
CREATE INDEX idx_bookmarks_video_exercise_id ON bookmarks (video_exercise_id) WHERE video_exercise_id IS NOT NULL;
CREATE INDEX idx_bookmarks_story_id ON bookmarks (story_id) WHERE story_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS bookmarks;
