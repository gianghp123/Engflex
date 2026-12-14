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

// The relearn batch resolves explicit item ids in one query, with the item
// joined and the caller's ownership filter applied — another learner's row
// must never leak back.
func TestUserVocabularyListByItemIDs(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	user := fmt.Sprintf("it_vocab_ids_%d", time.Now().UnixNano())
	other := user + "_other"
	mkItem := func(name string) *models.VocabularyItem {
		item := &models.VocabularyItem{
			Term:            fmt.Sprintf("%s %d", name, time.Now().UnixNano()),
			Definition:      "definition for " + name,
			CEFR:            cefrPtr(enums.CEFRB2),
			Status:          enums.PublishStatusPublished,
			CreatedByUserID: &user,
		}
		require.NoError(t, tx.Create(item).Error)
		return item
	}
	first := mkItem("first")
	second := mkItem("second")
	foreign := mkItem("foreign")

	for _, row := range []*models.UserVocabulary{
		{UserID: user, ItemID: first.ID, State: enums.CardStateNew},
		{UserID: user, ItemID: second.ID, State: enums.CardStateNew},
		{UserID: other, ItemID: foreign.ID, State: enums.CardStateNew},
	} {
		require.NoError(t, tx.Create(row).Error)
	}

	repo := repositories.NewUserVocabularyRepository(tx)
	rows, err := repo.ListByItemIDs(ctx, user, []string{second.ID, first.ID, foreign.ID})
	require.NoError(t, err)
	require.Len(t, rows, 2, "only the caller's rows come back, never the other user's")

	byID := make(map[string]*models.UserVocabulary, len(rows))
	for _, row := range rows {
		byID[row.ItemID] = row
	}
	require.Contains(t, byID, first.ID)
	require.Contains(t, byID, second.ID)
	assert.NotContains(t, byID, foreign.ID)
	for _, row := range rows {
		require.NotNil(t, row.Item, `Joins("Item") must populate the relation`)
		assert.NotEmpty(t, row.Item.Term)
	}
}
