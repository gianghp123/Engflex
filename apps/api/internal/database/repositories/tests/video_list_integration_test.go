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

// TestVideoListJoinIntegration pins the list category join: cards come back
// with Category populated in one round trip, the search filter still works
// beside the join, and Count (join-free) agrees with the learner-visible rows.
func TestVideoListJoinIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	category := &models.VideoCategory{
		Slug: "it-list-category-" + suffix, Name: "IT List Category",
	}
	require.NoError(t, tx.Create(category).Error)

	level := enums.CEFRB1
	mk := func(name string, status enums.PublishStatus) *models.VideoExercise {
		video := &models.VideoExercise{
			Slug: "it-list-video-" + suffix + "-" + name, CategoryID: &category.ID,
			Title: "IT List Video " + suffix + " " + name, Description: "list video " + name,
			VideoURL: "https://example.test/" + suffix, CEFRLevel: &level, Status: status,
		}
		require.NoError(t, tx.Create(video).Error)
		return video
	}
	mk("draft", enums.PublishStatusDraft)
	mk("published", enums.PublishStatusPublished)

	repo := repositories.NewVideoExerciseRepository(tx)

	learner, err := repo.List(ctx, repositories.VideoExerciseFilter{
		Search: suffix, OnlyPublished: true, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, learner, 1)
	require.NotNil(t, learner[0].Category, "Category must join in one query")
	assert.Equal(t, category.ID, learner[0].Category.ID)
	assert.Contains(t, learner[0].Title, "published")

	total, err := repo.Count(ctx, repositories.VideoExerciseFilter{
		Search: suffix, OnlyPublished: true,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)

	admin, err := repo.List(ctx, repositories.VideoExerciseFilter{
		Search: suffix, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, admin, 2)
	for _, video := range admin {
		require.NotNil(t, video.Category, "Category must join in one query")
		assert.Equal(t, category.ID, video.Category.ID)
	}
}
