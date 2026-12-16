package tests

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/services"
)

func TestCatalogService_ListTests_ForwardsFilters(t *testing.T) {
	categories := repomocks.NewMockExamCategoryRepository(t)
	tests := repomocks.NewMockExamTestRepository(t)
	svc := services.NewCatalogService(categories, tests, nil)
	categories.On("GetByID", mock.Anything, "cat_1").
		Return(&models.ExamCategory{ID: "cat_1", Type: enums.ExamTypeTOEIC}, nil).
		Once()
	want := repositories.ExamTestFilter{
		Search: "listening", Status: enums.PublishStatusDraft,
		Skill: enums.ExamSkillListening, SubType: enums.ExamSubTypeAcademic,
		OnlyPublished: false, Limit: 5, Offset: 5,
	}
	tests.On("ListByCategory", mock.Anything, "cat_1", want).
		Return([]*models.ExamTestCatalog{}, nil).Once()
	tests.On("CountByCategory", mock.Anything, "cat_1", want).
		Return(int64(0), nil).Once()

	_, _, err := svc.ListTests(context.Background(), "cat_1", requests.ListExamTests{
		ListParams:    common.ListParams{Search: " listening ", Page: 2, PageSize: 5},
		PublishStatus: enums.PublishStatusDraft,
		Skill:         enums.ExamSkillListening,
		SubType:       enums.ExamSubTypeAcademic,
	}, true)
	require.NoError(t, err)
}

func TestGetCatalogTest(t *testing.T) {
	raw, err := os.ReadFile("../../toeic/tests/testdata/synthetic.json")
	require.NoError(t, err)
	tests := []struct {
		name   string
		test   *models.ExamTest
		err    error
		status int
	}{
		{"metadata counts", &models.ExamTest{Category: &models.ExamCategory{Type: enums.ExamTypeTOEIC}, Content: datatypes.JSON(raw)}, nil, http.StatusOK},
		{"invalid id", nil, &common.InvalidIDError{Name: "testId"}, http.StatusBadRequest},
		{"missing test", nil, gorm.ErrRecordNotFound, http.StatusNotFound},
		{"database failure", nil, errors.New("database unavailable"), http.StatusInternalServerError},
		{"missing category", &models.ExamTest{}, nil, http.StatusUnprocessableEntity},
		{"unsupported type", &models.ExamTest{Category: &models.ExamCategory{Type: "other"}}, nil, http.StatusUnprocessableEntity},
		{"invalid content", &models.ExamTest{Category: &models.ExamCategory{Type: enums.ExamTypeTOEIC}, Content: datatypes.JSON(`{}`)}, nil, http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			categories := repomocks.NewMockExamCategoryRepository(t)
			repo := repomocks.NewMockExamTestRepository(t)
			var catalog *models.ExamTestCatalog
			if tt.test != nil {
				catalog = &models.ExamTestCatalog{ExamTest: *tt.test}
			}
			repo.On("GetByID", mock.Anything, "test", mock.Anything).Return(catalog, tt.err)
			svc := services.NewCatalogService(categories, repo, nil)
			got, err := svc.GetTest(context.Background(), "test", true)
			if tt.status != http.StatusOK {
				var appErr *common.AppError
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.status, appErr.Status)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.ParsedContent)
			require.Len(t, got.ParsedContent.Parts, 7)
			for i, count := range []int{6, 25, 39, 30, 30, 16, 54} {
				require.Equal(t, count, got.ParsedContent.Parts[i].QuestionCount)
			}
		})
	}
}

// An admin caller (onlyPublished=false) also gets the delete-impact block
// (B7): a comments count computed alongside the parsed content.
func TestGetCatalogTest_AdminGetsUsageBlock(t *testing.T) {
	raw, err := os.ReadFile("../../toeic/tests/testdata/synthetic.json")
	require.NoError(t, err)

	testID := "test-1"
	catalog := &models.ExamTestCatalog{ExamTest: models.ExamTest{
		ID:       testID,
		Category: &models.ExamCategory{Type: enums.ExamTypeTOEIC},
		Content:  datatypes.JSON(raw),
	}}

	categories := repomocks.NewMockExamCategoryRepository(t)
	repo := repomocks.NewMockExamTestRepository(t)
	comments := repomocks.NewMockCommentRepository(t)
	repo.On("GetByID", mock.Anything, testID, mock.Anything).Return(catalog, nil)
	comments.On("CountByTarget", mock.Anything, repositories.CommentTarget{ExamTestID: &testID}).
		Return(int64(2), nil)

	svc := services.NewCatalogService(categories, repo, comments)
	got, err := svc.GetTest(context.Background(), testID, false)
	require.NoError(t, err)
	require.Len(t, got.Usage, 1)
	require.Equal(t, int64(2), got.Usage[0].Count)
}

