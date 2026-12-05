-- +goose Up
CREATE TABLE attempt_activity_states (
    attempt_id  uuid NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
    activity_id uuid NOT NULL REFERENCES lesson_activities (id) ON DELETE CASCADE,
    state       jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id, activity_id)
);
CREATE INDEX idx_attempt_activity_states_activity
    ON attempt_activity_states (activity_id);

-- +goose Down
DROP TABLE IF EXISTS attempt_activity_states;
