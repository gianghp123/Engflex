package tests

import (
	"context"
	"net/http"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/modules/exams/services"
)

func TestExamTestBySlugPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a migrated PostgreSQL test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Discard})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { require.NoError(t, tx.Rollback().Error) })

	raw, err := os.ReadFile("../toeic/tests/testdata/synthetic.json")
	require.NoError(t, err)
	slug := uuid.NewString()
	category := &models.ExamCategory{Slug: uuid.NewString(), Title: "Synthetic", Type: enums.ExamTypeTOEIC}
	require.NoError(t, tx.Create(category).Error)
	test := &models.ExamTest{
		CategoryID: category.ID,
		SourceKey:  uuid.NewString(),
		Slug:       slug,
		Title:      "Synthetic",
		Status:     enums.PublishStatusPublished,
		Content:    datatypes.JSON(raw),
	}
	require.NoError(t, tx.Create(test).Error)

	svc := services.NewCatalogService(
		repositories.NewExamCategoryRepository(tx),
		repositories.NewExamTestRepository(tx),
		repositories.NewCommentRepository(tx),
	)

	got, err := svc.GetTestBySlug(context.Background(), slug, true)
	require.NoError(t, err)
	require.Equal(t, test.ID, got.ID)
	require.Equal(t, slug, got.Slug)
	require.NotNil(t, got.ParsedContent)

	_, err = svc.GetTestBySlug(context.Background(), "no-such-test", true)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, http.StatusNotFound, appErr.Status)
}