func TestGetCatalogIeltsTest(t *testing.T) {
	ieltsJSON := `{
		"schemaVersion": "1.0.0",
		"testId": "ielts-reading-test",
		"title": "IELTS Academic Reading Test 1",
		"skill": "reading",
		"subType": "academic",
		"sections": [
			{"sectionNumber": 1, "title": "Passage 1", "passages": [], "questionGroups": [{"id": "g1", "type": "multiple_choice", "questions": [{"id": "q1", "questionNumber": 1, "correctKey": "A"}]}]},
			{"sectionNumber": 2, "title": "Passage 2", "passages": [], "questionGroups": [{"id": "g2", "type": "multiple_choice", "questions": [{"id": "q2", "questionNumber": 2, "correctKey": "B"}]}]},
			{"sectionNumber": 3, "title": "Passage 3", "passages": [], "questionGroups": [{"id": "g3", "type": "multiple_choice", "questions": [{"id": "q3", "questionNumber": 3, "correctKey": "C"}]}]}
		]
	}`

	skillReading := enums.ExamSkillReading
	subTypeAcademic := enums.ExamSubTypeAcademic
	ieltsTest := &models.ExamTest{
		ID:       "ielts-test-id",
		Skill:    &skillReading,
		SubType:  &subTypeAcademic,
		Content:  datatypes.JSON(ieltsJSON),
		Category: &models.ExamCategory{Type: enums.ExamTypeIELTS},
	}

	categories := repomocks.NewMockExamCategoryRepository(t)
	repo := repomocks.NewMockExamTestRepository(t)
	catalog := &models.ExamTestCatalog{ExamTest: *ieltsTest}
	repo.On("GetByID", mock.Anything, "ielts-test-id", mock.Anything).Return(catalog, nil)

	svc := services.NewCatalogService(categories, repo, nil)
	got, err := svc.GetTest(context.Background(), "ielts-test-id", true)
	require.NoError(t, err)
	require.NotNil(t, got.ParsedIeltsContent)
	require.Len(t, got.ParsedIeltsContent.Sections, 3)
	require.Equal(t, enums.ExamSkillReading, got.ParsedIeltsContent.Skill)
	require.Equal(t, enums.ExamSubTypeAcademic, got.ParsedIeltsContent.SubType)
}

func TestGetCatalogTestBySlug(t *testing.T) {
	raw, err := os.ReadFile("../../toeic/tests/testdata/synthetic.json")
	require.NoError(t, err)
	valid := &models.ExamTestCatalog{ExamTest: models.ExamTest{
		ID:       "11111111-1111-1111-1111-111111111111",
		Slug:     "ets-2024-test-01",
		Category: &models.ExamCategory{Type: enums.ExamTypeTOEIC},
		Content:  datatypes.JSON(raw),
	}}

	tests := []struct {
		name   string
		test   *models.ExamTestCatalog
		err    error
		status int
	}{
		{"metadata counts", valid, nil, http.StatusOK},
		{"missing test", nil, gorm.ErrRecordNotFound, http.StatusNotFound},
		{"database failure", nil, errors.New("database unavailable"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			categories := repomocks.NewMockExamCategoryRepository(t)
			repo := repomocks.NewMockExamTestRepository(t)
			repo.On("GetBySlug", mock.Anything, "ets-2024-test-01", mock.Anything).Return(tt.test, tt.err)

			svc := services.NewCatalogService(categories, repo, nil)
			got, err := svc.GetTestBySlug(context.Background(), "ets-2024-test-01", true)

			if tt.status != http.StatusOK {
				var appErr *common.AppError
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.status, appErr.Status)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.ParsedContent)
			require.Equal(t, "ets-2024-test-01", got.Slug)
		})
	}
}
