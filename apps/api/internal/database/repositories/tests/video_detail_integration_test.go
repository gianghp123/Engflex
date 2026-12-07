//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// TestVideoDetailJoinRegression pins the physical-model split for
// video_categories: the joined Category is a plain VideoCategory, so a select
// of a computed video_count column must never reach the physical table.
// This test passed via the Omit("VideoCount") workaround and must still pass
// after the workaround is removed.
func TestVideoDetailJoinRegression(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	category := &models.VideoCategory{
		Slug: "it-detail-category-" + suffix, Name: "IT Detail Category",
	}
	require.NoError(t, tx.Create(category).Error)

	level := enums.CEFRB1
	video := &models.VideoExercise{
		Slug: "it-detail-video-" + suffix, CategoryID: &category.ID,
		Title: "IT Detail Video", Description: "detail video",
		VideoURL: "https://example.test/" + suffix, CEFRLevel: &level,
		Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(video).Error)

	repo := repositories.NewVideoExerciseRepository(tx)

	bySlug, err := repo.GetDetailBySlug(ctx, video.Slug)
	require.NoError(t, err)
	require.NotNil(t, bySlug)
	require.NotNil(t, bySlug.Category, "Category must join in one query")
	require.Equal(t, category.ID, bySlug.Category.ID)

	byID, err := repo.GetDetail(ctx, video.ID)
	require.NoError(t, err)
	require.NotNil(t, byID)
	require.NotNil(t, byID.Category, "Category must join in one query")
	require.Equal(t, category.ID, byID.Category.ID)
}
