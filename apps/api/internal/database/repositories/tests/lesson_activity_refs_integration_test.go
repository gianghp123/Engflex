//go:build integration

package tests

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestLessonActivityRefsOrderedAndFiltered(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL or DATABASE_URL required")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })
	ctx := context.Background()

	lessonA := "aaaaaaaa-0000-4000-8000-000000000001"
	lessonB := "bbbbbbbb-0000-4000-8000-000000000002"
	lessonDecoy := "dddddddd-0000-4000-8000-000000000004"
	sectionID := "cccccccc-0000-4000-8000-000000000003"
	require.NoError(t, tx.WithContext(ctx).Create(&models.LessonSection{
		ID: sectionID, Slug: "refs-" + sectionID, Title: "Refs", CEFRBand: "A1", Position: 1,
	}).Error)
	for _, id := range []string{lessonA, lessonB, lessonDecoy} {
		require.NoError(t, tx.WithContext(ctx).Create(&models.Lesson{
			ID: id, Slug: "refs-" + id, Title: "Refs", SectionID: sectionID,
			CEFRLevel: "A1", Status: "published",
		}).Error)
	}
	for _, row := range []models.LessonActivity{
		{ID: uuid.NewString(), LessonID: lessonA, PartNumber: 2, Type: "listening", Title: "L2", Config: datatypes.JSON([]byte("{}"))},
		{ID: uuid.NewString(), LessonID: lessonA, PartNumber: 1, Type: "reading", Title: "L1", Config: datatypes.JSON([]byte("{}"))},
		{ID: uuid.NewString(), LessonID: lessonB, PartNumber: 1, Type: "writing", Title: "W1", Config: datatypes.JSON([]byte("{}"))},
		{ID: uuid.NewString(), LessonID: lessonDecoy, PartNumber: 1, Type: "speaking", Title: "D1", Config: datatypes.JSON([]byte("{}"))},
	} {
		row := row
		require.NoError(t, tx.WithContext(ctx).Create(&row).Error)
	}

	repo := repositories.NewLessonActivityRepository(tx)
	got, err := repo.ListRefsByLessonIDs(ctx, []string{lessonA, lessonB})
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, 1, got[0].PartNumber)
	require.Equal(t, "reading", string(got[0].Type))
	require.Equal(t, 2, got[1].PartNumber)
	require.Equal(t, "listening", string(got[1].Type))
	require.Equal(t, lessonB, got[2].LessonID)
	for _, ref := range got {
		require.NotEqual(t, lessonDecoy, ref.LessonID)
	}
}
