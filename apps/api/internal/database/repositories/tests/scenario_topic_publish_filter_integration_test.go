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

// The learner topic preview must attach published scenarios only; a draft
// preview card would link to a detail that 404s for non-admins. Topics
// themselves stay (filter chips must not flicker), empty for learners.
func TestScenarioTopicPublishFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	mkTopic := func(name string, position int) *models.ScenarioTopic {
		topic := &models.ScenarioTopic{
			Slug:     fmt.Sprintf("pubfilter-%s-%s", name, suffix),
			Name:     "pubfilter " + name + " " + suffix,
			Position: position,
		}
		require.NoError(t, tx.Create(topic).Error)
		return topic
	}
	mixed := mkTopic("mixed", 990001)
	draftOnly := mkTopic("draftonly", 990002)
	mkScenario := func(topic *models.ScenarioTopic, name string, status enums.PublishStatus) string {
		slug := fmt.Sprintf("pubfilter-%s-%s-%s", topic.Slug, name, suffix)
		require.NoError(t, tx.Create(&models.Scenario{
			Slug:        slug,
			TopicID:     topic.ID,
			Title:       "pubfilter " + name + " " + suffix,
			CEFRLevel:   enums.ScenarioDifficultyB1,
			MaxDuration: 10,
			Details:     models.ScenarioDetail{},
			Status:      status,
		}).Error)
		return slug
	}
	mkScenario(mixed, "draft", enums.PublishStatusDraft)
	publishedSlug := mkScenario(mixed, "published", enums.PublishStatusPublished)
	mkScenario(draftOnly, "draft", enums.PublishStatusDraft)

	attach := func(list []*models.ScenarioTopic) map[string][]string {
		out := make(map[string][]string, len(list))
		for _, topic := range list {
			slugs := make([]string, 0, len(topic.Scenarios))
			for _, s := range topic.Scenarios {
				slugs = append(slugs, s.Slug)
			}
			out[topic.ID] = slugs
		}
		return out
	}

	learner, err := repositories.NewScenarioTopicRepository(tx).ListWithPreview(ctx, repositories.ScenarioTopicPreviewFilter{PreviewK: 3, OnlyPublished: true})
	require.NoError(t, err)
	learnerByID := attach(learner)
	require.Contains(t, learnerByID, mixed.ID)
	assert.ElementsMatch(t, []string{publishedSlug}, learnerByID[mixed.ID])
	require.Contains(t, learnerByID, draftOnly.ID)
	assert.Empty(t, learnerByID[draftOnly.ID])

	admin, err := repositories.NewScenarioTopicRepository(tx).ListWithPreview(ctx, repositories.ScenarioTopicPreviewFilter{PreviewK: 3})
	require.NoError(t, err)
	adminByID := attach(admin)
	require.Contains(t, adminByID, mixed.ID)
	assert.Len(t, adminByID[mixed.ID], 2)
	assert.Len(t, adminByID[draftOnly.ID], 1)
}
