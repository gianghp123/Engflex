-- +goose Up
-- Video catalog seeds were removed from migrations; videos are loaded from the
-- seed bundle by apps/api/scripts/seed_from_bundle.py (kind: videos).
SELECT 1;

-- +goose Down
SELECT 1;
