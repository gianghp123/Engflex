-- +goose Up
-- Entitlement catalog: per-plan counter limits. Free is the implicit default
-- plan. The single-currency cutover removed the voice_session sub-cap; the
-- voice allowance is now the credit price plus the session-duration cap.
INSERT INTO premium_features (key, label, description) VALUES
    ('ai_credit', 'AI credits', 'One unit of metered AI usage: a voice session, an exam review, or a study plan.')
ON CONFLICT (key) DO NOTHING;

CREATE TABLE plan_feature_limits (
    plan_key     text        NOT NULL CHECK (plan_key IN ('free','1m','3m','12m','admin')),
    counter_key  text        NOT NULL REFERENCES premium_features(key),
    is_enabled   boolean     NOT NULL DEFAULT true,
    limit_value  integer     NOT NULL DEFAULT 0 CHECK (limit_value >= 0),
    period       text        NOT NULL DEFAULT 'month' CHECK (period IN ('day','month','total')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (plan_key, counter_key)
);

INSERT INTO plan_feature_limits (plan_key, counter_key, is_enabled, limit_value, period) VALUES
    ('free',  'ai_credit', true, 20,  'month'),
    ('1m',    'ai_credit', true, 100, 'month'),
    ('3m',    'ai_credit', true, 100, 'month'),
    ('12m',   'ai_credit', true, 100, 'month'),
    ('admin', 'ai_credit', false, 0,  'total');

-- +goose Down
DROP TABLE IF EXISTS plan_feature_limits;
DELETE FROM premium_features WHERE key IN ('ai_credit', 'voice_session');
