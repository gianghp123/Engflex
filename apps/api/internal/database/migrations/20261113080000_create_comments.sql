-- +goose Up
-- Polymorphic like bookmarks: one table serves every commentable kind, keyed
-- by (content_type, content_id). 'exam' is commentable but not bookmarkable,
-- so this CHECK is deliberately wider than the bookmarks one.
CREATE TABLE comments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    content_type text NOT NULL CONSTRAINT chk_comments_content_type
        CHECK (content_type IN ('lesson', 'video', 'story', 'exam')),
    content_id   uuid NOT NULL,
    user_id      text NOT NULL,
    -- Replies cascade with their root. Depth is capped at one level by the
    -- service, not here: the FK alone would happily nest forever.
    parent_id    uuid REFERENCES comments (id) ON DELETE CASCADE,
    body         text NOT NULL CONSTRAINT chk_comments_body
        CHECK (char_length(btrim(body)) BETWEEN 1 AND 2000),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);

-- The thread listing reads roots only, newest first; replies are fetched per
-- root. Both indexes are partial on the same predicates the queries use.
CREATE INDEX idx_comments_thread ON comments (content_type, content_id, created_at DESC)
    WHERE parent_id IS NULL AND deleted_at IS NULL;
CREATE INDEX idx_comments_replies ON comments (parent_id, created_at)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS comments;
