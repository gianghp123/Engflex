package tests

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func openWordGameTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; run `make migration-up` with the world-1 seed first")
	}
	db, err := gorm.Open(postgres.Open(url), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	return db
}

func TestWordGameRepositoriesIntegration(t *testing.T) {
	db := openWordGameTestDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	chapters := repositories.NewWordGameChapterRepository(tx)
	all, err := chapters.ListAll(ctx)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(all), 75)
	assert.Equal(t, 1, all[0].Ord)
	assert.Equal(t, "you", all[0].Text)

	world, err := chapters.ListByWorld(ctx, 1)
	require.NoError(t, err)
	require.Len(t, world, 75)

	the, err := chapters.GetByOrder(ctx, 4)
	require.NoError(t, err)
	assert.Equal(t, "the", the.Text)
	require.Len(t, the.Examples, 3)
	assert.Equal(t, 1, the.Examples[0].Ordinal)

	total, err := chapters.Count(ctx)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, total, int64(75))

	progress := repositories.NewWordGameProgressRepository(tx)
	userID := "test_wordgame_user"
	_, err = progress.Get(ctx, userID, 4)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	now := time.Now().UTC().Truncate(time.Microsecond)
	stars := 2
	avg := 78.0
	best := 90.0
	p := &models.WordGameProgress{
		UserID: userID, ChapterOrder: 4,
		RunAttempts: 6, RunCorrect: 5, RunScoreSum: 390, RunBestScore: 90,
		Stars: &stars, AvgScore: &avg, BestScore: &best,
		TotalAttempts: 6, FirstPassedAt: &now, LastPassedAt: &now, UpdatedAt: now,
	}
	require.NoError(t, progress.Save(ctx, p))

	locked, err := progress.GetForUpdate(ctx, userID, 4)
	require.NoError(t, err)
	assert.Equal(t, 6, locked.RunAttempts)
	require.NotNil(t, locked.Stars)
	assert.Equal(t, 2, *locked.Stars)

	locked.RunAttempts = 7
	require.NoError(t, progress.Save(ctx, locked))
	reloaded, err := progress.Get(ctx, userID, 4)
	require.NoError(t, err)
	assert.Equal(t, 7, reloaded.RunAttempts)

	list, err := progress.ListByUser(ctx, userID)
	require.NoError(t, err)
	require.Len(t, list, 1)
}
