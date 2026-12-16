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

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

// Pins the fix for B4: deleting a lesson with no attempts must archive it
// (DeletedAt), not destroy its activities/bookmarks/comments. The attempts
// precheck that blocks a lesson someone has attempted lives in the service
// layer (lesson_service_test.go); this test only covers the repository's
// own soft-delete behavior.
func TestLessonDelete_SoftDeletesAndPreservesChildren(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	section := &models.LessonSection{
		Slug: "soft-del-section-" + suffix, Title: "Section", CEFRBand: "A1", Position: 1,
	}
	require.NoError(t, tx.Create(section).Error)

	lesson := &models.Lesson{
		Slug: "soft-del-lesson-" + suffix, Title: "Lesson", SectionID: section.ID,
		CEFRLevel: "A1", Status: "published",
	}
	require.NoError(t, tx.Create(lesson).Error)

	activity := &models.LessonActivity{
		LessonID: lesson.ID, PartNumber: 1, Type: "reading", Title: "Part 1",
	}
	require.NoError(t, tx.Create(activity).Error)

	user := "it_lesson_softdel_" + suffix
	bookmark := &models.Bookmark{UserID: user, LessonID: &lesson.ID}
	require.NoError(t, tx.Create(bookmark).Error)
	comment := &models.Comment{LessonID: &lesson.ID, UserID: user, Body: "nice lesson"}
	require.NoError(t, tx.Create(comment).Error)

	repo := repositories.NewLessonRepository(tx)
	require.NoError(t, repo.Delete(ctx, lesson.ID))

	// Soft-deleted: a normal read no longer finds it.
	_, err := repo.GetByID(ctx, lesson.ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	var raw models.Lesson
	require.NoError(t, tx.Unscoped().First(&raw, "id = ?", lesson.ID).Error)
	assert.True(t, raw.DeletedAt.Valid, "deleted_at must be set, not a hard delete")

	// Children survive — this is the actual bug B4 fixes (no more silent
	// cascade of activities/bookmarks/comments on delete).
	var activities []models.LessonActivity
	require.NoError(t, tx.Where("lesson_id = ?", lesson.ID).Find(&activities).Error)
	assert.Len(t, activities, 1)

	var bookmarks []models.Bookmark
	require.NoError(t, tx.Where("lesson_id = ?", lesson.ID).Find(&bookmarks).Error)
	assert.Len(t, bookmarks, 1)

	var comments []models.Comment
	require.NoError(t, tx.Where("lesson_id = ?", lesson.ID).Find(&comments).Error)
	assert.Len(t, comments, 1)

	// The slug frees up for reuse once archived (partial unique index).
	reuse := &models.Lesson{
		Slug: lesson.Slug, Title: "Reused slug", SectionID: section.ID, CEFRLevel: "A1", Status: "draft",
	}
	assert.NoError(t, tx.Create(reuse).Error)
}
