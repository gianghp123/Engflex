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

func TestVocabularyItemListStableTiebreakIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewVocabularyItemRepository(tx)
	suffix := fmt.Sprintf("tie-%d", time.Now().UnixNano())
	fixed := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	mk := func(name string) *models.VocabularyItem {
		row := &models.VocabularyItem{
			Term: name + " " + suffix, Definition: "stable order " + suffix,
			CEFR: enums.CEFRB1, Status: enums.PublishStatusPublished, CreatedAt: fixed,
		}
		require.NoError(t, tx.Create(row).Error)
		return row
	}
	mk("alpha")
	mk("beta")

	rows, err := repo.List(ctx, repositories.VocabularyItemFilter{
		Search: suffix, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Greater(t, rows[0].ID, rows[1].ID, "ties break by id DESC so pages do not repeat")
}

func TestVocabularyItemFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewVocabularyItemRepository(tx)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	mk := func(term string, cefr enums.CEFR, status enums.PublishStatus) *models.VocabularyItem {
		row := &models.VocabularyItem{
			Term:       term + " " + suffix,
			Definition: "webhook delivery " + term,
			CEFR:       cefr,
			Status:     status,
		}
		require.NoError(t, tx.Create(row).Error)
		return row
	}
	mk("alpha", enums.CEFRB1, enums.PublishStatusDraft)
	mk("beta", enums.CEFRB1, enums.PublishStatusPublished)
	mk("gamma", enums.CEFRB2, enums.PublishStatusPublished)

	f := repositories.VocabularyItemFilter{
		Search: "webhook", CEFR: enums.CEFRB1, Status: enums.PublishStatusDraft,
		Limit: 10, Offset: 0,
	}
	rows, err := repo.List(ctx, f)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	assert.Contains(t, rows[0].Term, "alpha")

	total, err := repo.Count(ctx, f)
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)

	// A learner forces published and ignores the draft status.
	published, err := repo.List(ctx, repositories.VocabularyItemFilter{
		Search: "webhook", OnlyPublished: true, Limit: 10,
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(published), 2)
	for _, row := range published {
		assert.Equal(t, enums.PublishStatusPublished, row.Status)
	}
}
