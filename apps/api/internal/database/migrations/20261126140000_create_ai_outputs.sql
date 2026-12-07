-- +goose Up
CREATE TABLE ai_outputs (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         text NOT NULL,
    attempt_id      uuid NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
    kind            text NOT NULL
                    CHECK (kind IN ('exam_review', 'writing_review', 'study_plan')),
    language        text NOT NULL DEFAULT 'English',
    schema_version  integer NOT NULL DEFAULT 1 CHECK (schema_version > 0),
    payload         jsonb NOT NULL,
    credits_charged integer NOT NULL DEFAULT 0 CHECK (credits_charged >= 0),
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_ai_outputs_attempt_kind_language UNIQUE (attempt_id, kind, language)
);
CREATE INDEX idx_ai_outputs_user_created ON ai_outputs (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS ai_outputs;
