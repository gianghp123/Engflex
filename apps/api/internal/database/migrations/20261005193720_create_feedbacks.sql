-- +goose Up
-- Global per-subject coaching records. Polymorphic by design: subject_type
-- names what the row is about and subject_id points at it, with no foreign
-- key. user_id is denormalized so "all my feedback" and "delete my data"
-- stay answerable. There is deliberately no `type` column: the
-- subject-to-product mapping is a product invariant (spec D18).
--
-- subject_id is uuid rather than text: the subject is always a row id and
-- every subject_type today is a uuid-keyed table. Text here made the
-- transcript read's `conversation_turns.id = feedbacks.subject_id` join
-- fail with "operator does not exist: uuid = text" (SQLSTATE 42883), which
-- GORM surfaces as an empty transcript rather than an error.
CREATE TABLE feedbacks (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      text NOT NULL,
    subject_type text NOT NULL,
    subject_id   uuid NOT NULL,
    payload      jsonb NOT NULL,
    -- Language is the resolved English name of the locale the prose was
    -- generated in ('' = the default English brief). analysis_count counts
    -- actual LLM generations for this subject; cache hits never increment it.
    -- text_hash is the source text the coaching was generated from: a
    -- corrected transcript keeps the same turn id but changes the text, so
    -- the hash invalidates the cache.
    language       text    NOT NULL DEFAULT '',
    analysis_count integer NOT NULL DEFAULT 0 CHECK (analysis_count >= 0),
    text_hash      text    NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_feedbacks_subject UNIQUE (subject_type, subject_id)
);

-- A future speech-progress report asks "which feedback has a speech block?".
-- GIN makes that a cheap containment query rather than a sequential scan.
CREATE INDEX idx_feedbacks_payload ON feedbacks USING GIN (payload);

CREATE INDEX idx_feedbacks_user_id ON feedbacks (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS feedbacks;
