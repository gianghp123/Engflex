//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func TestMarketingCatalogAggregates(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	// Question count: a published reading+listening pair adds three; a draft
	// lesson with two questions must not move the count.
	activities := repositories.NewLessonActivityRepository(tx)
	before, err := activities.CountCheckableQuestions(ctx)
	require.NoError(t, err)

	sections := repositories.NewLessonSectionRepository(tx)
	secs, err := sections.List(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, secs)
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	published := &models.Lesson{
		Slug:        "it-marketing-published-" + suffix,
		Title:       "IT Marketing Published",
		SectionID:   secs[0].ID,
		CEFRLevel:   secs[0].CEFRBand,
		Description: "",
		Status:      enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(published).Error)
	draft := &models.Lesson{
		Slug:        "it-marketing-draft-" + suffix,
		Title:       "IT Marketing Draft",
		SectionID:   secs[0].ID,
		CEFRLevel:   secs[0].CEFRBand,
		Description: "",
		Status:      enums.PublishStatusDraft,
	}
	require.NoError(t, tx.Create(draft).Error)

	require.NoError(t, tx.Create(&models.LessonActivity{
		LessonID: published.ID, PartNumber: 1, Type: enums.ActivityTypeReading, Title: "Reading",
		Config: datatypes.JSON([]byte(`{"questions":[{"stem":"a"},{"stem":"b"}]}`)),
	}).Error)
	require.NoError(t, tx.Create(&models.LessonActivity{
		LessonID: published.ID, PartNumber: 2, Type: enums.ActivityTypeListening, Title: "Listening",
		Config: datatypes.JSON([]byte(`{"questions":[{"stem":"c"}]}`)),
	}).Error)
	require.NoError(t, tx.Create(&models.LessonActivity{
		LessonID: draft.ID, PartNumber: 1, Type: enums.ActivityTypeReading, Title: "Draft reading",
		Config: datatypes.JSON([]byte(`{"questions":[{"stem":"x"},{"stem":"y"}]}`)),
	}).Error)

	after, err := activities.CountCheckableQuestions(ctx)
	require.NoError(t, err)
	assert.Equal(t, before+3, after, "only published reading/listening questions count")

	// Topic counts: four published scenarios count, one draft does not.
	topics := repositories.NewScenarioTopicRepository(tx)
	topic := &models.ScenarioTopic{
		Slug: "it-marketing-topic-" + suffix, Name: "IT Marketing Topic",
		ShortName: "IT topic", Position: 999,
	}
	require.NoError(t, tx.Create(topic).Error)

	scenario := func(slug string, status enums.PublishStatus, level enums.ScenarioDifficulty) *models.Scenario {
		return &models.Scenario{
			Slug: slug, TopicID: topic.ID, Title: slug,
			CEFRLevel: level, MaxDuration: 5, Status: status,
		}
	}
	require.NoError(t, tx.Create(scenario("it-marketing-s1-"+suffix, enums.PublishStatusPublished, enums.ScenarioDifficultyC1)).Error)
	require.NoError(t, tx.Create(scenario("it-marketing-s2-"+suffix, enums.PublishStatusPublished, enums.ScenarioDifficultyC1)).Error)
	require.NoError(t, tx.Create(scenario("it-marketing-s3-"+suffix, enums.PublishStatusPublished, enums.ScenarioDifficultyC1)).Error)
	require.NoError(t, tx.Create(scenario("it-marketing-s4-"+suffix, enums.PublishStatusPublished, enums.ScenarioDifficultyC1)).Error)
	require.NoError(t, tx.Create(scenario("it-marketing-s5-"+suffix, enums.PublishStatusDraft, enums.ScenarioDifficultyB1Plus)).Error)

	rows, err := topics.ListWithCounts(ctx)
	require.NoError(t, err)
	var got *models.ScenarioTopicCatalog
	for _, row := range rows {
		if row.ID == topic.ID {
			got = row
		}
	}
	require.NotNil(t, got)
	assert.Equal(t, int64(4), got.ScenarioCount, "count is total, not the 3-card preview; drafts never count")

	// Published levels: C1 from the published scenarios, never B1+ from the draft.
	levels, err := repositories.NewScenarioRepository(tx).ListPublishedLevels(ctx)
	require.NoError(t, err)
	assert.Contains(t, levels, enums.ScenarioDifficultyC1)
	assert.NotContains(t, levels, enums.ScenarioDifficultyB1Plus)
}
