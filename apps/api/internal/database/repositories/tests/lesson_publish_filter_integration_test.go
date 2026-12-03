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

func TestLessonPublishFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	sections := repositories.NewLessonSectionRepository(tx)
	existing, err := sections.List(ctx)
	require.NoError(t, err)

	var sectionID string
	if len(existing) > 0 {
		sectionID = existing[0].ID
	} else {
		suffix := fmt.Sprintf("%d", time.Now().UnixNano())
		section := &models.LessonSection{
			Slug: "filter-section-" + suffix, Title: "Filter Section",
			CEFRBand: enums.CEFRB1, Position: 0,
		}
		require.NoError(t, tx.Create(section).Error)
		sectionID = section.ID
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	mk := func(name string, status enums.PublishStatus) *models.Lesson {
		lesson := &models.Lesson{
			Slug: "filter-lesson-" + suffix + "-" + name, Title: "filter " + suffix + " " + name,
			SectionID: sectionID, CEFRLevel: enums.CEFRB1, Description: "webhook lesson " + name,
			Details: models.LessonDetails{}, Status: status,
		}
		require.NoError(t, tx.Create(lesson).Error)
		return lesson
	}
	mk("draft", enums.PublishStatusDraft)
	mk("published", enums.PublishStatusPublished)

	admin, err := sections.ListWithUnits(ctx, repositories.LessonUnitFilter{
		Level: enums.CEFRB1, Search: suffix, PublishStatus: enums.PublishStatusDraft,
	}, true)
	require.NoError(t, err)
	var adminUnits []*models.Lesson
	for _, section := range admin {
		adminUnits = append(adminUnits, section.Units...)
	}
	require.Len(t, adminUnits, 1)
	assert.Equal(t, enums.PublishStatusDraft, adminUnits[0].Status)

	learner, err := sections.ListWithUnits(ctx, repositories.LessonUnitFilter{
		Level: enums.CEFRB1, Search: suffix, PublishStatus: enums.PublishStatusDraft,
	}, false)
	require.NoError(t, err)
	require.Len(t, learner, 1)
	require.Len(t, learner[0].Units, 1)
	assert.Equal(t, enums.PublishStatusPublished, learner[0].Units[0].Status)
}
