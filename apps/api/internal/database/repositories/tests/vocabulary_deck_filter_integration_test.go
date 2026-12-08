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

func TestVocabularyDeckFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	repo := repositories.NewVocabularyDeckRepository(tx)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	category := &models.VocabularyCategory{Name: "filter cat " + suffix}
	require.NoError(t, tx.Create(category).Error)

	isDefault := true
	adminID := "admin_" + suffix
	learnerID := "learner_" + suffix
	token := "travel" + suffix
	mk := func(name string, userID string, isSystem bool, status enums.PublishStatus, categoryID *string) *models.VocabularyDeck {
		deck := &models.VocabularyDeck{
			UserID: userID, Name: name + " " + token, Description: name + " description",
			IsDefault: isSystem, Status: status, CategoryID: categoryID,
		}
		require.NoError(t, tx.Create(deck).Error)
		return deck
	}
	mk("draft", adminID, true, enums.PublishStatusDraft, &category.ID)
	mk("published", adminID, true, enums.PublishStatusPublished, &category.ID)
	mk("my deck", learnerID, false, enums.PublishStatusPublished, nil)

	published, err := repo.ListByUser(ctx, adminID, true, repositories.VocabularyDeckFilter{
		Search: token, IsDefault: &isDefault, Status: enums.PublishStatusPublished, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, published, 1)
	assert.Contains(t, published[0].Name, "published")
	require.NotNil(t, published[0].Category, "Category must join in one query")
	assert.Equal(t, category.ID, published[0].Category.ID)
	assert.Equal(t, "filter cat "+suffix, published[0].Category.Name)

	categoryRows, err := repo.ListByUser(ctx, adminID, true, repositories.VocabularyDeckFilter{
		Search: token, CategoryID: category.ID, IsDefault: &isDefault, Limit: 10,
	})
	require.NoError(t, err)
	assert.Len(t, categoryRows, 2)
	for _, deck := range categoryRows {
		require.NotNil(t, deck.Category, "Category must join in one query")
		assert.Equal(t, category.ID, deck.Category.ID)
	}

	searched, err := repo.ListByUser(ctx, adminID, true, repositories.VocabularyDeckFilter{
		Search: token, Limit: 10,
	})
	require.NoError(t, err)
	// Admin sees system decks + their own; the learner's personal deck stays hidden.
	assert.Len(t, searched, 2)

	total, err := repo.CountByUser(ctx, adminID, true, repositories.VocabularyDeckFilter{
		Search: token, CategoryID: category.ID, IsDefault: &isDefault,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)

	// A learner asking for drafts still gets no draft system deck.
	drafts, err := repo.ListByUser(ctx, learnerID, false, repositories.VocabularyDeckFilter{
		Search: token, IsDefault: &isDefault, Status: enums.PublishStatusDraft, Limit: 10,
	})
	require.NoError(t, err)
	assert.Empty(t, drafts)
}
