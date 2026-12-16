//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// Pins the fix for B5: deleting a story must archive it (DeletedAt), not
// destroy its sentences/bookmarks/comments. Stories have no attempts
// concept, so delete always archives — there is no precheck to pin here.
func TestStoryDelete_SoftDeletesAndPreservesChildren(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	story := &models.Story{
		Slug: "soft-del-story-" + suffix, Title: "Story", AudioURL: "https://example.test/audio.mp3",
	}
	require.NoError(t, tx.Create(story).Error)

	sentence := &models.StorySentence{StoryID: story.ID, Sequence: 1, EnglishText: "Hello."}
	require.NoError(t, tx.Create(sentence).Error)

	user := "it_story_softdel_" + suffix
	bookmark := &models.Bookmark{UserID: user, StoryID: &story.ID}
	require.NoError(t, tx.Create(bookmark).Error)
	comment := &models.Comment{StoryID: &story.ID, UserID: user, Body: "lovely story"}
	require.NoError(t, tx.Create(comment).Error)

	repo := repositories.NewStoryRepository(tx)
	require.NoError(t, repo.Delete(ctx, story.ID))

	_, err := repo.GetByID(ctx, story.ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var raw models.Story
	require.NoError(t, tx.Unscoped().First(&raw, "id = ?", story.ID).Error)
	assert.True(t, raw.DeletedAt.Valid, "deleted_at must be set, not a hard delete")

	var sentences []models.StorySentence
	require.NoError(t, tx.Where("story_id = ?", story.ID).Find(&sentences).Error)
	assert.Len(t, sentences, 1)

	var bookmarks []models.Bookmark
	require.NoError(t, tx.Where("story_id = ?", story.ID).Find(&bookmarks).Error)
	assert.Len(t, bookmarks, 1)

	var comments []models.Comment
	require.NoError(t, tx.Where("story_id = ?", story.ID).Find(&comments).Error)
	assert.Len(t, comments, 1)

	reuse := &models.Story{Slug: story.Slug, Title: "Reused slug", AudioURL: "https://example.test/audio2.mp3"}
	assert.NoError(t, tx.Create(reuse).Error)
}
