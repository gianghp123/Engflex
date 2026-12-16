package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/videos/dtos/requests"
	"engflex-api/internal/modules/videos/services"
)

func setupExercise(t *testing.T) (services.VideoExerciseService, *mocks.MockVideoExerciseRepository, *mocks.MockBookmarkRepository, *mocks.MockCommentRepository, *mocks.MockVocabularyDeckItemRepository, *mocks.MockAttemptRepository) {
	t.Helper()
	mockRepo := mocks.NewMockVideoExerciseRepository(t)
	bookmarksMock := mocks.NewMockBookmarkRepository(t)
	commentsMock := mocks.NewMockCommentRepository(t)
	deckItemsMock := mocks.NewMockVocabularyDeckItemRepository(t)
	attemptsMock := mocks.NewMockAttemptRepository(t)
	svc := services.NewVideoExerciseService(mockRepo, bookmarksMock, commentsMock, deckItemsMock, attemptsMock)
	return svc, mockRepo, bookmarksMock, commentsMock, deckItemsMock, attemptsMock
}

func TestVideoExerciseService_List_ForwardsPublishStatus(t *testing.T) {
	svc, repo, _, _, _, _ := setupExercise(t)
	want := repositories.VideoExerciseFilter{
		Search: "trailer", Status: enums.PublishStatusDraft,
		OnlyPublished: false, Limit: 20, Offset: 0,
	}
	repo.On("List", mock.Anything, want).Return([]*models.VideoExercise{}, nil).Once()
	repo.On("Count", mock.Anything, want).Return(int64(0), nil).Once()

	_, _, err := svc.List(context.Background(), requests.ListVideoExercises{
		ListParams:    common.ListParams{Search: " trailer "},
		PublishStatus: enums.PublishStatusDraft,
	}, 20, 0, true)
	require.NoError(t, err)
}

func TestVideoExerciseService_GetByID(t *testing.T) {
	exerciseID := "11111111-1111-1111-1111-111111111111"
	graph := &models.VideoExercise{
		ID:         exerciseID,
		CategoryID: strPtr("22222222-2222-2222-2222-222222222222"),
		Title:      "Trailer",
		Status:     enums.PublishStatusPublished,
		Category:   &models.VideoCategory{ID: "22222222-2222-2222-2222-222222222222", Slug: "trailer", Name: "Trailer"},
		Transcripts: []*models.VideoTranscript{
			{ID: "33333333-3333-3333-3333-333333333333", VideoExerciseID: exerciseID, Sequence: 1, Content: "hello"},
			{ID: "44444444-4444-4444-4444-444444444444", VideoExerciseID: exerciseID, Sequence: 2, Content: "world"},
		},
	}

	tests := []struct {
		name      string
		setupMock func(m *mocks.MockVideoExerciseRepository)
		wantErr   bool
		want      *models.VideoExercise
	}{
		{
			name: "success: returns exercise with category and transcripts",
			setupMock: func(m *mocks.MockVideoExerciseRepository) {
				m.On("GetDetail", mock.Anything, exerciseID).Return(graph, nil)
			},
			wantErr: false,
			want:    graph,
		},
		{
			name: "not found: missing id returns 404",
			setupMock: func(m *mocks.MockVideoExerciseRepository) {
				m.On("GetDetail", mock.Anything, "missing").Return(nil, gorm.ErrRecordNotFound)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mockRepo, _, _, _, _ := setupExercise(t)
			tt.setupMock(mockRepo)

			id := exerciseID
			if tt.wantErr {
				id = "missing"
			}
			res, err := svc.GetByID(context.Background(), id, "user_1", false)

			if tt.wantErr {
				requireAppError(t, err, http.StatusNotFound)
				assert.Nil(t, res)
			} else {
				require.NoError(t, err)
				require.NotNil(t, res)
				require.NotNil(t, res.Category)
				assert.Equal(t, "trailer", res.Category.Slug)
				require.Len(t, res.Transcripts, 2)
				assert.Equal(t, "hello", res.Transcripts[0].Content)
				assert.Equal(t, "world", res.Transcripts[1].Content)
			}
		})
	}
}

func TestVideoExerciseService_GetByID_DBError(t *testing.T) {
	svc, mockRepo, _, _, _, _ := setupExercise(t)
	mockRepo.On("GetDetail", mock.Anything, mock.Anything).
		Return(nil, errors.New("db connection failure"))

	res, err := svc.GetByID(context.Background(), "11111111-1111-1111-1111-111111111111", "user_1", false)
	requireAppError(t, err, http.StatusInternalServerError)
	assert.Nil(t, res)
}

