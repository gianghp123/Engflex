-- +goose Up
CREATE TABLE conversations (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id               text NOT NULL,
    mode                  text NOT NULL CONSTRAINT chk_conversations_mode
        CHECK (mode IN ('free_talk', 'roleplay')),
    scenario_id           uuid REFERENCES scenarios (id) ON DELETE RESTRICT,
    status                text NOT NULL CONSTRAINT chk_conversations_status
        CHECK (status IN ('pending', 'live', 'ended', 'failed')),
    speech_session_id     text,
    speech_start_response jsonb,
    duration_sec          int,
    max_duration_sec      int NOT NULL DEFAULT 0
        CONSTRAINT chk_conversations_max_duration CHECK (max_duration_sec >= 0),
    started_at            timestamptz NOT NULL DEFAULT now(),
    ended_at              timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT chk_conversations_scenario
        CHECK (
            (mode = 'free_talk' AND scenario_id IS NULL)
            OR (mode = 'roleplay' AND scenario_id IS NOT NULL)
        )
);
CREATE INDEX idx_conversations_user_started ON conversations (user_id, started_at DESC);
CREATE INDEX idx_conversations_scenario_id ON conversations (scenario_id);
CREATE INDEX idx_conversations_speech_session_id ON conversations (speech_session_id);
CREATE INDEX idx_conversations_user_mode_started
    ON conversations (user_id, mode, started_at DESC);

ALTER TABLE conversations ADD COLUMN IF NOT EXISTS objectives jsonb NOT NULL DEFAULT '[]';
-- snapshot of scenario.objectives at Create time (the scenario may change later)
ALTER TABLE conversations ADD COLUMN IF NOT EXISTS summary jsonb;
-- {takeaways:string[], objectives:[{id,status:done|partial|missed,evidence}], levelNote}

-- snapshot of the roleplay scenario title and partner persona at Create
-- time (B9/G8): history cards render this, not a live join, so renaming
-- the scenario or renaming/deleting its persona never rewrites what the
-- learner actually practiced with. Null for free talk.
ALTER TABLE conversations ADD COLUMN IF NOT EXISTS roleplay_snapshot jsonb;
-- {scenarioTitle, personaName, personaRoleTitle}

-- +goose Down
DROP TABLE IF EXISTS conversations;
