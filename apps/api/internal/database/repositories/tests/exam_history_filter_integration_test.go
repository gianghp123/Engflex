//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestExamHistoryFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	category := &models.ExamCategory{
		Slug: "history-cat-" + suffix, Title: "History Category", Type: enums.ExamTypeTOEIC,
	}
	require.NoError(t, tx.Create(category).Error)
	examTest := &models.ExamTest{
		CategoryID: category.ID, SourceKey: "history:" + suffix,
		Slug: "history-" + suffix, Title: "History Test",
		Content: datatypes.JSON([]byte("{}")), Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(examTest).Error)

	user := "history_user_" + suffix
	mode := enums.ExamModePractice
	started := time.Now().Add(-72 * time.Hour)
	submitted := started.Add(30 * time.Minute)
	mk := func(status enums.AttemptStatus, createdAt time.Time) *models.Attempt {
		attempt := &models.Attempt{
			UserID: user, ExamTestID: &examTest.ID, Type: enums.AttemptTypeExam,
			Status: status, Mode: &mode, SelectedParts: pq.Int64Array{1},
			Result: datatypes.JSON([]byte("{}")), StartedAt: &started, CreatedAt: createdAt,
		}
		if status == enums.AttemptStatusCompleted {
			attempt.SubmittedAt = &submitted
		}
		require.NoError(t, tx.Create(attempt).Error)
		return attempt
	}
	mk(enums.AttemptStatusCompleted, time.Now().Add(-24*time.Hour))
	mk(enums.AttemptStatusAbandoned, time.Now().Add(-48*time.Hour))

	repo := repositories.NewAttemptRepository(tx)
	completed, err := repo.ListExamAttempts(ctx, user, repositories.ExamAttemptFilter{
		Status: enums.AttemptStatusCompleted, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, completed, 1)
	assert.Equal(t, enums.AttemptStatusCompleted, completed[0].Status)

	from := time.Now().Add(-36 * time.Hour)
	recent, err := repo.ListExamAttempts(ctx, user, repositories.ExamAttemptFilter{
		From: &from, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, recent, 1)
	assert.Equal(t, enums.AttemptStatusCompleted, recent[0].Status)

	total, err := repo.CountExamAttempts(ctx, user, repositories.ExamAttemptFilter{
		ExamType: enums.ExamTypeTOEIC,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
}
