-- +goose Up
CREATE TABLE vocabulary_review_logs (
    id             uuid PRIMARY KEY,
    user_id        text NOT NULL,
    item_id        uuid NOT NULL REFERENCES vocabulary_items (id) ON DELETE CASCADE,
    grade          text NOT NULL CHECK (grade IN ('again', 'hard', 'good', 'easy')),
    state_before   text NOT NULL CHECK (state_before IN ('new', 'learning', 'review', 'relearning')),
    state_after    text NOT NULL CHECK (state_after IN ('new', 'learning', 'review', 'relearning')),
    stability      double precision NOT NULL DEFAULT 0,
    difficulty     double precision NOT NULL DEFAULT 0,
    scheduled_days integer NOT NULL DEFAULT 0,
    elapsed_days   integer NOT NULL DEFAULT 0,
    reviewed_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_vocabulary_review_logs_user_day ON vocabulary_review_logs (user_id, reviewed_at);
CREATE INDEX idx_vocabulary_review_logs_item ON vocabulary_review_logs (item_id);

-- +goose Down
DROP TABLE IF EXISTS vocabulary_review_logs;
