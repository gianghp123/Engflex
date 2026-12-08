//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestStoryPublishFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	level := enums.CEFRB1
	mk := func(name string, status enums.PublishStatus) *models.Story {
		story := &models.Story{
			Slug: "filter-story-" + suffix + "-" + name, Title: "filter " + suffix + " " + name,
			CEFRLevel: &level, Topic: "space", AudioURL: "https://example.test/" + suffix + "/" + name + ".mp3",
			Status: status,
		}
		require.NoError(t, tx.Create(story).Error)
		return story
	}
	draftStory := mk("draft", enums.PublishStatusDraft)
	publishedStory := mk("published", enums.PublishStatusPublished)
	require.NoError(t, tx.Create(&models.StorySentence{
		StoryID: publishedStory.ID, Sequence: 1, EnglishText: "seeded line",
	}).Error)

	repo := repositories.NewStoryRepository(tx)
	draft, err := repo.List(ctx, repositories.StoryFilter{
		Search: suffix, Status: enums.PublishStatusDraft, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, draft, 1)
	assert.Equal(t, enums.PublishStatusDraft, draft[0].Status)

	forced, err := repo.List(ctx, repositories.StoryFilter{
		Search: suffix, Status: enums.PublishStatusDraft, OnlyPublished: true, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, forced, 1)
	assert.Equal(t, enums.PublishStatusPublished, forced[0].Status)

	topicRows, err := repo.List(ctx, repositories.StoryFilter{
		Search: suffix, Topic: "space", Limit: 10,
	})
	require.NoError(t, err)
	assert.Len(t, topicRows, 2)

	total, err := repo.Count(ctx, repositories.StoryFilter{Search: suffix, OnlyPublished: true})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)

	// The saved-tab batch reads card rows for bookmarked ids in one query.
	// Learners see published rows only; the admin batch includes the draft.
	ids := []string{draftStory.ID, publishedStory.ID}
	learnerBatch, err := repo.ListByIDs(ctx, ids, true)
	require.NoError(t, err)
	require.Len(t, learnerBatch, 1)
	assert.Equal(t, publishedStory.ID, learnerBatch[0].ID)
	assert.Empty(t, learnerBatch[0].Sentences, "batch rows carry no timeline")

	adminBatch, err := repo.ListByIDs(ctx, ids, false)
	require.NoError(t, err)
	require.Len(t, adminBatch, 2)

	emptyBatch, err := repo.ListByIDs(ctx, nil, true)
	require.NoError(t, err)
	assert.Empty(t, emptyBatch)

	// The detail read still owns the timeline; the batch intentionally does not.
	full, err := repo.GetByID(ctx, publishedStory.ID)
	require.NoError(t, err)
	require.Len(t, full.Sentences, 1)
}
