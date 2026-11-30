-- +goose Up
-- Per-turn coaching records. Feedback is turn-scoped: turn_id is the FK,
-- the unique key is the turn, and deleting a conversation (or a turn)
-- cascades. user_id is denormalized so "all my feedback" and "delete my
-- data" stay answerable without a join.
--
-- Language is the resolved English name of the locale the prose was
-- generated in ('' = the default English brief). analysis_count counts
-- actual LLM generations for this turn; cache hits never increment it.
-- text_hash is the source text the coaching was generated from: a corrected
-- transcript keeps the same turn id but changes the text, so the hash
-- invalidates the cache.
CREATE TABLE feedbacks (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        text NOT NULL,
    turn_id        uuid NOT NULL REFERENCES conversation_turns (id) ON DELETE CASCADE,
    payload        jsonb NOT NULL,
    language       text    NOT NULL DEFAULT '',
    analysis_count integer NOT NULL DEFAULT 0 CHECK (analysis_count >= 0),
    text_hash      text    NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_feedbacks_turn UNIQUE (turn_id)
);

-- A future speech-progress report asks "which feedback has a speech block?".
-- GIN makes that a cheap containment query rather than a sequential scan.
CREATE INDEX idx_feedbacks_payload ON feedbacks USING GIN (payload);

CREATE INDEX idx_feedbacks_user_id ON feedbacks (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS feedbacks;
