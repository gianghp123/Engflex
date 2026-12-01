-- +goose Up
ALTER TABLE bookmarks
    ADD CONSTRAINT fk_bookmarks_story
    FOREIGN KEY (story_id) REFERENCES stories (id) ON DELETE CASCADE;

-- +goose Down
ALTER TABLE bookmarks DROP CONSTRAINT IF EXISTS fk_bookmarks_story;
