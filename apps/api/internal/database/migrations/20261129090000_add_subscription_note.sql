-- +goose Up
-- The admin "grant premium" form has always collected a note and the API
-- has always validated it, but the value only ever reached a log line. An
-- audit note nobody can read back is not an audit note.
--
-- Nullable rather than defaulted: rows created by a real payment have no
-- note to give, and "" would not distinguish those from an admin who left
-- the field blank.
ALTER TABLE subscriptions ADD COLUMN note text;

-- +goose Down
ALTER TABLE subscriptions DROP COLUMN note;
