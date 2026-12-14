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

// Pins both halves the hub relies on: the joined item is populated, and the
// ORDER BY is unambiguous (both tables carry created_at).
func TestUserVocabularyListJoinsItem(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	user := fmt.Sprintf("it_vocab_%d", time.Now().UnixNano())
	mkItem := func(name string) *models.VocabularyItem {
		term := fmt.Sprintf("%s %d", name, time.Now().UnixNano())
		item := &models.VocabularyItem{
			Term:            term,
			Definition:      "joined definition for " + name,
			CEFR:            cefrPtr(enums.CEFRB2),
			Status:          enums.PublishStatusPublished,
			CreatedByUserID: &user,
		}
		require.NoError(t, tx.Create(item).Error)
		return item
	}
	older := mkItem("older")
	newer := mkItem("newer")

	require.NoError(t, tx.Create(&models.UserVocabulary{
		UserID: user, ItemID: older.ID, SourceType: enums.VocabularySourceLesson,
		CreatedAt: time.Now().UTC().Add(-time.Hour),
	}).Error)
	require.NoError(t, tx.Create(&models.UserVocabulary{
		UserID: user, ItemID: newer.ID, SourceType: enums.VocabularySourceManual,
	}).Error)

	repo := repositories.NewUserVocabularyRepository(tx)
	rows, err := repo.ListByUser(ctx, user, 10, 0)
	require.NoError(t, err)
	require.Len(t, rows, 2)

	assert.Equal(t, newer.ID, rows[0].ItemID, "newest saved row first")
	require.NotNil(t, rows[0].Item, "Joins(\"Item\") must populate the relation")
	assert.Equal(t, newer.Term, rows[0].Item.Term)
	assert.Equal(t, "joined definition for newer", rows[0].Item.Definition)
	assert.Equal(t, newer.ID, rows[0].Item.ID)

	total, err := repo.CountByUser(ctx, user)
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
}
