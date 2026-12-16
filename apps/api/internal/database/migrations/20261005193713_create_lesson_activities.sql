-- +goose Up
CREATE TABLE lesson_activities (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lesson_id    uuid NOT NULL REFERENCES lessons (id) ON DELETE CASCADE,
    part_number  int NOT NULL,
    type         text NOT NULL CONSTRAINT chk_lesson_activities_type
        CHECK (type IN ('reading', 'listening', 'writing', 'speaking')),
    title        text NOT NULL,
    description  text NOT NULL DEFAULT '',
    skill_focus  text NOT NULL DEFAULT '',
    duration_min int NOT NULL DEFAULT 0,
    config       jsonb NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    -- Archived, not destroyed: a learner's past attempt may still reference
    -- this row (attempt_activity_states, attempts.activity_ids), so a hard
    -- delete would cascade away their saved answers. Soft-delete keeps the
    -- row; the in-progress-attempt guard stays at the service layer since
    -- this UPDATE never trips an FK. part_number uniqueness excludes
    -- archived rows so it can be reused.
    deleted_at   timestamptz
);
CREATE UNIQUE INDEX uq_lesson_activities_lesson_part
    ON lesson_activities (lesson_id, part_number) WHERE deleted_at IS NULL;
CREATE INDEX idx_lesson_activities_deleted_at
    ON lesson_activities (deleted_at) WHERE deleted_at IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS lesson_activities;
