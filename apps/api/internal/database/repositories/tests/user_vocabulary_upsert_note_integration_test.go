//go:build integration

package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// TestUserVocabularyUpsertNoteIntegration pins Review Focus 4 against the real
// DB: a re-save may fill a NULL note, but never replaces an existing one.
func TestUserVocabularyUpsertNoteIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	item := &models.VocabularyItem{
		Term:       "coalesce-" + time.Now().UTC().Format("150405.000000000"),
		Definition: "note fixture", CEFR: enums.CEFRB1, Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(item).Error)

	repo := repositories.NewUserVocabularyRepository(tx)
	mine := "my own note"
	other := "second surface context"
	now := time.Now().UTC()
	row := func(note *string) *models.UserVocabulary {
		return &models.UserVocabulary{
			UserID: "note-user", ItemID: item.ID, SourceType: enums.VocabularySourceManual,
			Note: note, SRSDueAt: &now,
		}
	}

	require.NoError(t, repo.Upsert(ctx, row(&mine)))
	require.NoError(t, repo.Upsert(ctx, row(&other)))

	got, err := repo.Get(ctx, "note-user", item.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Note)
	assert.Equal(t, mine, *got.Note, "an existing note is never overwritten")

	require.NoError(t, tx.Exec("UPDATE user_vocabulary SET note = NULL WHERE user_id = ? AND item_id = ?", "note-user", item.ID).Error)
	require.NoError(t, repo.Upsert(ctx, row(&other)))

	got, err = repo.Get(ctx, "note-user", item.ID)
	require.NoError(t, err)
	require.NotNil(t, got.Note)
	assert.Equal(t, other, *got.Note, "a NULL note is filled by the next enroll")
}
