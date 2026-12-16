-- +goose Up
-- Phase 2 (F2) reconciliation: paid users' live usage sits in calendar keys
-- ('YYYY-MM'); the cycle-anchored keys ('sub:<id>:<idx>') start empty.
-- Copy each active subscriber's current-calendar-month counters into the
-- cycle key the Go resolver cuts (access/services/period.go CycleBounds —
-- pinned by tests/period_test.go), so switching the anchor does not read
-- as a free reset. APP_TIMEZONE default 'Asia/Ho_Chi_Minh' is assumed,
-- the same default the API boots with.
-- NOTE (task-10): the brief's draft used
--   (date_trunc('month', b.now_local) + interval '1 month - 1 day')::date::int
-- for the last day of now's month, but PostgreSQL has no date->integer cast
-- (SQLSTATE 42846). Corrected to EXTRACT(DAY FROM ...)::int, which yields
-- the same day-of-month number Go's lastDay() computes.
WITH active AS (
    SELECT DISTINCT ON (user_id) user_id, id, started_at
    FROM subscriptions
    WHERE status = 'active' AND expires_at > now() AND started_at IS NOT NULL
    ORDER BY user_id, expires_at DESC, id DESC
),
bounds AS (
    SELECT a.user_id,
           a.id,
           (a.started_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::timestamp AS started_local,
           (now() AT TIME ZONE 'Asia/Ho_Chi_Minh')::timestamp AS now_local
    FROM active a
),
idx AS (
    SELECT b.user_id, b.id,
           GREATEST(0,
               (date_part('year',  b.now_local) - date_part('year',  b.started_local)) * 12
             + (date_part('month', b.now_local) - date_part('month', b.started_local))
             - CASE WHEN date_part('day', b.now_local)::int <
                      LEAST(date_part('day', b.started_local)::int,
                            EXTRACT(DAY FROM (date_trunc('month', b.now_local) + interval '1 month - 1 day'))::int)
                    THEN 1 ELSE 0 END
           )::int AS cycle_idx
    FROM bounds b
)
INSERT INTO usage_counters (user_id, counter_key, period_key, used, reserved, updated_at)
SELECT c.user_id, c.counter_key,
       'sub:' || i.id || ':' || i.cycle_idx,
       c.used, c.reserved, now()
FROM usage_counters c
JOIN idx i ON i.user_id = c.user_id
WHERE c.period_key = to_char((now() AT TIME ZONE 'Asia/Ho_Chi_Minh'), 'YYYY-MM')
ON CONFLICT (user_id, counter_key, period_key) DO NOTHING;

-- +goose Down
DELETE FROM usage_counters WHERE period_key LIKE 'sub:%';
