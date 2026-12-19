-- +goose Up
-- The ai_outputs table was removed together with the exam AI review and study
-- plan features. Kept as a no-op so goose can still roll back databases that
-- recorded this version before the removal.
SELECT 1;

-- +goose Down
SELECT 1;
