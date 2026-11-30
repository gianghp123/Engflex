-- +goose Up
-- Single-row voice-session settings. Scenario limits stay on scenarios;
-- this row only owns the free-talk duration.
CREATE TABLE voice_settings (
    id                        boolean     PRIMARY KEY DEFAULT true CHECK (id),
    free_talk_max_duration_min integer    NOT NULL CHECK (free_talk_max_duration_min BETWEEN 1 AND 60),
    updated_at                timestamptz NOT NULL DEFAULT now(),
    updated_by                text        NOT NULL DEFAULT 'system'
);

INSERT INTO voice_settings (id, free_talk_max_duration_min) VALUES (true, 15);

-- +goose Down
DROP TABLE IF EXISTS voice_settings;
