package tests

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/services"
)

// One unreadable row used to take the whole page with it: the parse loop
// returned Internal on the first failure, so a single malformed test made
// the category listing 500 for every learner. Low risk while content only
// arrived through the validated import scripts, and a live hazard as soon
// as admins can author. The row is now dropped and the page survives.
func TestListTestsDropsUnparseableRowsInsteadOfFailingThePage(t *testing.T) {
	// A real 7-part, 200-question document — the TOEIC validator accepts
	// nothing less, so a hand-rolled literal cannot stand in for it.
	valid, err := os.ReadFile("../toeic/tests/testdata/synthetic.json")
	require.NoError(t, err)

	categoryID := uuid.NewString()
	goodID := uuid.NewString()
	badID := uuid.NewString()

	tests := []struct {
		name      string
		rows      []*models.ExamTestCatalog
		wantIDs   []string
		wantTotal int64
	}{
		{
			name: "good row survives a bad neighbour",
			rows: []*models.ExamTestCatalog{
				{ExamTest: models.ExamTest{ID: goodID, CategoryID: categoryID, Content: valid}},
				{ExamTest: models.ExamTest{ID: badID, CategoryID: categoryID, Content: []byte(`{"schemaVersion":"1"}`)}},
			},
			wantIDs:   []string{goodID},
			wantTotal: 2,
		},
		{
			name: "every row unreadable still returns a page, not an error",
			rows: []*models.ExamTestCatalog{
				{ExamTest: models.ExamTest{ID: badID, CategoryID: categoryID, Content: []byte(`not json at all`)}},
			},
			wantIDs:   []string{},
			wantTotal: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			categories := repomocks.NewMockExamCategoryRepository(t)
			categories.On("GetByID", mock.Anything, categoryID).
				Return(&models.ExamCategory{ID: categoryID, Type: enums.ExamTypeTOEIC}, nil)

			testRepo := repomocks.NewMockExamTestRepository(t)
			testRepo.On("ListByCategory", mock.Anything, categoryID, mock.Anything).
				Return(tt.rows, nil)
			testRepo.On("CountByCategory", mock.Anything, categoryID, mock.Anything).
				Return(tt.wantTotal, nil)

			got, total, err := services.NewCatalogService(categories, testRepo, nil).
				ListTests(context.Background(), categoryID, requests.ListExamTests{
					ListParams: common.ListParams{Page: 1, PageSize: 20},
				}, false)

			require.NoError(t, err)
			require.Equal(t, tt.wantTotal, total)
			require.Len(t, got, len(tt.wantIDs))
			for i, want := range tt.wantIDs {
				require.Equal(t, want, got[i].ID)
				require.NotNil(t, got[i].ParsedContent, "a listed test must have parsed content")
			}
		})
	}
}
