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

func TestVideoPublishFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	level := enums.CEFRB1
	mk := func(name string, status enums.PublishStatus) *models.VideoExercise {
		video := &models.VideoExercise{
			Slug: "filter-video-" + suffix + "-" + name, Title: "filter " + suffix + " " + name,
			Description: "webhook video " + name, VideoURL: "https://example.test/" + suffix + "/" + name,
			CEFRLevel: &level, Status: status,
		}
		require.NoError(t, tx.Create(video).Error)
		return video
	}
	mk("draft", enums.PublishStatusDraft)
	mk("published", enums.PublishStatusPublished)

	repo := repositories.NewVideoExerciseRepository(tx)
	draft, err := repo.List(ctx, repositories.VideoExerciseFilter{
		Search: suffix, Status: enums.PublishStatusDraft, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, draft, 1)
	assert.Equal(t, enums.PublishStatusDraft, draft[0].Status)

	forced, err := repo.List(ctx, repositories.VideoExerciseFilter{
		Search: suffix, Status: enums.PublishStatusDraft, OnlyPublished: true, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, forced, 1)
	assert.Equal(t, enums.PublishStatusPublished, forced[0].Status)

	total, err := repo.Count(ctx, repositories.VideoExerciseFilter{
		Search: suffix, OnlyPublished: true,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
}
