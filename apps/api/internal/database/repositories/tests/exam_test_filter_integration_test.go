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

func TestExamTestFilterIntegration(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { _ = tx.Rollback().Error })

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	category := &models.ExamCategory{
		Slug: "filter-cat-" + suffix, Title: "Filter Category", Type: enums.ExamTypeTOEIC,
	}
	require.NoError(t, tx.Create(category).Error)

	skillListening := enums.ExamSkillListening
	skillReading := enums.ExamSkillReading
	subAcademic := enums.ExamSubTypeAcademic
	subGeneral := enums.ExamSubTypeGeneralTraining
	mk := func(name string, status enums.PublishStatus, skill *enums.ExamSkill, sub *enums.ExamSubType) *models.ExamTest {
		test := &models.ExamTest{
			CategoryID: category.ID,
			SourceKey:  fmt.Sprintf("filter:%s:%s", suffix, name),
			Slug:       fmt.Sprintf("filter-%s-%s", suffix, name),
			Title:      "filter " + suffix + " " + name,
			Skill:      skill,
			SubType:    sub,
			Content:    datatypes.JSON([]byte("{}")),
			Status:     status,
		}
		require.NoError(t, tx.Create(test).Error)
		return test
	}
	mk("draft", enums.PublishStatusDraft, &skillListening, &subAcademic)
	mk("published-listening", enums.PublishStatusPublished, &skillListening, &subAcademic)
	mk("published-reading", enums.PublishStatusPublished, &skillReading, &subGeneral)

	repo := repositories.NewExamTestRepository(tx)

	learner, err := repo.ListByCategory(ctx, category.ID, repositories.ExamTestFilter{
		Search: suffix, OnlyPublished: true, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, learner, 2)
	for _, test := range learner {
		assert.Equal(t, enums.PublishStatusPublished, test.Status)
	}

	draft, err := repo.ListByCategory(ctx, category.ID, repositories.ExamTestFilter{
		Search: suffix, Status: enums.PublishStatusDraft, Limit: 10,
	})
	require.NoError(t, err)
	require.Len(t, draft, 1)
	assert.Equal(t, enums.PublishStatusDraft, draft[0].Status)

	listening, err := repo.ListByCategory(ctx, category.ID, repositories.ExamTestFilter{
		Search: suffix, Skill: enums.ExamSkillListening, SubType: enums.ExamSubTypeAcademic, Limit: 10,
	})
	require.NoError(t, err)
	assert.Len(t, listening, 2)

	total, err := repo.CountByCategory(ctx, category.ID, repositories.ExamTestFilter{
		Search: suffix, Skill: enums.ExamSkillListening,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), total)
}
