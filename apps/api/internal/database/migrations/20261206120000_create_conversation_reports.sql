-- +goose Up
-- User-submitted post-session failure reports. conversation_id deliberately
-- has no FK: Finalize deletes empty conversations, but the report (and the
-- usage-event audit row it may lead to) must survive.
CREATE TABLE conversation_reports (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           text        NOT NULL,
    conversation_id   uuid        NOT NULL,
    client_event_id   text        NOT NULL,
    category          text        NOT NULL
                                  CHECK (category IN ('session_error','audio_problem','billing','other')),
    message           text        NOT NULL CHECK (char_length(message) BETWEEN 1 AND 2000),
    client_error_code text        NOT NULL DEFAULT '' CHECK (char_length(client_error_code) <= 120),
    status            text        NOT NULL DEFAULT 'open'
                                  CHECK (status IN ('open','resolved','dismissed')),
    admin_note        text        NOT NULL DEFAULT '' CHECK (char_length(admin_note) <= 2000),
    refunded_credits  integer     NOT NULL DEFAULT 0 CHECK (refunded_credits >= 0),
    resolved_by       text,
    resolved_at       timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, client_event_id)
);
CREATE INDEX idx_conversation_reports_status_created
    ON conversation_reports (status, created_at DESC);
CREATE INDEX idx_conversation_reports_conversation
    ON conversation_reports (conversation_id);

-- +goose Down
DROP TABLE IF EXISTS conversation_reports;
