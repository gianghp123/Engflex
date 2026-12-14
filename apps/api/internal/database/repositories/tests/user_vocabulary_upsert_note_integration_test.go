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
		Definition: "note fixture", CEFR: cefrPtr(enums.CEFRB1), Status: enums.PublishStatusPublished,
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

// TestUserVocabularyUpsertEncounteredFormIntegration pins the same
// fill-only-if-empty rule for the saved surface form.
func TestUserVocabularyUpsertEncounteredFormIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	item := &models.VocabularyItem{
		Term:       "encounter-" + time.Now().UTC().Format("150405.000000000"),
		Definition: "form fixture", CEFR: cefrPtr(enums.CEFRB1), Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(item).Error)

	repo := repositories.NewUserVocabularyRepository(tx)
	ran := "ran"
	runs := "runs"
	now := time.Now().UTC()
	row := func(form *string) *models.UserVocabulary {
		return &models.UserVocabulary{
			UserID: "form-user", ItemID: item.ID, SourceType: enums.VocabularySourceManual,
			EncounteredForm: form, SRSDueAt: &now,
		}
	}

	require.NoError(t, repo.Upsert(ctx, row(&ran)))
	require.NoError(t, repo.Upsert(ctx, row(&runs)))

	got, err := repo.Get(ctx, "form-user", item.ID)
	require.NoError(t, err)
	require.NotNil(t, got.EncounteredForm)
	assert.Equal(t, ran, *got.EncounteredForm, "the first encountered form is kept")

	require.NoError(t, tx.Exec("UPDATE user_vocabulary SET encountered_form = NULL WHERE user_id = ? AND item_id = ?", "form-user", item.ID).Error)
	require.NoError(t, repo.Upsert(ctx, row(&runs)))

	got, err = repo.Get(ctx, "form-user", item.ID)
	require.NoError(t, err)
	require.NotNil(t, got.EncounteredForm)
	assert.Equal(t, runs, *got.EncounteredForm, "a NULL form is filled by the next enroll")
}
