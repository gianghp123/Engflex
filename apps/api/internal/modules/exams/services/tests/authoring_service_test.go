package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/services"
)

const authoringCategoryID = "aaaaaaaa-0000-0000-0000-000000000001"

// This package asserts error status inline elsewhere; one helper keeps
// the authoring cases readable.
func requireAppError(t *testing.T, err error, status int) {
	t.Helper()
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, status, appErr.Status)
}

func validToeicContent(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../toeic/tests/testdata/synthetic.json")
	require.NoError(t, err)
	return raw
}

func toeicCategory() *models.ExamCategory {
	return &models.ExamCategory{ID: authoringCategoryID, Type: enums.ExamTypeTOEIC, Slug: "ets-2026"}
}

// Saving a draft must not demand a finished exam. The TOEIC validator is
// release-grade — it rejects anything that is not 7 parts covering
// questions 1-200 — so gating save on it would make the editor unusable
// before the first part was complete.
func TestCreateAcceptsAnIncompleteDraftAndReportsWhy(t *testing.T) {
	categories := repomocks.NewMockExamCategoryRepository(t)
	categories.On("GetByID", mock.Anything, authoringCategoryID).Return(toeicCategory(), nil)

	tests := repomocks.NewMockExamTestRepository(t)
	var saved *models.ExamTest
	tests.On("Create", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { saved = args.Get(1).(*models.ExamTest) }).
		Return(nil)

	draft, err := services.NewAuthoringService(categories, tests, nil).
		Create(context.Background(), requests.CreateExamTest{
			CategoryID: authoringCategoryID,
			Slug:       "half-written",
			Title:      "Half written",
			Content:    json.RawMessage(`{"schemaVersion":"1"}`),
		})

	require.NoError(t, err, "an incomplete draft must still save")
	require.NotEmpty(t, draft.ValidationError, "and must say what is wrong")
	require.Equal(t, enums.PublishStatusDraft, saved.Status)
	require.Equal(t, enums.ExamOriginAdmin, saved.Origin)
	// Server-generated, never client-supplied: this is what keeps a later
	// re-import of the same Study4 source from colliding.
	require.True(t, strings.HasPrefix(saved.SourceKey, enums.AdminSourceKeyPrefix),
		"admin rows must live in the admin source-key namespace, got %q", saved.SourceKey)
}

func TestCreateRejectsASlugThatWouldBreakMediaKeys(t *testing.T) {
	for _, slug := range []string{"Not Lower", "trailing-", "double--hyphen", "under_score", ""} {
		t.Run(slug, func(t *testing.T) {
			categories := repomocks.NewMockExamCategoryRepository(t)
			categories.On("GetByID", mock.Anything, authoringCategoryID).Return(toeicCategory(), nil)

			_, err := services.NewAuthoringService(categories, repomocks.NewMockExamTestRepository(t), nil).
				Create(context.Background(), requests.CreateExamTest{
					CategoryID: authoringCategoryID,
					Slug:       slug,
					Title:      "Test",
					Content:    json.RawMessage(`{}`),
				})
			requireAppError(t, err, http.StatusBadRequest)
		})
	}
}

// Publish is the hard gate. Everything downstream — the catalogue
// listing, GetTest, starting an attempt — assumes a published row parses.
func TestPublishRefusesContentThatDoesNotParse(t *testing.T) {
	const testID = "bbbbbbbb-0000-0000-0000-000000000001"

	tests := []struct {
		name       string
		content    []byte
		wantStatus int
		published  bool
	}{
		{name: "incomplete document is refused", content: []byte(`{"schemaVersion":"1"}`), wantStatus: http.StatusUnprocessableEntity},
		{name: "garbage is refused", content: []byte(`not json`), wantStatus: http.StatusUnprocessableEntity},
		{name: "a complete exam publishes", content: validToeicContent(t), published: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			categories := repomocks.NewMockExamCategoryRepository(t)
			repo := repomocks.NewMockExamTestRepository(t)
			row := &models.ExamTestCatalog{ExamTest: models.ExamTest{
				ID:         testID,
				CategoryID: authoringCategoryID,
				Status:     enums.PublishStatusDraft,
				Content:    datatypes.JSON(tt.content),
				Category:   toeicCategory(),
			}}
			repo.On("GetByID", mock.Anything, testID, false).Return(row, nil)
			if tt.published {
				repo.On("UpdateStatus", mock.Anything, testID, enums.PublishStatusPublished).Return(nil)
			}

			_, err := services.NewAuthoringService(categories, repo, nil).
				Publish(context.Background(), testID)

			if !tt.published {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
		})
	}
}

// Rewriting the question tree under a live attempt would renumber or
// delete the questions that attempt's saved answers point at.
func TestWritesAreRefusedWhileAttemptsAreInProgress(t *testing.T) {
	const testID = "bbbbbbbb-0000-0000-0000-000000000002"

	newRepo := func(t *testing.T, open int64) *repomocks.MockExamTestRepository {
		repo := repomocks.NewMockExamTestRepository(t)
		repo.On("GetByID", mock.Anything, testID, false).Return(&models.ExamTestCatalog{
			ExamTest: models.ExamTest{ID: testID, CategoryID: authoringCategoryID, Category: toeicCategory()},
		}, nil)
		repo.On("CountOpenAttempts", mock.Anything, testID).Return(open, nil)
		return repo
	}

	t.Run("update is blocked", func(t *testing.T) {
		svc := services.NewAuthoringService(repomocks.NewMockExamCategoryRepository(t), newRepo(t, 2), nil)
		_, err := svc.Update(context.Background(), testID, requests.UpdateExamTest{
			Slug: "ok-slug", Title: "T", Content: json.RawMessage(`{}`),
		})
		requireAppError(t, err, http.StatusConflict)
	})

	t.Run("delete is blocked", func(t *testing.T) {
		svc := services.NewAuthoringService(repomocks.NewMockExamCategoryRepository(t), newRepo(t, 1), nil)
		requireAppError(t, svc.Delete(context.Background(), testID), http.StatusConflict)
	})

	t.Run("delete proceeds when nobody is sitting it", func(t *testing.T) {
		repo := newRepo(t, 0)
		repo.On("Delete", mock.Anything, testID).Return(nil)
		attempts := repomocks.NewMockAttemptRepository(t)
		attempts.On("CountByExamTest", mock.Anything, testID).Return(int64(0), nil)
		svc := services.NewAuthoringService(repomocks.NewMockExamCategoryRepository(t), repo, attempts)
		require.NoError(t, svc.Delete(context.Background(), testID))
	})
}
