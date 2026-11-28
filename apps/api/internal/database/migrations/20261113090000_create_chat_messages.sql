-- +goose Up
-- One community room for now. `room` carries a default rather than being
-- omitted so splitting into several rooms later needs no migration.
CREATE TABLE chat_messages (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    room       text NOT NULL DEFAULT 'global',
    user_id    text NOT NULL,
    body       text NOT NULL CONSTRAINT chk_chat_messages_body
        CHECK (char_length(btrim(body)) BETWEEN 1 AND 2000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);

-- Serves both the boot warm (newest N) and cursor scrollback. id breaks
-- created_at ties so paging cannot skip or repeat a message.
CREATE INDEX idx_chat_messages_room_created
    ON chat_messages (room, created_at DESC, id DESC) WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS chat_messages;
