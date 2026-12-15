-- +goose Up
-- Append-only admin credit grant ledger: every standalone Add credits action
-- writes one row plus increments usage_counters.granted in the same
-- transaction. UNIQUE ledger_ref is the double-submit guard.
CREATE TABLE credit_grants (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id    text        NOT NULL DEFAULT '',
    user_id     text        NOT NULL,
    ledger_ref  text        NOT NULL UNIQUE,
    amount      integer     NOT NULL CHECK (amount > 0),
    period_key  text        NOT NULL,
    reason      text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_credit_grants_user ON credit_grants (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS credit_grants;