// A draft exercise is invisible to non-admins (404) but visible to admins —
// same rule as vocabulary items/decks.
func TestVideoExerciseService_GetByID_DraftHiddenFromNonAdmin(t *testing.T) {
	exerciseID := "11111111-1111-1111-1111-111111111111"
	draft := &models.VideoExercise{ID: exerciseID, Status: enums.PublishStatusDraft}

	svc, mockRepo, _, _, _, _ := setupExercise(t)
	mockRepo.On("GetDetail", mock.Anything, exerciseID).Return(draft, nil)

	res, err := svc.GetByID(context.Background(), exerciseID, "user_1", false)
	requireAppError(t, err, http.StatusNotFound)
	assert.Nil(t, res)
}

func TestVideoExerciseService_GetByID_DraftVisibleToAdmin(t *testing.T) {
	exerciseID := "11111111-1111-1111-1111-111111111111"
	draft := &models.VideoExercise{ID: exerciseID, Status: enums.PublishStatusDraft}

	svc, mockRepo, bookmarksMock, commentsMock, deckItemsMock, _ := setupExercise(t)
	mockRepo.On("GetDetail", mock.Anything, exerciseID).Return(draft, nil)
	// Admin visibility also computes the delete-impact block (B6).
	deckItemsMock.On("CountByVideoExercise", mock.Anything, exerciseID).Return(int64(3), nil)
	bookmarksMock.On("CountByTarget", mock.Anything, repositories.BookmarkTarget{VideoExerciseID: &exerciseID}).
		Return(int64(1), nil)
	commentsMock.On("CountByTarget", mock.Anything, repositories.CommentTarget{VideoExerciseID: &exerciseID}).
		Return(int64(0), nil)

	res, err := svc.GetByID(context.Background(), exerciseID, "admin_1", true)
	require.NoError(t, err)
	require.NotNil(t, res)
	require.Len(t, res.Usage, 4)
}

func strPtr(s string) *string { return &s }

// List must translate ListVideoExercises into the repository filter
// verbatim (search, categoryId, cefrLevel) — a prior gap left these bound
// but silently ignored server-side.
func TestVideoExerciseService_List_FiltersPassthrough(t *testing.T) {
	svc, mockRepo, _, _, _, _ := setupExercise(t)
	categoryID := "22222222-2222-2222-2222-222222222222"
	cefr := enums.CEFRB1
	req := requests.ListVideoExercises{
		CategoryID: &categoryID,
		CEFRLevel:  &cefr,
	}
	req.Search = "trailer"

	expected := repositories.VideoExerciseFilter{
		Search:        "trailer",
		CategoryID:    categoryID,
		CEFRLevel:     "B1",
		OnlyPublished: true,
		Limit:         20,
		Offset:        0,
	}
	mockRepo.On("List", mock.Anything, expected).Return([]*models.VideoExercise{}, nil)
	mockRepo.On("Count", mock.Anything, expected).Return(int64(0), nil)

	_, total, err := svc.List(context.Background(), req, 20, 0, false)
	require.NoError(t, err)
	assert.Equal(t, int64(0), total)
}

func TestVideoExerciseService_GetBySlug(t *testing.T) {
	free := &models.VideoExercise{
		ID:     "11111111-1111-1111-1111-111111111111",
		Slug:   "hexed-official-trailer",
		Title:  "Hexed | Official Trailer",
		Status: enums.PublishStatusPublished,
	}
	draft := &models.VideoExercise{
		ID:     "22222222-2222-2222-2222-222222222222",
		Slug:   "draft-video",
		Status: enums.PublishStatusDraft,
	}

	tests := []struct {
		name      string
		slug      string
		isAdmin   bool
		setupMock func(*mocks.MockVideoExerciseRepository)
		wantErr   int
		wantSlug  string
	}{
		{
			name: "found: returns the published exercise",
			slug: "hexed-official-trailer",
			setupMock: func(m *mocks.MockVideoExerciseRepository) {
				m.On("GetDetailBySlug", mock.Anything, "hexed-official-trailer").Return(free, nil).Once()
			},
			wantSlug: "hexed-official-trailer",
		},
		{
			name: "unknown slug returns 404",
			slug: "no-such-video",
			setupMock: func(m *mocks.MockVideoExerciseRepository) {
				m.On("GetDetailBySlug", mock.Anything, "no-such-video").Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantErr: http.StatusNotFound,
		},
		{
			name: "draft hidden from non-admin",
			slug: "draft-video",
			setupMock: func(m *mocks.MockVideoExerciseRepository) {
				m.On("GetDetailBySlug", mock.Anything, "draft-video").Return(draft, nil).Once()
			},
			wantErr: http.StatusNotFound,
		},
		{
			name:    "draft visible to admin",
			slug:    "draft-video",
			isAdmin: true,
			setupMock: func(m *mocks.MockVideoExerciseRepository) {
				m.On("GetDetailBySlug", mock.Anything, "draft-video").Return(draft, nil).Once()
			},
			wantSlug: "draft-video",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mockRepo, _, _, _, _ := setupExercise(t)
			tt.setupMock(mockRepo)

			got, err := svc.GetBySlug(context.Background(), tt.slug, "user_1", tt.isAdmin)

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, tt.wantSlug, got.Slug)
		})
	}
}
