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

// The learner video hub must count and preview published exercises only and
// drop categories with none; a draft preview card would link to a detail
// that 404s for non-admins. Admins keep totals and draft previews.
func TestVideoCategoryPublishFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	mkCategory := func(name string) *models.VideoCategory {
		c := &models.VideoCategory{
			Slug: fmt.Sprintf("pubfilter-%s-%s", name, suffix),
			Name: "pubfilter " + name + " " + suffix,
		}
		require.NoError(t, tx.Create(c).Error)
		return c
	}
	mixed := mkCategory("mixed")
	draftOnly := mkCategory("draftonly")
	mkVideo := func(cat *models.VideoCategory, name string, status enums.PublishStatus) string {
		slug := fmt.Sprintf("pubfilter-%s-%s-%s", cat.Slug, name, suffix)
		require.NoError(t, tx.Create(&models.VideoExercise{
			Slug:       slug,
			CategoryID: &cat.ID,
			Title:      "pubfilter " + name + " " + suffix,
			VideoURL:   "https://example.invalid/" + slug,
			Status:     status,
		}).Error)
		return slug
	}
	mkVideo(mixed, "draft", enums.PublishStatusDraft)
	publishedSlug := mkVideo(mixed, "published", enums.PublishStatusPublished)
	mkVideo(draftOnly, "draft", enums.PublishStatusDraft)

	byID := func(list []*models.VideoCategoryCatalog) map[string]*models.VideoCategoryCatalog {
		out := make(map[string]*models.VideoCategoryCatalog, len(list))
		for _, c := range list {
			out[c.ID] = c
		}
		return out
	}
	slugs := func(c *models.VideoCategoryCatalog) []string {
		out := make([]string, 0, len(c.Videos))
		for _, v := range c.Videos {
			out = append(out, v.Slug)
		}
		return out
	}

	learner, err := repositories.NewVideoCategoryRepository(tx).ListWithPreview(ctx, repositories.VideoCategoryPreviewFilter{PreviewK: 3, OnlyPublished: true})
	require.NoError(t, err)
	learnerByID := byID(learner)
	require.Contains(t, learnerByID, mixed.ID)
	assert.EqualValues(t, 1, learnerByID[mixed.ID].VideoCount)
	assert.ElementsMatch(t, []string{publishedSlug}, slugs(learnerByID[mixed.ID]))
	assert.NotContains(t, learnerByID, draftOnly.ID)

	admin, err := repositories.NewVideoCategoryRepository(tx).ListWithPreview(ctx, repositories.VideoCategoryPreviewFilter{PreviewK: 3})
	require.NoError(t, err)
	adminByID := byID(admin)
	require.Contains(t, adminByID, mixed.ID)
	assert.EqualValues(t, 2, adminByID[mixed.ID].VideoCount)
	assert.Len(t, slugs(adminByID[mixed.ID]), 2)
	require.Contains(t, adminByID, draftOnly.ID)
	assert.EqualValues(t, 1, adminByID[draftOnly.ID].VideoCount)
}
