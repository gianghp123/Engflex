-- +goose Up
-- Close pre-existing duplicate active rows (possible only through the old
-- concurrent-create race) before creating the partial unique index. Keep the
-- newest active row per user; older live rows keep their history as ended.
WITH ranked AS (
    SELECT id,
           row_number() OVER (
               PARTITION BY user_id
               ORDER BY updated_at DESC, id DESC
           ) AS rn
    FROM conversations
    WHERE status IN ('pending', 'live')
)
UPDATE conversations c
SET status = 'ended',
    ended_at = COALESCE(c.ended_at, now()),
    updated_at = now()
FROM ranked r
WHERE c.id = r.id
  AND r.rn > 1;

CREATE UNIQUE INDEX uq_conversations_one_active_per_user
    ON conversations (user_id)
    WHERE status IN ('pending', 'live');

-- +goose Down
DROP INDEX IF EXISTS uq_conversations_one_active_per_user;
