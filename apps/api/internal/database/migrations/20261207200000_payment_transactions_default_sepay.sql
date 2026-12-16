-- +goose Up
-- VNPay was removed; SePay is the only remaining provider, so new rows
-- that somehow omit provider should land on 'sepay' instead of the
-- now-nonexistent 'vnpay'.
ALTER TABLE payment_transactions ALTER COLUMN provider SET DEFAULT 'sepay';

-- +goose Down
ALTER TABLE payment_transactions ALTER COLUMN provider SET DEFAULT 'vnpay';
