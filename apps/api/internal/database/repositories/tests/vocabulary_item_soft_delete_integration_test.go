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

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// Pins the fix for B3: deleting a curated word a learner saved must not
// destroy that save. VocabularyItem.Delete now soft-deletes (DeletedAt),
// so the FK on user_vocabulary never fires — the RESTRICT there is only a
// backstop against a future hard delete.
func TestVocabularyItemDelete_SoftDeletesAndPreservesSave(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	term := fmt.Sprintf("curated-term-%d", time.Now().UnixNano())
	item := &models.VocabularyItem{
		Term:       term,
		Definition: "a curated word",
		CEFR:       enums.CEFRB1,
		Status:     enums.PublishStatusPublished,
		// CreatedByUserID left nil: this is a curated word, not a
		// user-submitted one — the only kind VocabularyItemService.Delete
		// allows deleting at all.
	}
	require.NoError(t, tx.Create(item).Error)

	user := fmt.Sprintf("it_vocab_softdel_%d", time.Now().UnixNano())
	require.NoError(t, tx.Create(&models.UserVocabulary{
		UserID: user, ItemID: item.ID, SourceType: enums.VocabularySourceManual,
	}).Error)

	itemRepo := repositories.NewVocabularyItemRepository(tx)
	require.NoError(t, itemRepo.Delete(ctx, item.ID))

	// Soft-deleted: a normal read no longer finds it.
	_, err := itemRepo.GetByID(ctx, item.ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	// But the row itself is still there, just marked.
	var raw models.VocabularyItem
	require.NoError(t, tx.Unscoped().First(&raw, "id = ?", item.ID).Error)
	assert.True(t, raw.DeletedAt.Valid, "deleted_at must be set, not a hard delete")

	// The learner's save survived — this is the actual bug B3 fixes.
	userVocabRepo := repositories.NewUserVocabularyRepository(tx)
	rows, err := userVocabRepo.ListByUser(ctx, user, 10, 0)
	require.NoError(t, err)
	require.Len(t, rows, 1, "the saved word must not have cascaded away")
	assert.Equal(t, item.ID, rows[0].ItemID)
}
