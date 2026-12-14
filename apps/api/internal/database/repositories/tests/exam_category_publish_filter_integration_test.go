//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// The learner catalog must count published tests only and drop categories
// with none, mirroring ListTests' OnlyPublished scope — otherwise the hub
// advertises drafts the detail list then hides. Admins keep the totals.
func TestExamCategoryPublishFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	mkCategory := func(name string) *models.ExamCategory {
		c := &models.ExamCategory{
			Slug:  fmt.Sprintf("pubfilter-%s-%s", name, suffix),
			Title: "pubfilter " + name + " " + suffix,
			Type:  enums.ExamTypeTOEIC,
		}
		require.NoError(t, tx.Create(c).Error)
		return c
	}
	mixed := mkCategory("mixed")
	draftOnly := mkCategory("draftonly")
	mkTest := func(cat *models.ExamCategory, name string, status enums.PublishStatus) {
		require.NoError(t, tx.Create(&models.ExamTest{
			CategoryID: cat.ID,
			SourceKey:  fmt.Sprintf("pubfilter-%s-%s-%s", cat.Slug, name, suffix),
			Slug:       fmt.Sprintf("pubfilter-%s-%s-%s", cat.Slug, name, suffix),
			Title:      "pubfilter " + name + " " + suffix,
			Content:    datatypes.JSON(`{}`),
			Status:     status,
		}).Error)
	}
	mkTest(mixed, "draft", enums.PublishStatusDraft)
	mkTest(mixed, "published", enums.PublishStatusPublished)
	mkTest(draftOnly, "draft", enums.PublishStatusDraft)

	byID := func(list []*models.ExamCategoryCatalog) map[string]*models.ExamCategoryCatalog {
		out := make(map[string]*models.ExamCategoryCatalog, len(list))
		for _, c := range list {
			out[c.ID] = c
		}
		return out
	}

	learner, err := repositories.NewExamCategoryRepository(tx).List(ctx, repositories.ExamCategoryFilter{Type: enums.ExamTypeTOEIC, OnlyPublished: true})
	require.NoError(t, err)
	learnerByID := byID(learner)
	require.Contains(t, learnerByID, mixed.ID)
	assert.EqualValues(t, 1, learnerByID[mixed.ID].TestsCount)
	assert.NotContains(t, learnerByID, draftOnly.ID)

	admin, err := repositories.NewExamCategoryRepository(tx).List(ctx, repositories.ExamCategoryFilter{Type: enums.ExamTypeTOEIC})
	require.NoError(t, err)
	adminByID := byID(admin)
	require.Contains(t, adminByID, mixed.ID)
	assert.EqualValues(t, 2, adminByID[mixed.ID].TestsCount)
	require.Contains(t, adminByID, draftOnly.ID)
	assert.EqualValues(t, 1, adminByID[draftOnly.ID].TestsCount)
}
