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

// TestUserVocabularyCountDueByLifecycleIntegration pins the Anki remaining
// trio's semantics against the real DB: the learning bucket counts cards
// whose learning step lands LATER TODAY (Anki shows them in red
// immediately), not only strictly-due-now ones; the review bucket counts
// review cards due within the study day; new cards count by existing.
func TestUserVocabularyCountDueByLifecycleIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	item := &models.VocabularyItem{
		Term:       "trio-" + time.Now().UTC().Format("150405.000000000"),
		Definition: "trio fixture", CEFR: cefrPtr(enums.CEFRA2), Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(item).Error)

	now := time.Now().UTC()
	inTenMinutes := now.Add(10 * time.Minute)
	inThreeDays := now.Add(72 * time.Hour)
	repo := repositories.NewUserVocabularyRepository(tx)
	rows := []*models.UserVocabulary{
		// New cards are born due now.
		{UserID: "trio-user", ItemID: item.ID, SourceType: enums.VocabularySourceManual, State: enums.CardStateNew, SRSDueAt: &now},
	}
	due := func(state enums.CardState, at time.Time) *models.UserVocabulary {
		return &models.UserVocabulary{
			UserID: "trio-user", ItemID: item.ID, SourceType: enums.VocabularySourceManual,
			State: state, SRSDueAt: &at,
		}
	}
	rows = append(rows,
		due(enums.CardStateLearning, inTenMinutes), // learning step later TODAY → red
		due(enums.CardStateRelearning, inTenMinutes),
		due(enums.CardStateReview, now), // due now → green
		due(enums.CardStateReview, inThreeDays),
	)
	for _, row := range rows {
		require.NoError(t, repo.Upsert(ctx, row))
	}

	newCount, learningCount, reviewCount, err := repo.CountDueByLifecycle(
		ctx, "trio-user", now.Add(24*time.Hour), // a study-day end
	)
	require.NoError(t, err)
	assert.Equal(t, int64(1), newCount)
	assert.Equal(t, int64(2), learningCount, "learning steps due later today count in the red bucket")
	assert.Equal(t, int64(1), reviewCount, "review cards due within the study day count in green; a 3-day-out due does not")
}
