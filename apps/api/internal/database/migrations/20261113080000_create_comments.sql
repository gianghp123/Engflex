-- +goose Up
-- Exclusive arc: one real FK per commentable kind.
CREATE TABLE comments (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lesson_id         uuid REFERENCES lessons (id) ON DELETE CASCADE,
    video_exercise_id uuid REFERENCES video_exercises (id) ON DELETE CASCADE,
    story_id          uuid REFERENCES stories (id) ON DELETE CASCADE,
    exam_test_id      uuid REFERENCES exam_tests (id) ON DELETE CASCADE,
    user_id           text NOT NULL,
    parent_id         uuid REFERENCES comments (id) ON DELETE CASCADE,
    body              text NOT NULL CONSTRAINT chk_comments_body
        CHECK (char_length(btrim(body)) BETWEEN 1 AND 2000),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    deleted_at        timestamptz,
    CONSTRAINT chk_comments_one_target
        CHECK (num_nonnulls(lesson_id, video_exercise_id, story_id, exam_test_id) = 1),
    CONSTRAINT chk_comments_not_own_parent
        CHECK (parent_id IS DISTINCT FROM id)
);

CREATE INDEX idx_comments_lesson_thread ON comments (lesson_id, created_at DESC)
    WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE INDEX idx_comments_video_thread ON comments (video_exercise_id, created_at DESC)
    WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE INDEX idx_comments_story_thread ON comments (story_id, created_at DESC)
    WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE INDEX idx_comments_exam_thread ON comments (exam_test_id, created_at DESC)
    WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE INDEX idx_comments_lesson_id ON comments (lesson_id) WHERE lesson_id IS NOT NULL;
CREATE INDEX idx_comments_video_exercise_id ON comments (video_exercise_id) WHERE video_exercise_id IS NOT NULL;
CREATE INDEX idx_comments_story_id ON comments (story_id) WHERE story_id IS NOT NULL;
CREATE INDEX idx_comments_exam_test_id ON comments (exam_test_id) WHERE exam_test_id IS NOT NULL;
CREATE INDEX idx_comments_replies ON comments (parent_id, created_at)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS comments;
