-- +goose Up
-- Append-only credit refund ledger (faults F5/F9): every credit return —
-- report resolve, direct conversation refund, engine-loss, admin
-- user-credit — writes exactly one row in the same transaction as the
-- counter decrement. UNIQUE (source, ledger_ref) is the cross-path guard:
-- the same source+ref can only ever be refunded once.
CREATE TABLE credit_refunds (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id    text        NOT NULL DEFAULT '',
    user_id     text        NOT NULL,
    source      text        NOT NULL
                CHECK (source IN ('report','conversation','engine_loss','user_credit')),
    ledger_ref  text        NOT NULL,
    amount      integer     NOT NULL CHECK (amount > 0),
    requested   integer     NOT NULL CHECK (requested > 0),
    period_key  text        NOT NULL,
    reason      text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (source, ledger_ref)
);
CREATE INDEX idx_credit_refunds_user ON credit_refunds (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS credit_refunds;
